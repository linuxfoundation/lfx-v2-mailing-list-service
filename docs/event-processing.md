# Event Processing

## Overview

The mailing list service implements a NATS JetStream KV-bucket event processor that syncs GroupsIO entities (services, mailing lists, and members) from v1 DynamoDB into v2 — enabling real-time data synchronization without manual intervention.

The pipeline is driven by the `lfx-v1-sync-helper` component, which writes DynamoDB change events into the `v1-objects` KV bucket. The mailing list service consumes those events, transforms them into v2 domain models, and publishes the results to the indexer and access-control (FGA-sync) services.

Processing/relationship/invitation state is now in service-owned Postgres tables;
legacy `v1-mappings` key names in this guide describe the handler port encoding,
not runtime bucket access. See [Postgres state and cutover](event-state-postgres.md).

---

## Architecture

### Components

```mermaid
graph TD
    DDB[DynamoDB v1]
    SH[lfx-v1-sync-helper]
    KV1[NATS KV: v1-objects]
    EP[EventProcessor<br/>mailing-list-service]
    KV2[Mailing-list-owned Postgres<br/>processing state]
    KVI[NATS KV: groupsio-subgroup-service-index<br/>service-to-list lookup]
    IDX[Indexer Service<br/>OpenSearch]
    FGA[FGA-Sync Service<br/>OpenFGA]

    DDB -->|CDC stream| SH
    SH -->|PUT/DEL to KV| KV1
    KV1 -->|JetStream consumer| EP
    EP <-->|read/write mappings| KV2
    EP <-->|read/write service lookup| KVI
    EP -->|index messages| IDX
    EP -->|access messages| FGA
```

### Key Prefix → Entity Mapping

| KV Key Prefix | Entity Type |
|---|---|
| `itx-groupsio-v2-service.<uid>` | GroupsIO Service |
| `itx-groupsio-v2-subgroup.<uid>` | Mailing List (subgroup) |
| `itx-groupsio-v2-member.<uid>` | Member |

---

## Event Flow

### Create / Update Flow

```mermaid
sequenceDiagram
    participant KV as v1-objects KV
    participant EP as EventProcessor
    participant MP as Mailing-list Postgres
    participant IDX as Indexer
    participant FGA as FGA-Sync

    KV->>EP: PUT event (key + payload)
    EP->>EP: Strip $KV prefix → bare key
    EP->>EP: Decode JSON/msgpack payload
    EP->>MP: resolveAction(key)<br/>missing/tombstone → Created<br/>present → Updated
    EP->>EP: transformTo<Entity>(data)
    EP->>IDX: Publish IndexerMessage (Created|Updated)
    EP->>FGA: Publish AccessMessage (lfx.fga-sync.update_access)
    EP->>MP: putMapping(key, uid)
```

### Delete Flow

Deletes arrive in two forms:

- **Soft delete** — a regular PUT payload that contains the `_sdc_deleted_at` field (injected by `lfx-v1-sync-helper` on DynamoDB REMOVE events).
- **Hard delete / PURGE** — a KV message with the `Kv-Operation: DEL` or `Kv-Operation: PURGE` header.

```mermaid
sequenceDiagram
    participant KV as v1-objects KV
    participant EP as EventProcessor
    participant MP as Mailing-list Postgres
    participant IDX as Indexer
    participant FGA as FGA-Sync

    KV->>EP: DEL/PURGE event (or PUT with _sdc_deleted_at)
    EP->>MP: isTombstoned(key)?
    alt already tombstoned
        EP->>EP: ACK (duplicate, skip)
    else not tombstoned
        EP->>IDX: Publish IndexerMessage (Deleted)
        EP->>FGA: Publish AccessMessage (lfx.fga-sync.delete_access)
        EP->>MP: putTombstone(key)
    end
```

### Parent Dependency (Ordering Guarantee)

To avoid orphaned documents in OpenSearch, child entities wait for their parent to be processed first:

```mermaid
graph LR
    S[Service<br/>itx-groupsio-v2-service] --> SG[Subgroup / Mailing List<br/>itx-groupsio-v2-subgroup]
    SG --> M[Member<br/>itx-groupsio-v2-member]
```

- A **subgroup** event is NAK'd if its parent service is not processed in Postgres.
- A **member** event is NAK'd if its parent subgroup is not processed in Postgres.
- A **message** event is NAK'd if its `group_id` lookup is missing from Postgres.

### Reverse Index (group_id → UID)

Members store a `group_id` (Groups.io numeric ID) rather than the v2 `mailing_list_uid`. When the subgroup handler successfully processes a mailing list, it writes a reverse index entry:

```
v1-mappings key:  groupsio-subgroup-gid.<group_id>
value:            <mailing_list_uid>
```

The member and message handlers read this entry to resolve the parent `MailingListUID` before building the indexer message.

### Service-to-Mailing-List Index

After writing the gid and project mappings needed by other events, the subgroup handler maintains two keys in the dedicated `groupsio-subgroup-service-index` KV bucket. These allow a service event to enumerate its mailing lists without scanning all subgroup records. Moves and deletes tombstone the old service key; lookups verify the index, parent and live subgroup mapping values. A dry-run-first [backfill script](../scripts/backfill_subgroup_service_index/README.md) populates the index for previously processed subgroups.

---

## Data Transformation

### Service (`GrpsIOService`)

| v1 DynamoDB field | v2 model field |
|---|---|
| `group_service_type` | `Type` |
| `domain` | `Domain` |
| `group_id` | `GroupID` |
| `prefix` | `Prefix` |
| `project_id` | `ProjectUID` |
| `proj_id` | `ProjectSlug` |
| `writers` | `GrpsIOServiceSettings.Writers` |
| `auditors` | `GrpsIOServiceSettings.Auditors` |
| `created_at` | `CreatedAt` |
| `last_modified_at` | `UpdatedAt` |
| `last_system_modified_at` | `SystemUpdatedAt` |
| _(hardcoded)_ | `Source = "v1-sync"` |

### Mailing List / Subgroup (`GrpsIOMailingList`)

| v1 DynamoDB field | v2 model field |
|---|---|
| `group_id` | `GroupID` |
| `group_name` | `GroupName` |
| `visibility` equals `public` (any casing) | `Public` |
| `visibility` (lowercased; `private` becomes `approval_required`) | `AudienceAccess` |
| `type` | `Type` |
| `description` | `Description` |
| `title` | `Title` |
| `subject_tag` | `SubjectTag` |
| `url` | `URL` |
| `flags` | `Flags` |
| `subscriber_count` | `SubscriberCount` |
| `parent_id` | `ServiceUID` |
| `project_id` | `ProjectUID` |
| `committee` | `Committees[0].UID` |
| `committee_filters` | `Committees[0].AllowedVotingStatuses` |
| `created_at` | `CreatedAt` |
| `last_modified_at` | `UpdatedAt` |
| `last_system_modified_at` | `SystemUpdatedAt` |
| _(hardcoded)_ | `Source = "v1-sync"` |

### Member (`GrpsIOMember`)

| v1 DynamoDB field | v2 model field |
|---|---|
| `member_id` | `MemberID` |
| `group_id` | `GroupID` |
| `user_id` | `UserID` |
| `full_name` (split on first space) | `FirstName`, `LastName` |
| `email` | `Email` |
| `organization` | `Organization` |
| `job_title` | `JobTitle` |
| `groups_email` | `GroupsEmail` |
| `groups_full_name` | `GroupsFullName` |
| `committee_email` | `CommitteeEmail` |
| `committee_full_name` | `CommitteeFullName` |
| `committee_id` | `CommitteeID` |
| `role` | `Role` |
| `voting_status` | `VotingStatus` |
| `member_type` | `MemberType` |
| `delivery_mode` | `DeliveryMode` |
| `delivery_mode_list` | `DeliveryModeList` |
| `mod_status` | `ModStatus` |
| `status` | `Status` |
| `created_at` | `CreatedAt` |
| `last_modified_at` | `UpdatedAt` |
| `last_system_modified_at` | `SystemUpdatedAt` |
| _(resolved from reverse index)_ | `MailingListUID` |
| _(hardcoded)_ | `Source = "v1-sync"` |

> Note: Members publish `lfx.fga-sync.member_put` on create/update and `lfx.fga-sync.member_remove` on delete to manage per-user access to the parent `groupsio_mailing_list` — distinct from the `update_access`/`delete_access` messages used for services and mailing lists.

---

## NATS Subjects Published

| Entity | Subject | Notes |
|---|---|---|
| Service | `lfx.index.groupsio_service` | All actions (Created / Updated / Deleted) |
| Service | `lfx.index.groupsio_service_settings` | Created / Updated only (when writers/auditors present) |
| Service | `lfx.fga-sync.update_access` | Created / Updated only (`fgaconstants.GenericUpdateAccessSubject`) |
| Service | `lfx.fga-sync.delete_access` | Deleted only (`fgaconstants.GenericDeleteAccessSubject`) |
| Mailing List | `lfx.index.groupsio_mailing_list` | All actions (Created / Updated / Deleted) |
| Mailing List | `lfx.index.groupsio_mailing_list_settings` | Created / Updated only (when writers/auditors present) |
| Mailing List | `lfx.fga-sync.update_access` | Created / Updated only (`fgaconstants.GenericUpdateAccessSubject`) |
| Mailing List | `lfx.fga-sync.delete_access` | Deleted only (`fgaconstants.GenericDeleteAccessSubject`) |
| Member | `lfx.index.groupsio_member` | All actions (Created / Updated / Deleted) |
| Member | `lfx.fga-sync.member_put` | Created / Updated only (`fgaconstants.GenericMemberPutSubject`) |
| Member | `lfx.fga-sync.member_remove` | Deleted only (`fgaconstants.GenericMemberRemoveSubject`) |

---

## Deduplication

Service-owned Postgres tables track processing state. The key/value forms below
are compatibility encodings at the handler port, not physical KV storage:

| State | Key Pattern | Value |
|---|---|---|
| Synced (service) | `groupsio-service.<uid>` | `<uid>` |
| Synced (subgroup) | `groupsio-subgroup.<uid>` | `<uid>` |
| Synced (member) | `groupsio-member.<uid>` | `<uid>` |
| Reverse index | `groupsio-subgroup-gid.<group_id>` | `<uid>` |
| Deleted (tombstone) | any of the above | `!del` |

On consumer redelivery, tombstone markers prevent duplicate downstream operations. Missing keys and tombstoned entries are both treated as "never seen" for create-vs-update resolution.

The separate `groupsio-subgroup-service-index` bucket stores:

| Mapping | Key Pattern | Value |
|---|---|---|
| Mailing lists by service | `groupsio-subgroup-service.<service_uid>.<uid>` | `<uid>` |
| Mailing list parent service | `groupsio-subgroup-parent.<uid>` | `<service_uid>` |
| Pending move cleanup | `groupsio-subgroup-previous-service.<uid>` | `<old_service_uid>` until its index key is tombstoned |

Removed native index entries use the `!del` marker. These keys stay routed to the
dedicated NATS bucket; processed-subgroup state lives in `mailing_list_sync_state`
in Postgres. An incomplete native KV enumeration returns an error, not a partial
list. See [owned tables and cutover](event-state-postgres.md).

---

## Configuration

### Environment Variables

| Variable | Default | Description |
|---|---|---|
| `EVENTING_ENABLED` | _(unset)_ | Set to `true` to enable the data stream processor |
| `MAILING_LIST_STATE_DATABASE_URL` | _(required for eventing/repair)_ | Secret-loaded URL for verified service-owned PG state; complete offline cutover first |
| `EVENTING_CONSUMER_NAME` | `mailing-list-service-kv-consumer` | Durable JetStream consumer name |
| `EVENTING_MAX_DELIVER` | `3` | Maximum delivery attempts before giving up |
| `EVENTING_ACK_WAIT_SECS` | `30` | Seconds the server waits for ACK before redelivering |
| `EVENTING_MAX_ACK_PENDING` | `1000` | Maximum in-flight unacknowledged messages |
| `NATS_URL` | `nats://lfx-platform-nats.lfx.svc.cluster.local:4222` | NATS server connection URL |

### Consumer Configuration

| Setting | Value |
|---|---|
| Delivery Policy | `DeliverLastPerSubjectPolicy` (resumes from last seen record per key after restart) |
| Ack Policy | `AckExplicitPolicy` (explicit ACK required) |
| Filter Subjects | `$KV.v1-objects.itx-groupsio-v2-service.>`, `$KV.v1-objects.itx-groupsio-v2-subgroup.>`, `$KV.v1-objects.itx-groupsio-v2-member.>` |
| Stream | `KV_v1-objects` |

---

## Error Handling

### Transient Errors (NAK — retry)

The handler returns `true` (NAK) for:
- Parent mapping absent (subgroup waiting for service; member waiting for subgroup)
- Transient publish failures to indexer or FGA-sync (as determined by `pkgerrors.IsTransient`)

The consumer redelivers after the `AckWait` backoff, up to `MaxDeliver` times.

### Permanent Errors (ACK — skip)

The handler returns `false` (ACK) for:
- Unrecognised KV key prefix
- Missing required fields (e.g., member with no `group_id`)
- Message metadata read failure (poison-pill guard)
- Payload decode failure

These events are logged at `ERROR` level and discarded to prevent the consumer from stalling indefinitely.

---

## Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Disabled: EVENTING_ENABLED != "true"
    [*] --> Starting: EVENTING_ENABLED = "true"
    Starting --> Running: Consumer created / resumed
    Running --> Stopping: ctx cancelled (SIGTERM / shutdown)
    Stopping --> [*]: callbacks finished, store closed
```

1. **Startup**: `handleDataStream` is called from `main.go` after the NATS client is ready. If `EVENTING_ENABLED` is not `true`, the function is a no-op.
2. **Running**: The processor consumes messages in the background goroutine until context cancellation.
3. **Shutdown**: The processor stops new consumption, waits for SDK completion and
   active callbacks, and preserves the processing context during its graceful
   completion-write window. Only after `Start` finishes can its caller close PG.
   Expiry of the graceful budget cancels handler I/O; the outer process shutdown
   remains the hard limit for non-cooperative code.

---

## Operations

### Enable Event Processing

```bash
export EVENTING_ENABLED=true
# Load MAILING_LIST_STATE_DATABASE_URL from an approved Secret and complete
# the offline verified import before starting this image.
make run
```

### Disable Event Processing (e.g., local dev)

```bash
# Simply omit the variable or set it to anything other than "true"
unset EVENTING_ENABLED
make run
```

### Monitoring

Watch for these log messages:

| Log message | Meaning |
|---|---|
| `data stream processor started successfully` | Consumer running |
| `data stream processor context cancelled` | Normal shutdown |
| `parent service not yet processed, NAKing subgroup for retry` | Ordering backpressure |
| `parent subgroup not yet processed, NAKing member for retry` | Ordering backpressure |
| `service/subgroup/member already deleted, ACKing duplicate` | Idempotent delete |
| `data stream KV consumer error` | NATS consumer-level error |

### Troubleshooting

| Symptom | Action |
|---|---|
| No events processed or startup fails | Check eventing, both native NATS buckets, the Secret-loaded PG URL, DB connectivity, and the verified `mailing_list_state_cutover` checkpoint |
| Repeated NAK / ordering failures | Check source parent records, PG processed-state, and canonical helper mapping RPC availability |
| Duplicate events replayed | Inspect deletion state in `mailing_list_sync_state` / `mailing_list_member_principals`, not legacy KV |
| Consumer not progressing | Check downstream indexer / FGA-sync availability; review `EVENTING_MAX_DELIVER` |

---

## Development

### Code Structure

```
cmd/mailing-list-api/
├── data_stream.go                        # Startup wiring, env config
└── eventing/
    ├── event_processor.go                # JetStream consumer lifecycle
    └── handler.go                        # Key-prefix router (HandleChange / HandleRemoval)

internal/
├── domain/port/
│   └── mapping_store.go                  # MappingReader / MappingWriter / MappingReaderWriter
├── infrastructure/nats/
│   └── mapping_store.go                  # JetStream KV implementation (hides tombstone details)
└── service/
    ├── datastream_service_handler.go     # Service transform + publish
    ├── datastream_subgroup_handler.go    # Mailing list transform + publish + reverse index
    └── datastream_member_handler.go      # Member transform + publish
```

The `MappingReaderWriter` port abstracts owned PG state, canonical helper RPC
reads, and the native `groupsio-subgroup-service-index`. The composite adapter
routes only native subgroup indexes to KV. PG stores named domain columns and
reconstructs legacy marker encodings at the port boundary.

### Adding a New Entity Type

1. Add KV key prefix constant in [eventing/handler.go](../cmd/mailing-list-api/eventing/handler.go)
2. Register the new prefix in the `switch` inside `HandleChange` and `HandleRemoval`, delegating to the new handler functions
3. Create `internal/service/datastream_xxx_handler.go` with `HandleDataStreamXxxUpdate` / `HandleDataStreamXxxDelete`
4. Add `transformV1ToXxx` conversion function in the same file
5. Add mapping prefix constants to [pkg/constants/storage.go](../pkg/constants/storage.go)
6. Add published subject constants to [pkg/constants/subjects.go](../pkg/constants/subjects.go)
7. Write unit tests

### Testing Locally

```bash
# Disable event processing for pure API development
unset EVENTING_ENABLED
make run

# In an isolated fixture environment, provision native v1-objects and
# groupsio-subgroup-service-index, plus service-owned PG. Load the database URL
# and run the verified offline import described in event-state-postgres.md.
# Seed canonical project/committee mappings needed by your source fixture too.
export EVENTING_ENABLED=true
export NATS_URL=nats://localhost:4222
make run

# Inject a test event manually
nats kv put v1-objects itx-groupsio-v2-service.test-uid '{"group_service_type":"primary","project_id":"proj-1","domain":"groups.io"}'

# Verify PG state using the approved connection, not legacy mappings KV
psql "$MAILING_LIST_STATE_DATABASE_URL" -c "SELECT resource_kind,source_id,deleted FROM mailing_list_sync_state WHERE source_id='test-uid'"

# Run unit tests
go test ./cmd/mailing-list-api/eventing/... ./internal/service/... -v
```

---

## Related Services

| Service | Role |
|---|---|
| **lfx-v1-sync-helper** | Bridges DynamoDB CDC into the `v1-objects` NATS KV bucket |
| **Indexer** | Consumes indexer messages and upserts/deletes records in OpenSearch |
| **FGA-Sync** | Consumes access messages and manages OpenFGA relationship tuples |
