// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// migrate_event_state is the explicit offline import of mailing-list-owned
// legacy mappings state. It creates only short-lived in-memory read consumers
// (deleted afterwards) and never changes streams, existing consumers or
// deployed writer settings.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/eventstate"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// runTimeout bounds the whole run. The apply imports every entry one at a time
// (a create and a read-back each, committed separately), so a large bucket needs
// far more than the scan alone; a run that hits this limit stops without a
// checkpoint and must be rerun.
const runTimeout = 8 * time.Hour

func run() error {
	apply := flag.Bool("apply", false, "apply schema, import and verify state; all legacy mappings writers must already be stopped")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	s, err := eventstate.Open(ctx, os.Getenv("MAILING_LIST_STATE_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	nc, err := nats.Connect(os.Getenv("NATS_URL"), nats.Timeout(10*time.Second))
	if err != nil {
		return err
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	n, err := s.Import(ctx, js, *apply)
	if err == nil {
		slog.Info("mailing-list state migration verified", "entries", n, "applied", *apply)
	}
	return err
}
func main() {
	if err := run(); err != nil {
		slog.Error("mailing-list state migration failed; verify cutover state before retrying", "failure_category", eventstate.MigrationFailureCategory(err))
		os.Exit(1)
	}
}
