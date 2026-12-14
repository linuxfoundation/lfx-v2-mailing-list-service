// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package eventstate

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Fixed errors preserve machine-readable recovery categories across wording changes.
var (
	// ErrImportBusy means another importer owns the migration lock.
	ErrImportBusy = errors.New("another state importer is active")
	// ErrAlreadyVerified prevents stale reimports after PG becomes authoritative.
	ErrAlreadyVerified = errors.New("verified state is already authoritative; refusing reimport")
	// ErrEmptySource rejects unproven empty cutovers.
	ErrEmptySource = errors.New("no owned state found; refusing an unproven empty cutover")
	// ErrInvalidSourceState requires manual source reconciliation.
	ErrInvalidSourceState = errors.New("invalid source state; manual reconciliation required")
	// ErrTargetConflict means an existing PG row differs from the source.
	ErrTargetConflict = errors.New("target differs from source; manual reconciliation required")
	// ErrTargetExtraRows means PG contains state not represented by the snapshot.
	ErrTargetExtraRows = errors.New("target contains unmatched rows; manual reconciliation required")
	// ErrSourceChanged means the fenced snapshot was not stable.
	ErrSourceChanged = errors.New("source changed; cutover not verified")
)

// scanEntry is the latest stream message of one KV key.
type scanEntry struct {
	Subject  string
	Sequence uint64
	Header   nats.Header
	Data     []byte
}

// stateSource reads the legacy bucket. LastPerSubject delivers the latest
// message of every subject matching filter, which is the current KV state
// (deletes and purges arrive as markers), so the cost is proportional to the
// number of live keys and not to the size or sparseness of the stream.
type stateSource interface {
	Info(context.Context) (*jetstream.StreamInfo, error)
	LastPerSubject(ctx context.Context, filter string, fn func(scanEntry) error) error
}

type natsStateSource struct {
	stream jetstream.Stream
}

const (
	scanBatchSize   = 1000
	scanFetchWait   = 30 * time.Second
	scanMaxIdle     = 4
	scanConsumerTTL = 10 * time.Minute
)

var (
	// ErrScanStalled reports a scan that stopped receiving entries before the
	// consumer's pending count reached zero.
	ErrScanStalled = errors.New("legacy source scan stalled before completing")
	// ErrScanIncomplete reports a scan that did not deliver every entry the
	// consumer announced, so the result must not be certified.
	ErrScanIncomplete = errors.New("legacy source scan did not deliver every entry; cutover is not verified")
)

func (s natsStateSource) Info(ctx context.Context) (*jetstream.StreamInfo, error) {
	return s.stream.Info(ctx)
}

// LastPerSubject uses a short-lived, in-memory, ack-less pull consumer. It is
// deleted afterwards and expires on its own if this process dies, and it never
// alters the stream or any existing consumer. Reads are served by the consumer
// leader, so a follower cannot return stale state.
func (s natsStateSource) LastPerSubject(ctx context.Context, filter string, fn func(scanEntry) error) error {
	cons, err := s.stream.CreateConsumer(ctx, jetstream.ConsumerConfig{
		FilterSubject:     filter,
		DeliverPolicy:     jetstream.DeliverLastPerSubjectPolicy,
		AckPolicy:         jetstream.AckNonePolicy,
		MemoryStorage:     true,
		Replicas:          1,
		InactiveThreshold: scanConsumerTTL,
	})
	if err != nil {
		return err
	}
	name := cons.CachedInfo().Name
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.stream.DeleteConsumer(cleanup, name)
	}()
	return drainConsumer(ctx, cons, fn)
}

// pullConsumer is the part of a JetStream pull consumer the scan needs.
type pullConsumer interface {
	CachedInfo() *jetstream.ConsumerInfo
	Fetch(batch int, opts ...jetstream.FetchOpt) (jetstream.MessageBatch, error)
}

// drainConsumer delivers every entry the consumer announced.
func drainConsumer(ctx context.Context, cons pullConsumer, fn func(scanEntry) error) error {
	// The consumer is ack-less, so the server never redelivers a message the
	// client misses (for example across a brief disconnect). Completeness is
	// therefore checked explicitly: every delivery must lower the pending count
	// by exactly one, and the total delivered must equal the count announced when
	// the consumer was created.
	expected := cons.CachedInfo().NumPending
	remaining := expected
	delivered := uint64(0)
	idle := 0
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Ask for exactly what is pending (up to a batch), so the last batch
		// completes immediately instead of waiting for the fetch timeout.
		batch, err := cons.Fetch(int(min(remaining, scanBatchSize)), jetstream.FetchMaxWait(scanFetchWait))
		if err != nil {
			return err
		}
		got := 0
		for msg := range batch.Messages() {
			md, err := msg.Metadata()
			if err != nil {
				return jetstream.ErrInvalidJetStreamResponse
			}
			got++
			delivered++
			if remaining == 0 || md.NumPending != remaining-1 {
				return ErrScanIncomplete
			}
			remaining = md.NumPending
			if err := fn(scanEntry{Subject: msg.Subject(), Sequence: md.Sequence.Stream, Header: msg.Headers(), Data: msg.Data()}); err != nil {
				return err
			}
		}
		if err := batch.Error(); err != nil && !errors.Is(err, nats.ErrTimeout) {
			return err
		}
		if got == 0 {
			if idle++; idle >= scanMaxIdle {
				return ErrScanStalled
			}
			continue
		}
		idle = 0
	}
	if delivered != expected {
		return ErrScanIncomplete
	}
	return nil
}

// isDeleteMessage reports whether a latest-per-subject message is a delete
// marker: a native KV delete or purge, or a server subject-delete marker.
func isDeleteMessage(h nats.Header) bool {
	if op := h.Get("KV-Operation"); op != "" {
		return op == "DEL" || op == "PURGE"
	}
	switch h.Get(jetstream.MarkerReasonHeader) {
	case "MaxAge", "Purge", "Remove":
		return true
	}
	return false
}

// Import is explicit offline migration, not a runtime fallback. All legacy
// mappings writers must remain externally fenced through deployment.
func (s *Store) Import(ctx context.Context, js jetstream.JetStream, apply bool) (int, error) {
	stream, err := js.Stream(ctx, "KV_v1-mappings")
	if err != nil {
		return 0, err
	}
	return s.importSource(ctx, natsStateSource{stream: stream}, apply)
}
func (s *Store) importSource(ctx context.Context, source stateSource, apply bool) (int, error) {
	if apply {
		if err := s.ApplySchema(ctx); err != nil {
			return 0, err
		}
		conn, err := s.pool.Acquire(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Release()
		lockCtx, cancel := context.WithTimeout(ctx, opTimeout)
		var locked bool
		err = conn.QueryRow(lockCtx, "SELECT pg_try_advisory_lock(1949002)").Scan(&locked)
		cancel()
		if err != nil {
			return 0, err
		}
		if !locked {
			return 0, ErrImportBusy
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), opTimeout)
			defer cancel()
			_, _ = conn.Exec(cleanup, "SELECT pg_advisory_unlock(1949002)")
		}()
		checkCtx, cancel := context.WithTimeout(ctx, opTimeout)
		var ready bool
		err = conn.QueryRow(checkCtx, "SELECT EXISTS(SELECT 1 FROM mailing_list_state_cutover)").Scan(&ready)
		cancel()
		if err != nil {
			return 0, err
		}
		if ready {
			return 0, ErrAlreadyVerified
		}
	}
	opCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	before, err := source.Info(opCtx)
	cancel()
	if err != nil {
		return 0, err
	}
	latest := map[string]string{}
	for _, family := range families {
		scanned, started := 0, time.Now()
		err := source.LastPerSubject(ctx, "$KV.v1-mappings."+family+".>", func(msg scanEntry) error {
			scanned++
			if msg.Sequence > before.State.LastSeq {
				return nil
			}
			key := strings.TrimPrefix(msg.Subject, "$KV.v1-mappings.")
			if isDeleteMessage(msg.Header) {
				delete(latest, key)
			} else {
				latest[key] = string(msg.Data)
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
		slog.InfoContext(ctx, "scanned legacy family", "family", family, "entries", scanned, "elapsed", time.Since(started).Round(time.Millisecond).String())
	}
	if len(latest) == 0 {
		return 0, ErrEmptySource
	}
	counts := map[string]int{}
	for key, value := range latest {
		b, err := bind(key)
		if err != nil {
			return 0, ErrInvalidSourceState
		}
		if _, err = b.decode(value); err != nil {
			return 0, ErrInvalidSourceState
		}
		counts[b.table]++
	}
	if apply {
		for key, value := range latest {
			if err := s.CreateMapping(ctx, key, value); err != nil && !errors.Is(err, port.ErrMappingAlreadyExists) {
				return 0, err
			}
			entry, err := s.Lookup(ctx, key)
			if err != nil {
				return 0, err
			}
			b, _ := bind(key)
			want, _ := b.decode(value)
			gotValue := entry.Value
			if entry.Tombstoned() {
				gotValue = "!del"
			}
			got, err := b.decode(gotValue)
			if entry.State == port.MappingAbsent || err != nil || !reflect.DeepEqual(want, got) {
				return 0, ErrTargetConflict
			}
		}
		for _, table := range []string{"mailing_list_sync_state", "mailing_list_member_principals", "mailing_list_service_domains", "mailing_list_group_lookup", "mailing_list_project_refs", "mailing_list_invitation_guards"} {
			opCtx, cancel := context.WithTimeout(ctx, opTimeout)
			var n int
			err := s.pool.QueryRow(opCtx, "SELECT count(*) FROM "+table).Scan(&n)
			cancel()
			if err != nil {
				return 0, err
			}
			if n != counts[table] {
				return 0, ErrTargetExtraRows
			}
		}
	}
	opCtx, cancel = context.WithTimeout(ctx, 30*time.Second)
	after, err := source.Info(opCtx)
	cancel()
	if err != nil {
		return 0, err
	}
	if before.State.FirstSeq != after.State.FirstSeq || before.State.LastSeq != after.State.LastSeq || before.State.Msgs != after.State.Msgs {
		return 0, ErrSourceChanged
	}
	if apply {
		opCtx, cancel := context.WithTimeout(ctx, opTimeout)
		defer cancel()
		_, err := s.pool.Exec(opCtx, "INSERT INTO mailing_list_state_cutover(singleton,source_last_sequence) VALUES(true,$1)", after.State.LastSeq)
		if err != nil {
			return 0, err
		}
	}
	return len(latest), nil
}
