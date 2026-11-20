// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package eventstate

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

type metadataStream struct {
	jetstream.Stream
	info jetstream.StreamInfo
}

func (s *metadataStream) CachedInfo() *jetstream.StreamInfo { return &s.info }

type fakeMessageRequester struct {
	request func(context.Context, string, []byte) (*nats.Msg, error)
}

func (r fakeMessageRequester) RequestWithContext(ctx context.Context, subject string, data []byte) (*nats.Msg, error) {
	return r.request(ctx, subject, data)
}

func TestNatsSourceNext(t *testing.T) {
	stream := &metadataStream{info: jetstream.StreamInfo{Config: jetstream.StreamConfig{Name: "KV_v1-mappings", AllowDirect: true}}}
	source := natsSource{stream: stream, apiPrefix: "$JS.test.API.", requester: fakeMessageRequester{request: func(_ context.Context, subject string, data []byte) (*nats.Msg, error) {
		require.Equal(t, "$JS.test.API.STREAM.MSG.GET.KV_v1-mappings", subject)
		require.JSONEq(t, `{"seq":7,"next_by_subj":"$KV.v1-mappings.groupsio-service.>"}`, string(data))
		body, err := json.Marshal(map[string]any{"message": map[string]any{"subject": "$KV.v1-mappings.groupsio-service.test", "seq": 19, "data": []byte("!del"), "hdrs": []byte("NATS/1.0\r\nKV-Operation: DEL\r\n\r\n")}})
		require.NoError(t, err)
		return &nats.Msg{Data: body}, nil
	}}}
	msg, err := source.Next(context.Background(), 7, "$KV.v1-mappings.groupsio-service.>")
	require.NoError(t, err)
	require.Equal(t, uint64(19), msg.Sequence)
	require.Equal(t, "DEL", msg.Header.Get("KV-Operation"))
	require.True(t, stream.info.Config.AllowDirect)
}

func TestLegacyProjectReferenceImport(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	source := &fakeSource{messages: []*jetstream.RawStreamMsg{
		{Sequence: 1, Subject: "$KV.v1-mappings.groupsio-subgroup-project.legacy", Data: []byte("project-uid")},
		{Sequence: 4, Subject: "$KV.v1-mappings.project.sfid.unrelated", Data: []byte("unrelated")},
	}}
	n, err := s.importSource(ctx, source, false)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Error(t, s.Ready(ctx))
	n, err = s.importSource(ctx, source, true)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	entry, err := s.Lookup(ctx, "groupsio-subgroup-project.legacy")
	require.NoError(t, err)
	require.Equal(t, "project-uid|", entry.Value)
	require.NoError(t, s.Ready(ctx))
}

func TestAPIPrefix(t *testing.T) {
	require.Equal(t, "$JS.API.", apiPrefix(jetstream.JetStreamOptions{}))
	require.Equal(t, "$JS.hub.API", apiPrefix(jetstream.JetStreamOptions{Domain: "hub"}))
	require.Equal(t, "custom.API", apiPrefix(jetstream.JetStreamOptions{APIPrefix: "custom.API", Domain: "hub"}))
}

type blockingSource struct {
	*fakeSource
	entered chan struct{}
	release chan struct{}
	failed  error
	once    sync.Once
}

func (s *blockingSource) Next(ctx context.Context, seq uint64, subject string) (*jetstream.RawStreamMsg, error) {
	s.once.Do(func() {
		close(s.entered)
		<-s.release
	})
	if s.failed != nil {
		return nil, s.failed
	}
	return s.fakeSource.Next(ctx, seq, subject)
}

func TestImportLock(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	messages := []*jetstream.RawStreamMsg{{Sequence: 1, Subject: "$KV.v1-mappings.groupsio-service.svc", Data: []byte("svc")}}
	first := &blockingSource{fakeSource: &fakeSource{messages: messages}, entered: make(chan struct{}), release: make(chan struct{}), failed: errors.New("scan failed")}
	done := make(chan error, 1)
	go func() {
		_, err := s.importSource(ctx, first, true)
		done <- err
	}()
	<-first.entered

	_, err := s.importSource(ctx, &fakeSource{messages: messages}, true)
	require.ErrorIs(t, err, ErrImportBusy)
	require.Error(t, s.Ready(ctx))

	close(first.release)
	require.Error(t, <-done)
	require.Error(t, s.Ready(ctx))

	_, err = s.importSource(ctx, &fakeSource{messages: messages}, true)
	require.NoError(t, err)
	require.NoError(t, s.Ready(ctx))
}
