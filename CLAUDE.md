# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

### Development Workflow
- `make setup` - Setup development environment and install dependencies
- `make apigen` - Generate GOA API code from design files (run after modifying design/*.go)
- `make build` - Build the application for local development
- `make run` - Build and run the service locally on port 8080
- `make test` - Run all tests with race detection and coverage
- `make lint` - Run golangci-lint for code quality checks
- `make all` - Complete pipeline: setup, lint, test, build

### Docker & Deployment
- `make docker-build` - Build Docker image
- `make docker-run` - Run service in Docker container locally
- `make helm-install` - Deploy to Kubernetes using Helm
- `make helm-install-local` - Deploy to Kubernetes with mock authentication for local testing

## Architecture

### GOA Framework
This service uses GOA v3 for API design and code generation:
- API design definitions are in `cmd/mailing-list-api/design/`
- Generated code is in `gen/` directory (never edit manually)
- Run `make apigen` after modifying design files
- Service implementations are in `cmd/mailing-list-api/service/`

### API Endpoint Documentation

**Whenever you add, remove, or change an endpoint in `cmd/mailing-list-api/design/mailing_list.go`, you MUST update `docs/api-endpoints.md`:**

- Add/remove the row in the relevant summary table
- Add/remove/update the corresponding curl example in the Examples section

This applies to method changes, path changes, new endpoints, and deleted endpoints.

### Update semantics (PUT, PATCH, ETag)

The platform policy for `PUT`, `PATCH`, and `ETag`/`If-Match` is at
https://github.com/linuxfoundation/lfx-skills/blob/main/skills/lfx-platform-architecture/references/update-semantics-policy.md

A new or changed PUT or PATCH must state in its Goa description whether it is a full replace, a merge, or a targeted action (and describe a targeted action's actual effects), and must declare its If-Match behavior. New endpoints on v2-owned resources use 412 for a stale value and 428 for a missing one; an existing endpoint states the status codes it returns today (this service forwards an optional If-Match to ITX and has no 428).

What this repo returns today: the three GroupsIO `PUT` endpoints (service, mailing list, member) forward only the fields the request supplies to ITX (merge-like, not full replacement; constrained fields such as enums, UUIDs and emails are still validated and an empty value is rejected with 400, and a subgroup PUT with committee_uid and service_id sets project_id from the service, replacing any project_uid sent) and take an optional `If-Match`: a stale value returns 412, a missing value applies the update unconditionally (no 428). Their descriptions say so. The GroupsIO artifact `PUT` (rename) is a targeted action on an ITX-owned record: it changes only the display name and does not honor `If-Match` (last write wins, no 412 or 428); its description says so.

### Indexer Contract Documentation

**Whenever you add, remove, or change what this service sends to the indexer (tags, schema fields, IndexingConfig, access messages), you MUST update `docs/indexer-contract.md`:**

- Update the relevant resource type section (schema, tags, access control, search behavior, parent references)
- Add a new resource type section if a new indexed type is introduced

### Clean Architecture Structure
The codebase follows hexagonal/clean architecture principles:

**Domain Layer** (`internal/domain/`):
- `model/` - Domain entities (GrpsioMailingList, GrpsioService)
- `port/` - Interface definitions for external dependencies (auth, project readers, grpsio service)

**Infrastructure Layer** (`internal/infrastructure/`):
- `auth/` - JWT authentication using Heimdall tokens
- `nats/` - NATS messaging client, JetStream KV access (`v1-objects`, `groupsio-subgroup-service-index`; `v1-mappings` only as legacy state), and mapping store abstractions
- `mock/` - Mock implementations for testing (auth, grpsio service)

**Application Layer**:
- `cmd/mailing-list-api/service/` - GOA service implementations
- `internal/service/` - Domain service implementations
  - `grpsio_service_reader.go`, `grpsio_service_writer.go` - GroupsIO service orchestrators
  - `grpsio_mailing_list_reader.go`, `grpsio_mailing_list_writer.go` - Mailing list orchestrators
  - `grpsio_member_reader.go`, `grpsio_member_writer.go` - Member orchestrators
  - `grpsio_webhook_processor.go` - Webhook event processor
  - `datastream_service_handler.go` - v1 DynamoDB KV event processor for GroupsIO services
  - `datastream_member_handler.go` - v1 DynamoDB KV event processor for GroupsIO members
  - `datastream_subgroup_handler.go` - v1 DynamoDB KV event processor for GroupsIO subgroups

**Middleware Layer** (`internal/middleware/`):
- `authorization.go` - JWT-based authorization middleware
- `request_id.go` - Request ID injection middleware

### Authentication & Authorization
- Uses JWT tokens from Heimdall service
- Principal extraction from custom claims: `HeimdallClaims{Principal, Email}`
- JWT validation with PS256 algorithm and JWKS endpoint
- Context-based principal propagation using `constants.PrincipalContextID`

### NATS Integration
- **JetStream KV**: Reads `v1-objects` (v1 DynamoDB CDC from lfx-v1-sync-helper); `v1-mappings` is legacy state, read only by the offline `scripts/migrate_event_state`; maintains the service-to-mailing-list lookup in `groupsio-subgroup-service-index`
- **Processing-state storage:** Eventing now uses service-owned Postgres tables and requires `MAILING_LIST_STATE_DATABASE_URL` plus a verified offline cutover. Only the native `groupsio-subgroup-service-index` stays in KV; canonical project/committee reads use the helper RPC. See `docs/event-state-postgres.md`; older `v1-mappings` descriptions below refer to legacy encodings, not runtime bucket access.
- **Message Publishing**: Publishes indexing and access control events
- **Data Stream**: Subscribes to v1 DynamoDB KV events for data migration/sync
- **Connection Management**: Reconnection handling and readiness checks
- **Queue Groups**: Uses `lfx-v2-mailing-list-api` queue for load balancing

#### NATS Subjects (Publishing)
- `lfx.index.groupsio_service` - Service indexing
- `lfx.index.groupsio_mailing_list` - Mailing list indexing
- `lfx.index.groupsio_member` - Member indexing
- `lfx.fga-sync.update_access` - Access control create/update (services and mailing lists; generic subject from `fgaconstants.GenericUpdateAccessSubject`)
- `lfx.fga-sync.delete_access` - Access control deletion (services and mailing lists; generic subject from `fgaconstants.GenericDeleteAccessSubject`)
- `lfx.fga-sync.member_put` - Member access grant on create/update (generic subject from `fgaconstants.GenericMemberPutSubject`)
- `lfx.fga-sync.member_remove` - Member access revocation on delete (generic subject from `fgaconstants.GenericMemberRemoveSubject`)

### Error Handling
Custom error types in `pkg/errors/`:
- `NewServiceUnavailable()` - For infrastructure failures
- `NewUnexpected()` - For unexpected conditions
- Structured logging with slog package throughout

### Request Context
Request-scoped data flows through context.Context:
- Request IDs via middleware
- Principal from JWT auth
- Context keys defined in `pkg/constants/context.go`
- Storage constants defined in `pkg/constants/storage.go`

## Development Notes

### Go version

This repo targets Go 1.27.x (currently 1.27.4, the latest patch). This
supersedes the Go version policy in the `lfx-megalinter` skill, which targets
the latest stable minor minus one: don't move `go.mod` back to Go 1.26. Take
every 1.27.x patch release, and update `go.mod`, `GO_VERSION` in the
`Makefile` and `README.md` together. Release images are built with the Go in
`go.mod` (`ko-build-tag.yaml` uses `go-version-file: go.mod`).

MegaLinter (v10.2.0) runs Go 1.26.10 in its image, so
`.github/workflows/mega-linter.yml` sets `GOTOOLCHAIN: auto` to let its Go
linters download the `go.mod` toolchain. Its bundled golangci-lint 2.15.0 is
built with Go 1.27.0 and lints this module; `GOLANGCI_LINT_VERSION` in the
`Makefile` matches it. osv-scanner's govulncheck call analysis is built with
Go 1.26 and cannot load it, so osv-scanner falls back to matching
vulnerabilities by version: any known vulnerability in a dependency version
fails the check, reachable or not.

There's no built-in `go` subcommand to look up the latest patch release for
a given minor version -- query the official `go.dev/dl` JSON feed instead:

```bash
# Find the latest patch release for the minor version pinned in go.mod.
MINOR=$(grep '^go ' go.mod | awk '{print $2}' | cut -d. -f1,2)
curl -s "https://go.dev/dl/?mode=json&include=all" \
  | jq -r --arg m "go${MINOR}." '.[].version | select(startswith($m))' \
  | sort -V | tail -1
```

### Adding New Endpoints
1. Define API contract in `cmd/mailing-list-api/design/mailing_list.go`
2. Run `make apigen` to generate boilerplate
3. Implement service methods in `cmd/mailing-list-api/service/`
4. Add domain models to `internal/domain/model/` if needed
5. Create infrastructure adapters in `internal/infrastructure/` for external dependencies
6. Add middleware in `internal/middleware/` for cross-cutting concerns

### Testing Strategy
- Unit tests alongside source files (`*_test.go`)
- Mock implementations in `internal/infrastructure/mock/`
- Integration tests use testify/suite patterns
- Run individual test: `go test -v ./path/to/package -run TestName`
- Run with coverage: `go test -v -race -coverprofile=coverage.out ./...`
- Always run `make test` before committing

### Configuration
Environment-based configuration for:
- `NATS_URL` - NATS server connection (default: `nats://lfx-platform-nats.lfx.svc.cluster.local:4222`)
- `JWT_AUDIENCE` and `JWKS_URL` - Authentication configuration
- `GROUPSIO_SOURCE` - Set to `mock` to bypass Groups.io API calls
- `AUTH_SOURCE` - Set to `mock` to bypass JWT authentication
- `REPOSITORY_SOURCE` - Set to `mock` to use in-memory storage
- Service runs on port 8080 by default

### Key Files to Understand
- [`cmd/mailing-list-api/main.go`](cmd/mailing-list-api/main.go) - Application entry point, service initialization
- [`internal/infrastructure/proxy/`](internal/infrastructure/proxy/) - ITX proxy client and converters
- [`internal/service/datastream_member_handler.go`](internal/service/datastream_member_handler.go) - v1 KV event processing for members
- [`pkg/constants/subjects.go`](pkg/constants/subjects.go) - NATS subject definitions

### Local Development & Testing

#### Environment Variables
For local testing with mocks:
- `export NATS_URL=nats://localhost:4222`
- `export AUTH_SOURCE=mock`
- `export REPOSITORY_SOURCE=mock`
- `export GROUPSIO_SOURCE=mock`
- `export JWT_AUTH_DISABLED_MOCK_LOCAL_PRINCIPAL="test-user"`

#### Local Kubernetes Deployment with Mock Authentication
For comprehensive integration testing using local Kubernetes cluster:

1. **Deploy with Mock Authentication**:
   ```bash
   make helm-install-local
   ```
   This deploys the service with:
   - `AUTH_SOURCE=mock` - Bypasses JWT validation
   - `JWT_AUTH_DISABLED_MOCK_LOCAL_PRINCIPAL=test-super-admin` - Mock principal
   - `openfga.enabled=false` - Disables authorization
   - `heimdall.enabled=false` - Bypasses middleware

2. **Run Integration Tests**:
   ```bash
   ./scripts/integration_test_mailing_list.sh
   ```

3. **Test Individual Endpoints**:
   ```bash
   # Any Bearer token works with mock auth
   curl -H "Authorization: Bearer <your-token>" \
        http://lfx-v2-mailing-list-service.lfx.svc.cluster.local:8080/services
   ```

#### Helm Values Files
- `charts/lfx-v2-mailing-list-service/values.yaml` - Default configuration; pulls image from GHCR (`ghcr.io/...`), `pullPolicy: IfNotPresent`. Used by `make helm-install`. Do not commit local overrides here.
- `charts/lfx-v2-mailing-list-service/values.local.yaml` - Not tracked by git. User-created override file for local development. Used by `make helm-install-local`.
- `charts/lfx-v2-mailing-list-service/values.local.example.yaml` - Tracked example to copy from. Sets `image.repository: linuxfoundation/lfx-v2-mailing-list-service`, `image.tag: latest`, `image.pullPolicy: Never` for use with locally-built images.

**Two deployment modes:**
1. **Run from GHCR (no local code changes)**: `make helm-install` — pulls the published image, no docker build needed.
2. **Run local code changes**: Copy the example file (`cp charts/lfx-v2-mailing-list-service/values.local.example.yaml charts/lfx-v2-mailing-list-service/values.local.yaml`), then `make docker-build && make helm-install-local` — uses the locally-built image.

**⚠️ Security Warning**: Never use mock authentication in production environments.

### GroupsIO Integration & Mocking

#### GroupsIO Client Architecture
The service integrates with Groups.io API through a clean orchestrator pattern:

```go
// Orchestrator with nil-safe design
type grpsIOWriterOrchestrator struct {
    groupsClient *groupsio.Client // May be nil for mock/disabled mode
}

// Usage pattern throughout service
if o.groupsClient != nil {
    result, err := o.groupsClient.CreateGroup(ctx, domain, options)
    // Handle Groups.io operations
} else {
    // Mock mode: operations bypassed, domain logic continues
}
```

#### Mock Configuration
- **Production**: `GROUPSIO_SOURCE=groupsio` - Uses actual Groups.io API client
- **Testing**: `GROUPSIO_SOURCE=mock` - Returns nil client, enables pure domain testing
- **Domain Logic**: All business logic flows through `MockRepository` in `internal/infrastructure/mock/grpsio.go`
- **Error Simulation**: Comprehensive error testing available through domain mock

#### Benefits of This Pattern
1. **Clean Separation**: Infrastructure (HTTP calls) vs Domain (business logic)
2. **Nil-Safe**: Orchestrator gracefully handles disabled Groups.io integration
3. **Testable**: Domain logic fully tested without external API dependencies
4. **Configurable**: Easy switching between mock and real modes

### Committee–Mailing List Sync

`sync_mode` (`manual` | `auto_c_to_ml` | `auto_ml_to_c`) controls the direction of automatic membership sync between a mailing list and its attached committee. ITX is the system of record for this value — it's proxied straight through on the wire (`proxy.subgroupWire.SyncMode`, `internal/infrastructure/proxy/types.go` and `converters.go`), not stored as v2-local state.

Two endpoints let an admin reconcile a mailing list against its linked committee using that mode:
- `GET /groupsio/mailing-lists/:uid/sync-diff` — `SyncDiffOrchestrator` (`internal/service/grpsio_sync_diff.go`)
- `POST /groupsio/mailing-lists/:uid/sync-apply` — `SyncApplyOrchestrator` (`internal/service/grpsio_sync_apply.go`)

Both orchestrators are thin proxies: they resolve the mailing list's committee UID and `sync_mode` to a direction, then delegate the actual reconciliation to ITX's own async sync-diff/sync-apply job engine (`itx-service-groupsio`) via `port.ITXSyncClient` (`internal/infrastructure/proxy/itx_sync.go`) — `POST .../sync-diff` or `.../sync-apply` to start a job, then poll `GET .../sync-diff/:job_id` or `.../sync-apply/:job_id` until it completes (`internal/service/sync_job_poll.go`). ITX computes the diff/apply against its own committee-member and Groups.io-subscriber data, including voting-status filtering and email-conflict detection — this service does not reimplement any of that locally, and has no NATS-based committee-membership lookup for this purpose.

**How the proxied-only sync (no admin action) still works in ITX/v1, independent of the above:**
- `groups_subgroups.go` (API) — publishes `CommitteeAssociated`, `CommitteeChanged`, and `CommitteeUnassociated` SNS events on subgroup committee config changes.
- `cmd/committee-association` (Lambda) — consumes those events via SQS:
  - `CommitteeAssociated`: full member sync into the mailing list.
  - `CommitteeUnassociated`: removes all committee-type members from the list.
  - `CommitteeChanged`: diffs old vs. new `AllowedVotingStatuses` filters — removes members who no longer match, adds members who now do.
  - `CommitteeMemberV2Created` / `CommitteeMemberV2Deleted`: individual member add/remove.

**Intentional gap in the proxied system:** when a committee is associated with a subgroup that previously had none (via `PUT`), the `CommitteeAssociated` event is deliberately not fired (commented out in `groups_subgroups.go`). Pre-existing product decision, out of scope.

### Committee Member Sync

There are now two independent paths that keep a mailing list in sync with its linked committee's membership. Both ultimately call the same ITX proxy endpoints this service exposes — neither reimplements committee-membership resolution locally.

**v1/proxied path (handled entirely outside this service):** `project-management` publishes SNS events (`CommitteeMemberV2Created`, `CommitteeMemberV2Deleted`, `CommitteeV2Deleted`), and `itx-service-groupsio` publishes `CommitteeChanged` when a subgroup's committee association or filters are updated. Those events flow through SQS into the `committee-association` Lambda (`cmd/committee-association` in `itx-service-groupsio`), which calls this service's ITX proxy endpoints to subscribe or remove members in Groups.io. This service only needs to correctly proxy those calls.

**v2 realtime auto-sync path (issue #4023, implemented in this service):** `CommitteeMemberSubscriber` (`cmd/mailing-list-api/eventing/committee_member_subscriber.go`) subscribes to committee-api's NATS `committee_member.created`/`.updated`/`.deleted` events. On each event it resolves the affected committee's linked mailing lists and, for every list configured with `sync_mode: auto_c_to_ml`, calls `RealtimeAutoSyncOrchestrator.TriggerAutoSync` (`internal/service/realtime_auto_sync.go`) — which re-runs the same `ComputeSyncDiff` + `ApplySyncDiff` reconciliation a manual "Sync Now" would, gated so only adds (never removes on a public list) propagate automatically. This keeps automatic and manual sync identical by construction instead of hand-resolving the single changed member. Processing is best-effort and not retried on failure; per-entry `SyncApplyOutcomeFailed` results are logged (not silently dropped) since there is no HTTP caller to surface them to.

**Linked-list discovery contract (issue #5750):** `ListMailingLists` translates IDs and calls `GET /v2/groupsio_subgroup?committee_id=<v1-id>` (not `committee`, which is the subgroup record field). ITX requires exactly one selector and returns `data` plus `meta.total_results` (the upstream Go field `Metadata` serializes as `meta`); an unknown/missing envelope is an error, not an empty result. When both project and committee filters are supplied, the proxy queries by committee and filters the unpaginated committee response by project locally. A valid `data: []` response is a clean no-op for an unlinked committee. HTTP regression tests live in `internal/infrastructure/proxy/itx_mailing_list_test.go`.

**Backend kill switch (issue #4878):** `AUTO_SYNC_ENABLED` (defaults to enabled; set to `false` to disable) gates `TriggerAutoSync` itself — the single choke point both the subscriber's trigger and the auto-sync-driven `ApplySyncDiff` call go through — so disabling it stops the entire v2 realtime auto-sync path independent of the frontend LaunchDarkly flag (which only controls whether the UI offers the setting). Manual "Sync Now" (`POST /groupsio/mailing-lists/:uid/sync-apply`) never goes through `TriggerAutoSync`, so it is unaffected by this switch.

The two paths are independent and can both be active for the same mailing list; they converge on the same ITX sync-apply job engine, so neither can diverge from what a manual sync would produce.

### Testing the Data Stream Processor
To test the v1 DynamoDB KV event processor locally:

1. **Start the service with mock mode**:
   ```bash
   export NATS_URL=nats://localhost:4222
   export AUTH_SOURCE=mock
   export REPOSITORY_SOURCE=mock
   export GROUPSIO_SOURCE=mock
   export JWT_AUTH_DISABLED_MOCK_LOCAL_PRINCIPAL="test-user"
   make run
   ```

2. **Run unit tests**:
   ```bash
   go test -v ./internal/service/...
   ```
