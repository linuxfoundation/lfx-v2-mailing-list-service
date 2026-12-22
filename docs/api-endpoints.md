# API Endpoints

All endpoints are served on port `8080` and require a JWT `Authorization: Bearer <token>` header unless noted.

Base URL (local): `http://localhost:8080`

## Endpoint Summary

### Health

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/livez` | None | Liveness probe — returns `OK` |
| `GET` | `/readyz` | None | Readiness probe — returns `OK` or `503` |

### GroupsIO Services

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/groupsio/services` | JWT | List services, optionally filtered by `?project_uid=<uuid>` |
| `POST` | `/groupsio/services` | JWT | Create a service |
| `GET` | `/groupsio/services/{service_id}` | JWT | Get a service by ID; returns an `ETag` header |
| `PUT` | `/groupsio/services/{service_id}` | JWT | Update a service; optional `If-Match` (`412` if stale) |
| `DELETE` | `/groupsio/services/{service_id}` | JWT | Delete a service |
| `GET` | `/groupsio/services/_projects` | JWT | List projects that have GroupsIO services |
| `GET` | `/groupsio/services/find_parent?project_uid=<uuid>` | JWT | Find the parent service for a project |

### GroupsIO Mailing Lists

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/groupsio/mailing-lists` | JWT | List mailing lists, filtered by `?project_uid=<uuid>` and/or `?committee_uid=<uuid>` |
| `POST` | `/groupsio/mailing-lists` | JWT | Create a mailing list |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}` | JWT | Get a mailing list by ID; returns an `ETag` header |
| `PUT` | `/groupsio/mailing-lists/{subgroup_id}` | JWT | Update a mailing list; omitted fields keep their stored value, `committee_uid: ""` unlinks the committee; optional `If-Match` (`412` if stale) |
| `DELETE` | `/groupsio/mailing-lists/{subgroup_id}` | JWT | Delete a mailing list |
| `GET` | `/groupsio/mailing-lists/count?project_uid=<uuid>` | JWT | Get mailing list count for a project |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/member_count` | JWT | Get member count for a mailing list |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/sync-diff` | JWT (writer) | Compute the membership reconciliation diff between a mailing list and its linked committee (`auto_c_to_ml`/`auto_ml_to_c`, or `manual`/unset with an explicit `?direction=` override) |
| `POST` | `/groupsio/mailing-lists/{subgroup_id}/sync-apply` | JWT (writer) | Apply an admin-approved subset of a sync-diff's adds/removes (`auto_c_to_ml`/`auto_ml_to_c`, or `manual`/unset with an explicit `direction` override) |
| `POST` | `/groupsio/mailing-lists/{subgroup_id}/sync-diff/start` | JWT (writer) | Start a sync-diff job asynchronously, returning a job ID instead of waiting for it to complete |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/sync-diff/{job_id}/status` | JWT (writer) | Poll the progress/result of a sync-diff job started via the `start` endpoint above |
| `POST` | `/groupsio/mailing-lists/{subgroup_id}/sync-apply/start` | JWT (writer) | Start a sync-apply job asynchronously, returning a job ID instead of waiting for it to complete |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/sync-apply/{job_id}/status` | JWT (writer) | Poll the progress/result of a sync-apply job started via the `start` endpoint above |

### GroupsIO Members

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/members` | JWT | List members of a mailing list |
| `POST` | `/groupsio/mailing-lists/{subgroup_id}/members` | JWT (writer) or JWT (self, public list only) | Add a member to a mailing list — see "Add a member" under GroupsIO Members below for the writer-vs-self-service distinction |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/members/{member_id}` | JWT | Get a member by ID; returns an `ETag` header |
| `PUT` | `/groupsio/mailing-lists/{subgroup_id}/members/{member_id}` | JWT | Update a member; optional `If-Match` (`412` if stale) |
| `DELETE` | `/groupsio/mailing-lists/{subgroup_id}/members/{member_id}` | JWT | Remove a member |
| `POST` | `/groupsio/mailing-lists/{subgroup_id}/invitemembers` | JWT | Invite members by email |

### GroupsIO Artifacts

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}` | JWT | Get artifact metadata |
| `GET` | `/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}/download` | JWT | Get a presigned S3 download URL (expires in 15 min) |
| `PUT` | `/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}` | JWT (list writer) | Set the artifact's display name (`name`, not blank); targeted action, `If-Match` is not honored (applies unconditionally, no `412`/`428`) |
| `DELETE` | `/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}` | JWT (list writer) | Soft delete the artifact (hidden from the app; Groups.io is untouched) |

### Utilities

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `POST` | `/groupsio/checksubscriber` | JWT | Check if an email is subscribed to a mailing list |

### OpenAPI Specs

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/_groupsio/openapi.json` | None | OpenAPI 2.0 (JSON) |
| `GET` | `/_groupsio/openapi3.json` | None | OpenAPI 3.0 (JSON) |
| `GET` | `/_groupsio/openapi.yaml` | None | OpenAPI 2.0 (YAML) |
| `GET` | `/_groupsio/openapi3.yaml` | None | OpenAPI 3.0 (YAML) |

---

## Optimistic concurrency (ETag / If-Match)

`GET` on a service, a mailing list and a member returns an `ETag` response header naming the resource's current revision, as a bare number (for example `ETag: 7`, the same format as the project and committee services). The create and update responses return no `ETag`; read the resource again before the next update.

The matching `PUT` endpoints accept an optional `If-Match` request header carrying the `ETag` from the `GET`:

- Matching revision: the update is applied.
- Stale revision: `412 Precondition Failed`; read the resource again and retry.
- A non-negative number, plain (`7`) or quoted (`"7"`): accepted.
- The wildcard `*`, a weak value such as `W/"7"`, a signed number, or any other value: `400`.
- Header omitted: the update is applied without a check. `If-Match` is optional for now so existing clients keep working; it will become required once clients send it.

This service reads the header through its generated decoders, which treat an empty `If-Match` as omitted and read only the first value if the header is repeated. So here an empty header means no precondition, and only the first value of a repeated header is checked. ITX itself rejects an empty or repeated `If-Match` with `400`, but only when it is called directly, not through this service.

ITX reserves the revision before Groups.io is changed (and before a committee event is published), so of two updates based on the same revision only one proceeds and the other returns `412` without changing anything. A revision moves by more than one per update, so always read the resource again for its new `ETag`. If a step after the reservation fails, the revision has still gone up and the next update with the old `ETag` returns `412`; read the resource again and retry.

A revision changes when a client-visible field changes. Subscriber-count changes and routine Groups.io syncs that rewrite values already stored do not change it, so they do not invalidate an `ETag` a client holds.

## Update semantics (omitted fields)

An update that leaves a field out keeps the value stored for it.

Only two things can be cleared through this service:

- `committee_uid`: send `""` to unlink the mailing list from its committee. Omitting it keeps the linked committee. A non-empty value must be a UUID.
- `committee_filters` and `committee_role_filters`: send `[]` to clear them.

For every other field, send the field only to change it:

- An empty value for an unconstrained string field is dropped before the request reaches ITX, so it is the same as omitting the field and the stored value is kept. That covers the mailing-list fields `name`, `description`, `type` and `audience_access`, and the member fields `name`, `organization` and `job_title`.
- An empty value for an enum or UUID field is rejected with `400`, so omit the field to keep the stored value. That covers `sync_mode`, `project_uid`, and the member fields `delivery_mode`, `member_type` and `mod_status`.

Keeping the stored value of an omitted field depends on ITX. ITX does so for subgroups and members once its keep-stored-values change is deployed. Before that, ITX writes some omitted fields as empty (a subgroup's title, committee, writers and auditors; a member's user ID, member type, name and delivery mode). The service update has no writable body fields.

## Audience access and ITX visibility

ITX stores a mailing list's audience as a subgroup `visibility` that accepts only `public` or `private` on create (and also `custom` on update, when it is not a change). The service translates `audience_access` on create and update:

- `public` is sent as `public`, unless the request also sends `public: false`.
- `public` with `public: false` (archives for members only) is sent as `private`, because ITX has no setting that hides the archives but lets anyone join. The list becomes unlisted, and joining is restricted unless its `type` is `announcement`. It then reads back as `approval_required` (an announcement list as `custom`), so committee auto-sync may remove departed committee members from an `approval_required` one.
- `approval_required`, `invite_only` and `private` are sent as `private`. ITX makes an unlisted Groups.io subgroup, restricted unless the list `type` is `announcement` (ITX leaves announcement lists unrestricted, so parent-group members can join them freely). The two private audiences behave the same.
- An empty or omitted `audience_access` is not sent, so an update keeps the stored visibility.
- Any other value, including `custom`, is forwarded unchanged and validated by ITX.

The optional `public` flag only applies when the same request sends `audience_access: public`, and is ignored for every other audience: `public: true` never makes a private audience public. Omitting it, or sending `true`, keeps the mapping above. ITX cannot make a private list public again and answers `400`, so an update of a members-only list that sends `audience_access: public` without `public: false` fails with `400`.

Values are matched case-insensitively. A list read back from ITX reports `audience_access` from ITX's `visibility`: a private list reads back as `approval_required` (ITX `private` is a restricted subgroup whose members join with approval), and lists created as `invite_only` read back the same, because ITX stores no difference. A private list of type `announcement` is the exception: ITX leaves it unrestricted and reports it as `custom`, so it reads back as `custom`. Other values, such as `public` and `custom`, read back lowercased. Committee auto-sync recognizes private audiences in any casing. It can remove departed committee members from lists that read back as `approval_required`, subject to the cross-list guard and the `AUTO_SYNC_ENABLED` kill switch. ITX carries out a removal only when its saved `visibility` is exactly `private`, so a list saved with another private value or casing (for example `PRIVATE` or `APPROVAL_REQUIRED`) is recognized as private here but keeps its departed members. Committee auto-sync does not remove members from lists that read back as `public` or `custom`, including private announcement lists.

## Examples

All examples use mock auth. Any non-empty Bearer token is accepted when `AUTH_SOURCE=mock`.

```bash
TOKEN="test-token"
BASE="http://localhost:8080"
```

### Health Checks

```bash
curl $BASE/livez
# OK

curl $BASE/readyz
# OK
```

### GroupsIO Services

**List services for a project:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/services?project_uid=<project-uuid>"
```

**Get a service:**
```bash
curl -i -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/services/<service-id>"
# ETag: 7
```

**Find parent service for a project:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/services/find_parent?project_uid=<project-uuid>"
```

**Create a service:**
```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"project_uid":"<uuid>","type":"v2_primary","domain":"groups.io","prefix":"myorg","status":"active"}' \
  "$BASE/groupsio/services"
```

**Update a service** (the optional `If-Match` is the `ETag` from the `GET`; a stale value returns `412`):
```bash
curl -X PUT -H "Authorization: Bearer $TOKEN" \
  -H "If-Match: 7" \
  -H "Content-Type: application/json" \
  -d '{"status":"inactive"}' \
  "$BASE/groupsio/services/<service-id>"
```

**Delete a service:**
```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/services/<service-id>"
# 204 No Content
```

### GroupsIO Mailing Lists

Listing requires at least one of `project_uid` or `committee_uid`. When both are supplied,
both must match: the service discovers by committee in ITX and applies the project filter locally.

**List mailing lists for a project:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists?project_uid=<project-uuid>"
```

**List mailing lists for a committee:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists?committee_uid=<committee-uuid>"
```

**Get a mailing list:**
```bash
curl -i -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>"
# ETag: 7
```

**Get mailing list count for a project:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/count?project_uid=<project-uuid>"
```

**Get member count for a mailing list:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/member_count"
```

**Create a mailing list** (here with a public audience and archives for members only):
```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"project_uid":"<uuid>","service_id":"<service-uuid>","name":"my-list","description":"My mailing list","type":"discussion_open","audience_access":"public","public":false}' \
  "$BASE/groupsio/mailing-lists"
```

**Create a mailing list with automatic committee membership sync:**

`sync_mode` requires `committee_uid` to also be set, and must be one of `manual` (default),
`auto_c_to_ml`, or `auto_ml_to_c`. ITX is the system of record for this value — it is proxied
through on the wire, not persisted locally — and the sync-diff and sync-apply endpoints below use
it to decide how to reconcile membership.

`committee_filters` (allowed voting statuses, e.g. `"Voting Rep"`, `"Alternate Voting Rep"`) and
`committee_role_filters` (allowed committee roles, e.g. `"chair"`) narrow which committee members
are considered for sync — both also require `committee_uid` to be set, and are only meaningful
when `sync_mode` is `auto_c_to_ml`. Either field is a plain string list with no fixed taxonomy
(matched by exact string, not an enum). On create, an empty or omitted list means no restriction
on that dimension. On update, omit the field to leave the existing restriction unchanged, or send
an explicit `[]` to clear it (subject to `itx-service-groupsio` honouring an explicit empty list
as a clear). ITX is the system of record for these values as well, proxied through on the wire the
same way as `sync_mode`.

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"project_uid":"<uuid>","service_id":"<service-uuid>","committee_uid":"<committee-uuid>","name":"my-list","description":"My mailing list","type":"discussion_open","audience_access":"invite_only","sync_mode":"auto_c_to_ml","committee_filters":["Voting Rep","Alternate Voting Rep"],"committee_role_filters":["chair"]}' \
  "$BASE/groupsio/mailing-lists"
```

**Update a mailing list** (optional `If-Match`, as for services; `412` if stale):
```bash
curl -X PUT -H "Authorization: Bearer $TOKEN" \
  -H "If-Match: 7" \
  -H "Content-Type: application/json" \
  -d '{"description":"Updated description"}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>"
```

**Unlink a mailing list from its committee:**
```bash
curl -X PUT -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"committee_uid":""}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>"
```

**Delete a mailing list:**
```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>"
# 204 No Content
```

**Compute the sync-diff for a mailing list linked to a committee:**

Supported for any mailing list with a linked committee, regardless of `sync_mode`: for
`sync_mode: auto_c_to_ml`/`auto_ml_to_c` the direction is taken from the configured mode; for
`manual` or unset `sync_mode` ("one-time Sync Now"), the direction has no auto_* mode to fall back
on, so pass it explicitly via the optional `direction` query parameter (`c_to_ml` or `ml_to_c`).
`direction` is rejected with `400 Bad Request` if given while an `auto_*` sync_mode is active — it
cannot override an already-configured auto direction, only supply one when there isn't one.

Delegates to ITX's sync-diff job (ITX computes and owns the reconciliation logic; this endpoint
posts the job, polls it to completion, and translates the result) and returns members missing
from the target roster (`adds`) and members who no longer belong on it (`removes`): for the
`c_to_ml` direction (`sync_mode: auto_c_to_ml`, or `direction=c_to_ml` on a manual list), `adds`
are committee members and `removes` are mailing-list members; for `ml_to_c` it is the reverse.
Each add/remove entry's `member_type` says which roster its `member_id` belongs to. `conflicts`
lists email collisions between the two rosters that ITX could not confidently resolve into an add
or remove. The response's `sync_mode` field reports `manual` when `direction` was used (rather
than fabricating an `auto_*` value that was never configured). Returns `400 Bad Request` if the
mailing list has no linked committee, if `sync_mode` is `manual`/unset and `direction` was
omitted, or if `direction` was given for an `auto_*`-mode list. Returns `503 Service Unavailable`
if the underlying ITX job fails or does not complete within the poll timeout.

```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-diff"
```

For a manual-mode (or unset `sync_mode`) mailing list, supply the direction explicitly:

```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-diff?direction=c_to_ml"
```

```json
{
  "mailing_list_id": "<subgroup-id>",
  "committee_uid": "<committee-uuid>",
  "sync_mode": "auto_c_to_ml",
  "adds": [
    {"email": "new-member@example.com", "member_id": "<committee-member-uuid>", "member_type": "committee_member"}
  ],
  "removes": [
    {"email": "departed-member@example.com", "member_id": "<mailing-list-member-id>", "member_type": "mailing_list_member"}
  ],
  "conflicts": [
    {"committee_email": "jane@old-co.example.com", "mailing_list_email": "jane@new-co.example.com", "name": "Jane Doe"}
  ]
}
```

**Apply an admin-approved subset of a sync-diff:**

Takes the `adds`/`removes` an admin chose to apply from a prior sync-diff response and delegates
to ITX's sync-apply job (this endpoint posts the job, polls it to completion, and translates the
per-entry results). An entry ITX could not apply is reported as `failed` with ITX's error message
rather than silently dropped. Same `sync_mode`, committee-link, and `direction` requirements as
sync-diff above — include `direction` in the body when applying a diff computed for a
manual/unset-mode list (it should match whatever `direction` was passed to compute the diff being
applied).

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"committee_uid":"<committee-uuid>","direction":"c_to_ml","adds":[{"email":"new-member@example.com","member_id":"<committee-member-uuid>","member_type":"committee_member"}],"removes":[{"email":"departed-member@example.com","member_id":"<mailing-list-member-id>","member_type":"mailing_list_member"}]}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-apply"
```

```json
{
  "mailing_list_id": "<subgroup-id>",
  "committee_uid": "<committee-uuid>",
  "added": [
    {"email": "new-member@example.com", "member_id": "<committee-member-uuid>", "member_type": "committee_member", "outcome": "added"}
  ],
  "removed": [
    {"email": "departed-member@example.com", "member_id": "<mailing-list-member-id>", "member_type": "mailing_list_member", "outcome": "removed"}
  ]
}
```

**Start a sync-diff job asynchronously (for long-running diffs) and poll its status:**

Accepts the same optional `direction` query parameter as the synchronous sync-diff endpoint above
(required for a `manual`/unset-mode list, rejected for an `auto_*`-mode list).

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-diff/start"
```

For a manual-mode (or unset `sync_mode`) mailing list, supply the direction explicitly:

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-diff/start?direction=c_to_ml"
```

```json
{"job_id": "<sync-diff-job-id>"}
```

```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-diff/<job-id>/status?direction=c_to_ml"
```

`direction` on the status-poll endpoint must match what was passed to `start` for the same job —
it is re-resolved against the mailing list's current `sync_mode` on each poll, mirroring the
synchronous sync-diff endpoint's requirements.

While the job is still running:

```json
{
  "job_id": "<sync-diff-job-id>",
  "status": "ongoing",
  "processed_count": 120,
  "total_count": 350
}
```

Once ITX finishes computing the diff:

```json
{
  "job_id": "<sync-diff-job-id>",
  "status": "completed",
  "processed_count": 350,
  "total_count": 350,
  "diff": {
    "mailing_list_id": "<subgroup-id>",
    "committee_uid": "<committee-uuid>",
    "sync_mode": "auto_c_to_ml",
    "adds": [
      {"email": "new-member@example.com", "member_id": "<committee-member-uuid>", "member_type": "committee_member", "name": "New Member"}
    ],
    "removes": [
      {"email": "departed-member@example.com", "member_id": "<mailing-list-member-id>", "member_type": "mailing_list_member"}
    ],
    "conflicts": []
  }
}
```

**Start a sync-apply job asynchronously and poll its status:**

Accepts the same optional `direction` body field as the synchronous sync-apply endpoint above. The
status-poll endpoint (`GET .../sync-apply/<job-id>/status`) takes no `direction` param — the
direction was already resolved and locked in when the job was started.

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"committee_uid":"<committee-uuid>","direction":"c_to_ml","adds":[{"email":"new-member@example.com","member_id":"<committee-member-uuid>","member_type":"committee_member"}],"removes":[{"email":"departed-member@example.com","member_id":"<mailing-list-member-id>","member_type":"mailing_list_member"}]}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-apply/start"
```

```json
{"job_id": "<sync-apply-job-id>"}
```

```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/sync-apply/<job-id>/status"
```

Once ITX finishes applying the changes:

```json
{
  "job_id": "<sync-apply-job-id>",
  "status": "completed",
  "processed_count": 2,
  "total_count": 2,
  "added_count": 1,
  "removed_count": 1,
  "error_count": 0,
  "results": [
    {"email": "new-member@example.com", "action": "add", "status": "success"},
    {"email": "departed-member@example.com", "action": "remove", "status": "success"}
  ]
}
```

### GroupsIO Members

**List members:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/members"
```

**Get a member:**
```bash
curl -i -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/members/<member-id>"
# ETag: 7
```

**Add a member:**

This endpoint is reachable two ways, and the caller's permissions differ accordingly (see
`authorizeAddGroupsioMember` in `cmd/mailing-list-api/service/endpoint_member.go` and the
`public` relation notes in [`docs/fga-contract.md`](fga-contract.md#public-relation)):

- **Verified writer** — a caller holding the `writer` relation on the list can add any
  email, with any `member_type`/`mod_status`, on any list (public or private).
- **Self-service on a public list** — a caller who is not a writer is only admitted via the
  list's `public` relation, and may only add **their own authenticated email**, with no
  `member_type` or `mod_status` set (both must be empty or their non-privileged default). Any
  mismatch returns `403 Unauthorized`.

A caller that is neither a verified writer nor matches the self-service conditions above gets
`403 Unauthorized`; an fga-sync access-check failure (e.g. a timeout) returns
`503 Service Unavailable` instead, since that's a transient outage, not a denial.

```bash
# Writer adding another member with privileged fields
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","member_type":"committee"}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/members"

# Self-service subscription to a public list (caller's own email, no privileged fields)
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com"}' \
  "$BASE/groupsio/mailing-lists/<public-subgroup-id>/members"
```

**Update a member** (optional `If-Match`, as for services; `412` if stale):
```bash
curl -X PUT -H "Authorization: Bearer $TOKEN" \
  -H "If-Match: 7" \
  -H "Content-Type: application/json" \
  -d '{"delivery_mode":"digest"}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/members/<member-id>"
```

**Remove a member:**
```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/members/<member-id>"
# 204 No Content
```

**Invite members by email:**
```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"emails":["alice@example.com","bob@example.com"]}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/invitemembers"
# 204 No Content
```

### GroupsIO Artifacts

**Get artifact metadata:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/artifacts/<artifact-uuid>"
```

**Get presigned download URL:**
```bash
curl -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/artifacts/<artifact-uuid>/download"
# {"url":"https://s3.amazonaws.com/...?X-Amz-Expires=900&..."}
```

**Rename an artifact** (sets the display `name`; `filename` and `link_url` are never changed; max 255 characters; requires writer on the mailing list):
```bash
curl -X PUT -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Q3 roadmap"}' \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/artifacts/<artifact-uuid>"
# 200 OK — returns the updated artifact
```

**Delete an artifact** (soft delete in ITX: sets `deleted_at`/`deleted_by`; idempotent; requires writer on the mailing list):
```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" \
  "$BASE/groupsio/mailing-lists/<subgroup-id>/artifacts/<artifact-uuid>"
# 204 No Content
```

### Check Subscriber

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","subgroup_id":"<subgroup-id>"}' \
  "$BASE/groupsio/checksubscriber"
```
