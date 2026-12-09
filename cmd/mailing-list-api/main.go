// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package main is the ITX mailing list proxy service that provides a lightweight proxy
// layer to the ITX GroupsIO API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/cmd/mailing-list-api/eventing"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/cmd/mailing-list-api/service"
	mailinglistservice "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	infraNATS "github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/nats"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/proxy"
	orchestrator "github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/service"
	logging "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/log"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/utils"

	"goa.design/clue/debug"
)

// Build-time variables set via ldflags.
var (
	Version   = "dev"
	BuildTime = "unknown"
	GitCommit = "unknown"
)

const (
	defaultPort             = "8080"
	gracefulShutdownSeconds = 25
)

func init() {
	logging.InitStructureLogConfig()
}

func main() {
	os.Exit(run())
}

// run is the entry point for the service logic. It returns a non-zero exit code on
// startup failure so that orchestrators and CI can trigger crash-loop backoff or
// mark the pipeline step as failed.
// Deferred functions (OTel shutdown, NATS close) are called when run() returns,
// before os.Exit fires in main.
func run() int {
	env := parseEnv()
	flags := parseFlags(env.Port)

	ctx := context.Background()

	// Set up OpenTelemetry SDK.
	// Command-line/environment OTEL_SERVICE_VERSION takes precedence over
	// the build-time Version variable.
	otelConfig := utils.OTelConfigFromEnv()
	if otelConfig.ServiceVersion == "" {
		otelConfig.ServiceVersion = Version
	}
	otelShutdown, err := utils.SetupOTelSDKWithConfig(ctx, otelConfig)
	if err != nil {
		slog.ErrorContext(ctx, "error setting up OpenTelemetry SDK", "error", err)
		return 1
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), gracefulShutdownSeconds*time.Second)
		defer cancel()
		if shutdownErr := otelShutdown(shutdownCtx); shutdownErr != nil {
			slog.ErrorContext(ctx, "error shutting down OpenTelemetry SDK", "error", shutdownErr)
		}
	}()

	slog.InfoContext(ctx, "starting ITX mailing list proxy service",
		"port", flags.Port,
		"version", Version,
		"build-time", BuildTime,
		"git-commit", GitCommit,
	)

	// Connect to NATS — all infrastructure that depends on it is built below.
	natsClient, err := setupNATS(ctx, env)
	if err != nil {
		slog.ErrorContext(ctx, "error connecting to NATS", "error", err)
		return 1
	}
	defer func() {
		if closeErr := natsClient.Close(); closeErr != nil {
			slog.ErrorContext(ctx, "error closing NATS client", "error", closeErr)
		}
	}()

	// Initialize authentication service.
	authSvc, err := service.NewAuthService(ctx, env.AuthSource, env.JWKSURL, env.JWTAudience, env.JWTMockPrincipal)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing authentication service", "error", err)
		return 1
	}

	// Initialize ID translator.
	translator, err := service.NewTranslator(ctx, env.TranslatorSource, env.TranslatorMappings, natsClient)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing translator", "error", err)
		return 1
	}

	// Initialize ITX proxy client.
	slog.InfoContext(ctx, "initializing GroupsIO service proxy")
	proxyClient, err := proxy.NewProxy(ctx, service.NewITXProxyConfig(env.ITXBaseURL, env.ITXClientID, env.ITXClientPrivateKey, env.ITXAuth0Domain, env.ITXAudience))
	if err != nil {
		slog.ErrorContext(ctx, "failed to initialize ITX proxy client", "error", err)
		return 1
	}
	slog.InfoContext(ctx, "ITX proxy client initialized")

	// Initialize message publisher.
	publisher, err := service.NewMessagePublisher(ctx, env.RepositorySource, natsClient)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing message publisher", "error", err)
		return 1
	}

	// Initialize committee project lookup.
	committeeLookup, err := service.NewCommitteeProjectLookup(ctx, env.RepositorySource, natsClient)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing committee project lookup", "error", err)
		return 1
	}

	// Build orchestrators.
	serviceReaderOrchestrator := orchestrator.NewGroupsIOServiceReaderOrchestrator(
		orchestrator.WithServiceReader(proxyClient),
		orchestrator.WithServiceReaderTranslator(translator),
	)
	serviceOrchestrator := orchestrator.NewGroupsIOServiceWriterOrchestrator(
		orchestrator.WithServiceWriter(proxyClient),
		orchestrator.WithServiceTranslator(translator),
	)
	mailingListReaderOrchestrator := orchestrator.NewGroupsIOMailingListReaderOrchestrator(
		orchestrator.WithMailingListReader(proxyClient),
		orchestrator.WithMailingListReaderTranslator(translator),
	)
	// Initialize access checker.
	accessChecker, err := service.NewAccessChecker(ctx, env.AccessCheckSource, natsClient)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing access checker", "error", err)
		return 1
	}

	mailingListOrchestrator := orchestrator.NewGroupsIOMailingListOrchestrator(
		orchestrator.WithMailingListWriter(proxyClient),
		orchestrator.WithMailingListTranslator(translator),
		orchestrator.WithMailingListEventReader(mailingListReaderOrchestrator),
		orchestrator.WithMailingListPublisher(publisher),
		orchestrator.WithMailingListServiceReader(serviceReaderOrchestrator),
		orchestrator.WithMailingListCommitteeProjectLookup(committeeLookup),
		orchestrator.WithMailingListAccessChecker(accessChecker),
	)
	memberReaderOrchestrator := orchestrator.NewGroupsIOMailingListMemberReaderOrchestrator(
		orchestrator.WithMemberReader(proxyClient),
	)
	memberWriterOrchestrator := orchestrator.NewGroupsIOMailingListMemberWriterOrchestrator(
		orchestrator.WithMemberWriter(proxyClient),
	)
	artifactReaderOrchestrator := orchestrator.NewGroupsIOArtifactReaderOrchestrator(
		orchestrator.WithArtifactReader(proxyClient),
	)
	artifactWriterOrchestrator := orchestrator.NewGroupsIOArtifactWriterOrchestrator(
		orchestrator.WithArtifactWriter(proxyClient),
	)

	syncDiffOrchestrator := orchestrator.NewSyncDiffOrchestrator(
		orchestrator.WithSyncDiffMailingListReader(mailingListReaderOrchestrator),
		orchestrator.WithSyncDiffITXSyncClient(proxyClient),
		orchestrator.WithSyncDiffAccessChecker(accessChecker),
		orchestrator.WithSyncDiffTranslator(translator),
	)

	syncApplyJobBindingStore, err := service.NewSyncApplyJobBindingStore(ctx, env.RepositorySource, natsClient)
	if err != nil {
		slog.ErrorContext(ctx, "error initializing sync-apply job binding store", "error", err)
		return 1
	}

	syncApplyOrchestrator := orchestrator.NewSyncApplyOrchestrator(
		orchestrator.WithSyncApplyMailingListReader(mailingListReaderOrchestrator),
		orchestrator.WithSyncApplyITXSyncClient(proxyClient),
		orchestrator.WithSyncApplyAccessChecker(accessChecker),
		orchestrator.WithSyncApplyTranslator(translator),
		orchestrator.WithSyncApplyJobBindingStore(syncApplyJobBindingStore),
	)

	realtimeAutoSyncOrchestrator := orchestrator.NewRealtimeAutoSyncOrchestrator(
		orchestrator.WithRealtimeAutoSyncMailingListReader(mailingListReaderOrchestrator),
		orchestrator.WithRealtimeAutoSyncMemberReader(memberReaderOrchestrator),
		orchestrator.WithRealtimeAutoSyncDiffComputer(syncDiffOrchestrator),
		orchestrator.WithRealtimeAutoSyncApplier(syncApplyOrchestrator),
		orchestrator.WithRealtimeAutoSyncEnabled(env.AutoSyncEnabled),
	)
	if !env.AutoSyncEnabled {
		slog.Info("realtime committee->mailing-list auto-sync disabled via AUTO_SYNC_ENABLED")
	}

	// userReader resolves an LFX account by email for the invite-acceptance data stream handler.
	userReader := infraNATS.NewUserReader(natsClient, slog.Default())

	// ---- LFID invite feature ----
	// Initialise invite deps when InvitesEnabled=true.  The acceptance subscriber
	// starts independently of EventingEnabled so that enrichment works even when
	// the data stream consumer is not running on this replica.
	var (
		inviteSender *infraNATS.NATSInviteSender
		inviteAccSub *eventing.InviteAcceptedSubscriber
	)
	if env.InvitesEnabled {
		inviteSender = infraNATS.NewInviteSender(natsClient, slog.Default())

		inviteAccSub = eventing.NewInviteAcceptedSubscriber(natsClient, proxyClient, slog.Default())
		if err := inviteAccSub.Start(ctx); err != nil {
			slog.ErrorContext(ctx, "failed to start invite_accepted subscriber; continuing without it",
				"error", err)
			inviteAccSub = nil
		} else {
			slog.InfoContext(ctx, "invite_accepted subscriber started")
		}
	} else {
		slog.InfoContext(ctx, "LFID invite feature disabled (INVITES_ENABLED not set to true)")
	}

	// Real-time auto sync (issue #4023): react to committee-member events so that a
	// committee membership change on a mailing list configured with sync_mode auto_c_to_ml
	// propagates without a manual "Sync Now". The Groups.io-side (auto_ml_to_c) direction is
	// not this service's concern: ITX's committee-association webhook handler already
	// propagates Groups.io subscribe/unsubscribe events straight to the LFX committee API in
	// real time for any subgroup in auto_ml_to_c mode, regardless of how it was configured.
	committeeMemberSub := eventing.NewCommitteeMemberSubscriber(
		natsClient, mailingListReaderOrchestrator, realtimeAutoSyncOrchestrator, slog.Default())
	if err := committeeMemberSub.Start(ctx); err != nil {
		slog.ErrorContext(ctx, "failed to start committee_member subscriber; continuing without it",
			"error", err)
		committeeMemberSub = nil
	} else {
		slog.InfoContext(ctx, "committee_member subscriber started")
	}

	// Create the mailing list API service.
	mailingListSvc := service.NewMailingListAPI(
		authSvc,
		natsClient,
		serviceReaderOrchestrator,
		serviceOrchestrator,
		mailingListReaderOrchestrator,
		mailingListOrchestrator,
		memberReaderOrchestrator,
		memberWriterOrchestrator,
		artifactReaderOrchestrator,
		artifactWriterOrchestrator,
		accessChecker,
		syncDiffOrchestrator,
		syncApplyOrchestrator,
	)

	// Wrap the service in GOA endpoints.
	mailingListServiceEndpoints := mailinglistservice.NewEndpoints(mailingListSvc)
	if flags.Debug {
		mailingListServiceEndpoints.Use(debug.LogPayloads())
	}

	// errc carries unexpected HTTP listener failures (non-ErrServerClosed).
	// OS signals are handled separately via the signals channel so the two
	// trigger types can be distinguished and the correct exit code returned.
	errc := make(chan error, 1)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)

	addr := ":" + flags.Port
	if flags.Bind != "*" {
		addr = flags.Bind + ":" + flags.Port
	}

	// shutdownCtxC is a buffered channel (cap 1) used to share the single absolute
	// shutdown deadline between run() and setupHTTPServer's goroutine.
	shutdownCtxC := make(chan context.Context, 1)

	// Start data stream processor for v1 DynamoDB KV events (optional).
	// This must succeed before we start accepting HTTP traffic so that a KV
	// bucket misconfiguration fails fast rather than silently serving requests
	// while the background processor is broken.
	if err := handleDataStream(ctx, &wg, env, natsClient, publisher, inviteSender, userReader); err != nil {
		slog.ErrorContext(ctx, "FATAL: failed to start data stream processor", "error", err)
		cancel()
		return 1
	}

	// All dependencies confirmed — begin accepting HTTP traffic.
	setupHTTPServer(ctx, addr, mailingListServiceEndpoints, &wg, errc, flags.Debug, env.KODataPath, shutdownCtxC)

	// Wait for a shutdown trigger — either an OS signal or an unexpected HTTP listener error.
	httpFailure := false
	select {
	case sig := <-signals:
		slog.InfoContext(ctx, "received shutdown signal, stopping servers", "signal", sig)
	case err := <-errc:
		slog.ErrorContext(ctx, "HTTP server failed; initiating shutdown", "error", err)
		httpFailure = true
	}

	// Create the shutdown deadline once and share it with the HTTP goroutine via
	// shutdownCtxC, then cancel ctx immediately so setupHTTPServer's goroutine (which
	// blocks on <-ctx.Done() before ever reading shutdownCtxC) can start srv.Shutdown
	// right away instead of waiting for the subscriber drains below to finish first —
	// each drain can take up to tens of seconds, and cancelling only after both drains
	// completed left HTTP shutdown unable to even begin until then, risking the pod's
	// termination grace period expiring (SIGKILL) before HTTP shutdown ever started.
	// inviteAccSub and committeeMemberSub each manage their own context/deadline
	// internally (see Stop/Stop(deadlineCtx)), so cancelling ctx here does not cut
	// their drains short.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), gracefulShutdownSeconds*time.Second)
	defer shutdownCancel()
	shutdownCtxC <- shutdownCtx
	cancel()

	// Stop the invite_accepted and committee_member subscribers concurrently, each bounded by
	// the same shutdownCtx deadline so a stuck drain cannot run past it either. Both run
	// concurrently with HTTP shutdown (triggered above). Calling these sequentially would let a
	// slow invite_accepted drain consume the whole shutdown budget before the committee_member
	// drain even starts, leaving its subscriptions live and still accepting events the entire
	// time.
	var subWG sync.WaitGroup
	if inviteAccSub != nil {
		subWG.Add(1)
		go func() {
			defer subWG.Done()
			inviteAccSub.Stop(shutdownCtx)
		}()
	}
	if committeeMemberSub != nil {
		subWG.Add(1)
		go func() {
			defer subWG.Done()
			committeeMemberSub.Stop(shutdownCtx)
		}()
	}
	subWG.Wait()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		slog.InfoContext(ctx, "graceful shutdown completed")
	case <-shutdownCtx.Done():
		slog.WarnContext(ctx, "graceful shutdown timed out")
	}

	if httpFailure {
		return 1
	}
	return 0
}
