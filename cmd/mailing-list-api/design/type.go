// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package design

import (
	"goa.design/goa/v3/dsl"
)

// BearerTokenAttribute is the DSL attribute for bearer token.
func BearerTokenAttribute() {
	dsl.Token("bearer_token", dsl.String, func() {
		dsl.Description("JWT token issued by Heimdall")
		dsl.Example("eyJhbGci...")
	})
}

// DirectionOverrideAttribute is the DSL attribute for the optional "direction" query parameter
// shared by the sync-diff start/status/compute endpoints that accept a manual-mode direction
// override — see resolveSyncJobDirection in internal/service/sync_job_poll.go. Only valid when
// the mailing list's sync_mode is "manual" or unset; omit to use the mailing list's configured
// sync_mode direction.
func DirectionOverrideAttribute() {
	dsl.Attribute("direction", dsl.String, "Sync direction override for a manual-mode mailing list "+
		"(\"c_to_ml\" or \"ml_to_c\") — only valid when sync_mode is manual or unset; omit to use the "+
		"mailing list's configured sync_mode direction", func() {
		dsl.Enum("c_to_ml", "ml_to_c")
		dsl.Example("c_to_ml")
	})
}

// EtagAttribute is a reusable ETag header attribute (for responses).
func EtagAttribute() {
	dsl.Attribute("etag", dsl.String, "ETag header value: the resource's revision", func() {
		dsl.Example("123")
	})
}

// IfMatchAttribute is a reusable optional If-Match header attribute (for conditional updates).
func IfMatchAttribute() {
	dsl.Attribute("if_match", dsl.String, "ETag from a previous GET. When sent, the update is rejected with 412 if the resource changed since", func() {
		dsl.Example("123")
	})
}

// BadRequestError is the DSL type for a bad request error.
var BadRequestError = dsl.Type("bad-request-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("The request was invalid.")
	})
	dsl.Required("message")
})

// NotFoundError is the DSL type for a not found error.
var NotFoundError = dsl.Type("not-found-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("The resource was not found.")
	})
	dsl.Required("message")
})

// UnauthorizedError is the DSL type for an unauthorized error.
var UnauthorizedError = dsl.Type("unauthorized-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("Unauthorized access.")
	})
	dsl.Required("message")
})

// ConflictError is the DSL type for a conflict error.
var ConflictError = dsl.Type("conflict-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("The resource already exists.")
	})
	dsl.Required("message")
})

// InternalServerError is the DSL type for an internal server error.
var InternalServerError = dsl.Type("internal-server-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("An internal server error occurred.")
	})
	dsl.Required("message")
})

// ServiceUnavailableError is the DSL type for a service unavailable error.
var ServiceUnavailableError = dsl.Type("service-unavailable-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("The service is unavailable.")
	})
	dsl.Required("message")
})

// GroupsioServiceType represents an ITX GroupsIO service.
var GroupsioServiceType = dsl.Type("groupsio-service", func() {
	dsl.Description("A GroupsIO service managed via ITX")
	dsl.Attribute("id", dsl.String, "Service ID")
	dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
		dsl.Format(dsl.FormatUUID)
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	dsl.Attribute("type", dsl.String, "Service type", func() {
		dsl.Example("v2_primary")
	})
	dsl.Attribute("group_id", dsl.Int64, "GroupsIO group ID")
	dsl.Attribute("domain", dsl.String, "Service domain")
	dsl.Attribute("prefix", dsl.String, "Email prefix")
	dsl.Attribute("status", dsl.String, "Service status")
	dsl.Attribute("created_at", dsl.String, "Creation timestamp")
	dsl.Attribute("updated_at", dsl.String, "Last update timestamp")
})

// GroupsioServiceRequestType represents a create/update request for a GroupsIO service.
var GroupsioServiceRequestType = dsl.Type("groupsio-service-request", func() {
	dsl.Description("Request body for creating or updating a GroupsIO service")
	dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
		dsl.Format(dsl.FormatUUID)
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	dsl.Attribute("type", dsl.String, "Service type", func() {
		dsl.Enum("v2_primary", "v2_formation", "v2_shared")
		dsl.Example("v2_primary")
	})
	dsl.Attribute("group_id", dsl.Int64, "GroupsIO group ID")
	dsl.Attribute("domain", dsl.String, "Service domain")
	dsl.Attribute("prefix", dsl.String, "Email prefix")
	dsl.Attribute("status", dsl.String, "Service status")
})

// GroupsioServiceListType represents a list of GroupsIO services.
var GroupsioServiceListType = dsl.Type("groupsio-service-list", func() {
	dsl.Description("List of GroupsIO services")
	dsl.Attribute("items", dsl.ArrayOf(GroupsioServiceType), "List of services")
	dsl.Attribute("total", dsl.Int, "Total count")
})

// GroupsioSubgroupType represents an ITX GroupsIO subgroup (mailing list).
var GroupsioSubgroupType = dsl.Type("groupsio-subgroup", func() {
	dsl.Description("A GroupsIO subgroup (mailing list) managed via ITX")
	dsl.Attribute("id", dsl.String, "Subgroup ID")
	dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
		dsl.Format(dsl.FormatUUID)
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	dsl.Attribute("committee_uid", dsl.String, "LFX v2 committee UID", func() {
		dsl.Format(dsl.FormatUUID)
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	dsl.Attribute("service_id", dsl.String, "Parent GroupsIO service ID")
	dsl.Attribute("group_id", dsl.Int64, "GroupsIO group ID")
	dsl.Attribute("name", dsl.String, "Subgroup name")
	dsl.Attribute("description", dsl.String, "Subgroup description")
	dsl.Attribute("type", dsl.String, "Subgroup type")
	dsl.Attribute("audience_access", dsl.String, "Audience access setting")
	dsl.Attribute("sync_mode", dsl.String, "Automatic membership sync direction between the committee and this mailing list. Only meaningful when committee_uid is set.", func() {
		dsl.Enum("manual", "auto_c_to_ml", "auto_ml_to_c")
		dsl.Example("manual")
	})
	dsl.Attribute("committee_filters", dsl.ArrayOf(dsl.String), "Committee member voting statuses that determine which members are synced to the mailing list (e.g. \"Voting Rep\", \"Alternate Voting Rep\"). Only meaningful when committee_uid is set and sync_mode is auto_c_to_ml; an empty list means no voting-status restriction.", func() {
		dsl.Example([]string{"Voting Rep", "Alternate Voting Rep"})
	})
	dsl.Attribute("committee_role_filters", dsl.ArrayOf(dsl.String), "Committee member roles that determine which members are synced to the mailing list, in addition to committee_filters. Plain string match against the member's role; there is no fixed role taxonomy. Only meaningful when committee_uid is set and sync_mode is auto_c_to_ml; an empty list means no role restriction.", func() {
		dsl.Example([]string{"chair"})
	})
	dsl.Attribute("created_at", dsl.String, "Creation timestamp")
	dsl.Attribute("updated_at", dsl.String, "Last update timestamp")
})

// GroupsioSubgroupRequestType represents a create/update request for a GroupsIO subgroup.
var GroupsioSubgroupRequestType = dsl.Type("groupsio-subgroup-request", func() {
	dsl.Description("Request body for creating or updating a GroupsIO subgroup")
	dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
		dsl.Format(dsl.FormatUUID)
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	// The UUID format is checked in the service, not by the generated code: an update accepts an empty
	// committee_uid to unlink the committee, which the generated format check would reject.
	dsl.Attribute("committee_uid", dsl.String, "LFX v2 committee UID. On an update, an empty string unlinks the committee and omitting it keeps the linked committee.", func() {
		dsl.Example("7cad5a8d-19d0-41a4-81a6-043453daf9ee")
	})
	dsl.Attribute("service_id", dsl.String, "Parent GroupsIO service ID")
	dsl.Attribute("group_id", dsl.Int64, "GroupsIO group ID")
	dsl.Attribute("name", dsl.String, "Subgroup name")
	dsl.Attribute("description", dsl.String, "Subgroup description")
	dsl.Attribute("type", dsl.String, "Subgroup type")
	dsl.Attribute("audience_access", dsl.String, "Audience access setting")
	dsl.Attribute("public", dsl.Boolean, "Whether the list's archives are public (true) or visible to members only (false). It only applies when the same request sets audience_access to \"public\" and is ignored for any other audience. false makes the list unlisted and private in Groups.io, with restricted joining unless it is an announcement list, so it reads back as audience_access \"approval_required\" (an announcement list as \"custom\"), and committee auto-sync may then remove departed committee members from an approval_required list. A private list cannot be made public again. Omitting it applies audience_access alone; an update that omits both keeps the stored visibility.", func() {
		dsl.Example(false)
	})
	dsl.Attribute("sync_mode", dsl.String, "Automatic membership sync direction between the committee and this mailing list. Requires committee_uid to be set.", func() {
		dsl.Enum("manual", "auto_c_to_ml", "auto_ml_to_c")
		dsl.Example("manual")
	})
	dsl.Attribute("committee_filters", dsl.ArrayOf(dsl.String), "Committee member voting statuses that determine which members are synced to the mailing list (e.g. \"Voting Rep\", \"Alternate Voting Rep\"). Requires committee_uid to be set; an empty list means no voting-status restriction.", func() {
		dsl.Example([]string{"Voting Rep", "Alternate Voting Rep"})
	})
	dsl.Attribute("committee_role_filters", dsl.ArrayOf(dsl.String), "Committee member roles that determine which members are synced to the mailing list, in addition to committee_filters. Plain string match against the member's role; there is no fixed role taxonomy. Requires committee_uid to be set; an empty list means no role restriction.", func() {
		dsl.Example([]string{"chair"})
	})
})

// GroupsioSubgroupListType represents a list of GroupsIO subgroups.
var GroupsioSubgroupListType = dsl.Type("groupsio-subgroup-list", func() {
	dsl.Description("List of GroupsIO subgroups")
	dsl.Attribute("items", dsl.ArrayOf(GroupsioSubgroupType), "List of subgroups")
	dsl.Attribute("total", dsl.Int, "Total count")
})

// GroupsioCountType represents a count response.
var GroupsioCountType = dsl.Type("groupsio-count", func() {
	dsl.Description("Count response")
	dsl.Attribute("count", dsl.Int, "Count value")
	dsl.Required("count")
})

// GroupsioSyncDiffAddType represents a member present on one roster but missing from the other,
// who should be added to reconcile them. member_type says which roster member_id belongs to:
// for auto_c_to_ml this is a committee member being added to the mailing list; for auto_ml_to_c
// it is a mailing-list member being added to the committee.
var GroupsioSyncDiffAddType = dsl.Type("groupsio-sync-diff-add", func() {
	dsl.Description("A member missing from the target roster, who should be added to reconcile it")
	dsl.Attribute("email", dsl.String, "Member's email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("member_id", dsl.String, "Member's ID in the roster identified by member_type")
	dsl.Attribute("member_type", dsl.String, "Which roster member_id identifies", func() {
		dsl.Enum("committee_member", "mailing_list_member")
		dsl.Example("committee_member")
	})
	dsl.Attribute("name", dsl.String, "Member's display name, when known")
	dsl.Required("email", "member_id", "member_type")
})

// GroupsioSyncDiffRemoveType represents a member who should be removed from the roster
// member_type identifies, because they no longer belong there.
var GroupsioSyncDiffRemoveType = dsl.Type("groupsio-sync-diff-remove", func() {
	dsl.Description("A member who should be removed from the roster member_type identifies")
	dsl.Attribute("email", dsl.String, "Member's email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("member_id", dsl.String, "Member's ID in the roster identified by member_type")
	dsl.Attribute("member_type", dsl.String, "Which roster member_id identifies", func() {
		dsl.Enum("committee_member", "mailing_list_member")
		dsl.Example("mailing_list_member")
	})
	dsl.Required("email", "member_id", "member_type")
})

// GroupsioSyncDiffConflictType represents an email collision between the committee roster and the
// mailing list roster that ITX could not confidently resolve into an add or remove.
var GroupsioSyncDiffConflictType = dsl.Type("groupsio-sync-diff-conflict", func() {
	dsl.Description("An email collision between the committee roster and the mailing list roster")
	dsl.Attribute("committee_email", dsl.String, "Email as it appears on the committee roster", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("mailing_list_email", dsl.String, "Email as it appears on the mailing list roster", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("name", dsl.String, "Display name, when known")
	dsl.Required("committee_email", "mailing_list_email")
})

// GroupsioSyncDiffType represents the reconciliation diff between a mailing list and its linked
// committee's membership.
var GroupsioSyncDiffType = dsl.Type("groupsio-sync-diff", func() {
	dsl.Description("Membership reconciliation diff between a mailing list and its linked committee")
	dsl.Attribute("mailing_list_id", dsl.String, "Mailing list (subgroup) ID")
	dsl.Attribute("committee_uid", dsl.String, "LFX v2 committee UID", func() {
		dsl.Format(dsl.FormatUUID)
	})
	dsl.Attribute("sync_mode", dsl.String, "Mailing list's configured sync_mode at the time this diff was computed — "+
		"\"manual\" when the diff was computed for a one-time Sync Now using an explicit direction override "+
		"rather than an auto_* sync_mode", func() {
		dsl.Enum("manual", "auto_c_to_ml", "auto_ml_to_c")
		dsl.Example("auto_c_to_ml")
	})
	dsl.Attribute("adds", dsl.ArrayOf(GroupsioSyncDiffAddType), "Members to add, to reconcile the target roster")
	dsl.Attribute("removes", dsl.ArrayOf(GroupsioSyncDiffRemoveType), "Members to remove, to reconcile the target roster")
	dsl.Attribute("conflicts", dsl.ArrayOf(GroupsioSyncDiffConflictType), "Email collisions ITX could not resolve into an add or remove")
	dsl.Required("mailing_list_id", "committee_uid", "sync_mode", "adds", "removes", "conflicts")
})

// GroupsioSyncApplyRequestType is the request body for applying an admin-approved subset of a
// previously computed sync-diff. Callers pass back the exact add/remove entries that
// get-groupsio-mailing-list-sync-diff returned for the ones they want applied now.
var GroupsioSyncApplyRequestType = dsl.Type("groupsio-sync-apply-request", func() {
	dsl.Description("Admin-approved subset of a sync-diff to apply")
	dsl.Attribute("committee_uid", dsl.String, "committee_uid from the sync-diff this apply is approving — rejected "+
		"with Conflict if the mailing list is no longer linked to this committee", func() {
		dsl.Format(dsl.FormatUUID)
	})
	dsl.Attribute("adds", dsl.ArrayOf(GroupsioSyncDiffAddType), "Members to add, as returned by sync-diff")
	dsl.Attribute("removes", dsl.ArrayOf(GroupsioSyncDiffRemoveType), "Members to remove, as returned by sync-diff")
	dsl.Attribute("direction", dsl.String, "Sync direction this apply should run in — required when the mailing "+
		"list's sync_mode is \"manual\" or unset (a one-time Sync Now, which has no auto_* direction to fall "+
		"back on), and rejected with BadRequest if given while an auto_* sync_mode is active", func() {
		dsl.Enum("c_to_ml", "ml_to_c")
		dsl.Example("c_to_ml")
	})
	dsl.Required("committee_uid", "adds", "removes")
})

// GroupsioSyncApplyAddResultType reports what happened applying one approved add.
var GroupsioSyncApplyAddResultType = dsl.Type("groupsio-sync-apply-add-result", func() {
	dsl.Description("Outcome of applying one approved add")
	dsl.Attribute("email", dsl.String, "Member's email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("member_id", dsl.String, "Member's ID in the roster identified by member_type")
	dsl.Attribute("member_type", dsl.String, "Which roster member_id identifies", func() {
		dsl.Enum("committee_member", "mailing_list_member")
		dsl.Example("committee_member")
	})
	dsl.Attribute("outcome", dsl.String, "What happened", func() {
		dsl.Enum("added", "failed")
	})
	dsl.Attribute("name_hint", dsl.String, "Member's display name, echoed from the source roster "+
		"to help an admin confirm identity — not a resolved identity match")
	dsl.Attribute("error", dsl.String, "Failure detail, present only when outcome is 'failed'")
	dsl.Required("email", "member_id", "member_type", "outcome")
})

// GroupsioSyncApplyRemoveResultType reports what happened applying one approved remove.
var GroupsioSyncApplyRemoveResultType = dsl.Type("groupsio-sync-apply-remove-result", func() {
	dsl.Description("Outcome of applying one approved remove")
	dsl.Attribute("email", dsl.String, "Member's email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("member_id", dsl.String, "Member's ID in the roster identified by member_type")
	dsl.Attribute("member_type", dsl.String, "Which roster member_id identifies", func() {
		dsl.Enum("committee_member", "mailing_list_member")
		dsl.Example("mailing_list_member")
	})
	dsl.Attribute("outcome", dsl.String, "What happened", func() {
		dsl.Enum("removed", "failed")
	})
	dsl.Attribute("error", dsl.String, "Failure detail, present only when outcome is 'failed'")
	dsl.Required("email", "member_id", "member_type", "outcome")
})

// GroupsioSyncApplyResultType is the result of applying an admin-approved subset of a sync-diff.
var GroupsioSyncApplyResultType = dsl.Type("groupsio-sync-apply-result", func() {
	dsl.Description("Result of applying an admin-approved subset of a sync-diff")
	dsl.Attribute("mailing_list_id", dsl.String, "Mailing list (subgroup) ID")
	dsl.Attribute("committee_uid", dsl.String, "LFX v2 committee UID", func() {
		dsl.Format(dsl.FormatUUID)
	})
	dsl.Attribute("added", dsl.ArrayOf(GroupsioSyncApplyAddResultType), "Outcome of each approved add")
	dsl.Attribute("removed", dsl.ArrayOf(GroupsioSyncApplyRemoveResultType), "Outcome of each approved remove")
	dsl.Required("mailing_list_id", "committee_uid", "added", "removed")
})

// GroupsioSyncJobStartType is returned when a sync-diff or sync-apply job is started
// asynchronously, instead of waiting for it to complete.
var GroupsioSyncJobStartType = dsl.Type("groupsio-sync-job-start", func() {
	dsl.Description("ID of a sync-diff or sync-apply job started asynchronously")
	dsl.Attribute("job_id", dsl.String, "ID of the started job, to be polled via the corresponding status endpoint")
	dsl.Required("job_id")
})

// GroupsioSyncDiffStatusType is the current progress/result of a sync-diff job started
// asynchronously via start-groupsio-mailing-list-sync-diff.
var GroupsioSyncDiffStatusType = dsl.Type("groupsio-sync-diff-status", func() {
	dsl.Description("Progress/result of an asynchronously started sync-diff job")
	dsl.Attribute("job_id", dsl.String, "ID of the sync-diff job")
	dsl.Attribute("status", dsl.String, "Current job status", func() {
		dsl.Enum("pending", "ongoing", "completed", "failed")
	})
	dsl.Attribute("processed_count", dsl.Int, "Number of roster entries ITX has processed so far")
	dsl.Attribute("total_count", dsl.Int, "Total number of roster entries ITX expects to process")
	dsl.Attribute("error_message", dsl.String, "Failure detail, present only when status is 'failed'")
	dsl.Attribute("diff", GroupsioSyncDiffType, "The computed diff — present only once status is 'completed'")
	dsl.Required("job_id", "status", "processed_count", "total_count")
})

// GroupsioSyncJobResultEntryType is a single add/remove outcome from a sync-apply job, as reported
// directly by ITX — without the MemberID/MemberType/NameHint enrichment
// GroupsioSyncApplyAddResultType/GroupsioSyncApplyRemoveResultType carry, since that enrichment
// requires the request-time approved-adds/removes, which aren't available to a status poll.
var GroupsioSyncJobResultEntryType = dsl.Type("groupsio-sync-job-result-entry", func() {
	dsl.Description("Outcome of one add or remove within a sync-apply job, as reported by ITX")
	dsl.Attribute("email", dsl.String, "Member's email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("action", dsl.String, "Whether this entry was an add or a remove", func() {
		dsl.Enum("add", "remove")
	})
	dsl.Attribute("status", dsl.String, "Whether this entry succeeded", func() {
		dsl.Enum("success", "error")
	})
	dsl.Attribute("error", dsl.String, "Failure detail, present only when status is 'error'")
	dsl.Required("email", "action", "status")
})

// GroupsioSyncApplyStatusType is the current progress/result of a sync-apply job started
// asynchronously via start-groupsio-mailing-list-sync-apply.
var GroupsioSyncApplyStatusType = dsl.Type("groupsio-sync-apply-status", func() {
	dsl.Description("Progress/result of an asynchronously started sync-apply job")
	dsl.Attribute("job_id", dsl.String, "ID of the sync-apply job")
	dsl.Attribute("status", dsl.String, "Current job status", func() {
		dsl.Enum("pending", "ongoing", "completed", "failed")
	})
	dsl.Attribute("processed_count", dsl.Int, "Number of approved adds/removes ITX has processed so far")
	dsl.Attribute("total_count", dsl.Int, "Total number of approved adds/removes ITX expects to process")
	dsl.Attribute("added_count", dsl.Int, "Number of adds ITX reported as successful")
	dsl.Attribute("removed_count", dsl.Int, "Number of removes ITX reported as successful")
	dsl.Attribute("error_count", dsl.Int, "Number of adds/removes ITX reported as failed")
	dsl.Attribute("error_message", dsl.String, "Failure detail, present only when status is 'failed'")
	dsl.Attribute("results", dsl.ArrayOf(GroupsioSyncJobResultEntryType),
		"Flat per-entry outcomes — present only once status is 'completed' or 'failed'")
	dsl.Required("job_id", "status", "processed_count", "total_count", "added_count", "removed_count", "error_count")
})

// GroupsioMemberType represents an ITX GroupsIO member.
var GroupsioMemberType = dsl.Type("groupsio-member", func() {
	dsl.Description("A member of a GroupsIO subgroup")
	dsl.Attribute("id", dsl.String, "Member ID")
	dsl.Attribute("email", dsl.String, "Member email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("name", dsl.String, "Member display name")
	dsl.Attribute("member_type", dsl.String, "Member type")
	dsl.Attribute("delivery_mode", dsl.String, "Email delivery mode")
	dsl.Attribute("mod_status", dsl.String, "Moderation status")
	dsl.Attribute("status", dsl.String, "Member status")
	dsl.Attribute("organization", dsl.String, "Member organization")
	dsl.Attribute("job_title", dsl.String, "Member job title")
	dsl.Attribute("username", dsl.String, "Groups.io username")
	dsl.Attribute("role", dsl.String, "Member role")
	dsl.Attribute("voting_status", dsl.String, "Voting status")
	dsl.Attribute("created_at", dsl.String, "Creation timestamp")
	dsl.Attribute("updated_at", dsl.String, "Last update timestamp")
})

// GroupsioMemberRequestType represents a create/update request for a GroupsIO member.
var GroupsioMemberRequestType = dsl.Type("groupsio-member-request", func() {
	dsl.Description("Request body for adding or updating a GroupsIO member")
	dsl.Attribute("email", dsl.String, "Member email address", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("name", dsl.String, "Member display name")
	dsl.Attribute("member_type", dsl.String, "Member type; only 'direct' is accepted for API-managed members", func() {
		dsl.Enum("direct")
	})
	dsl.Attribute("mod_status", dsl.String, "Moderation status", func() {
		dsl.Enum("none", "moderator", "owner")
	})
	dsl.Attribute("delivery_mode", dsl.String, "Email delivery mode", func() {
		dsl.Enum("email_delivery_single", "email_delivery_digest", "email_delivery_none", "email_delivery_special", "email_delivery_html_digest", "email_delivery_summary")
	})
	dsl.Attribute("organization", dsl.String, "Member organization")
	dsl.Attribute("job_title", dsl.String, "Member job title")
})

// GroupsioMemberListType represents a list of GroupsIO members.
var GroupsioMemberListType = dsl.Type("groupsio-member-list", func() {
	dsl.Description("List of GroupsIO members")
	dsl.Attribute("items", dsl.ArrayOf(GroupsioMemberType), "List of members")
	dsl.Attribute("total", dsl.Int, "Total count")
})

// GroupsioInviteMembersRequestType represents an invite members request.
var GroupsioInviteMembersRequestType = dsl.Type("groupsio-invite-members-request", func() {
	dsl.Description("Request body for inviting members to a GroupsIO subgroup")
	dsl.Attribute("emails", dsl.ArrayOf(dsl.String), "Email addresses to invite")
	dsl.Required("emails")
})

// GroupsioCheckSubscriberRequestType represents a check subscriber request.
var GroupsioCheckSubscriberRequestType = dsl.Type("groupsio-check-subscriber-request", func() {
	dsl.Description("Request body for checking if an email is subscribed")
	dsl.Attribute("email", dsl.String, "Email address to check", func() {
		dsl.Format(dsl.FormatEmail)
	})
	dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
	dsl.Required("email", "subgroup_id")
})

// GroupsioCheckSubscriberResponseType represents a check subscriber response.
var GroupsioCheckSubscriberResponseType = dsl.Type("groupsio-check-subscriber-response", func() {
	dsl.Description("Response for check subscriber request")
	dsl.Attribute("subscribed", dsl.Boolean, "Whether the email is subscribed")
	dsl.Required("subscribed")
})

// GroupsioProjectsResponseType represents a list of projects with services.
var GroupsioProjectsResponseType = dsl.Type("groupsio-projects-response", func() {
	dsl.Description("Projects that have GroupsIO services")
	dsl.Attribute("projects", dsl.ArrayOf(dsl.String), "List of project identifiers")
})

// GroupsioArtifactUserType represents a user reference on an artifact.
var GroupsioArtifactUserType = dsl.Type("groupsio-artifact-user", func() {
	dsl.Description("User reference on a GroupsIO artifact")
	dsl.Attribute("id", dsl.String, "User ID")
	dsl.Attribute("username", dsl.String, "Username")
	dsl.Attribute("name", dsl.String, "Display name")
	dsl.Attribute("email", dsl.String, "Email address")
	dsl.Attribute("profile_picture", dsl.String, "Profile picture URL")
})

// GroupsioArtifactType represents a GroupsIO subgroup artifact.
var GroupsioArtifactType = dsl.Type("groupsio-artifact", func() {
	dsl.Description("A GroupsIO subgroup artifact")
	dsl.Attribute("artifact_id", dsl.String, "Artifact UUID")
	dsl.Attribute("group_id", dsl.UInt64, "GroupsIO group ID")
	dsl.Attribute("project_id", dsl.String, "LFX project ID")
	dsl.Attribute("committee_id", dsl.String, "Committee ID")
	dsl.Attribute("type", dsl.String, "Artifact type (file or link)")
	dsl.Attribute("media_type", dsl.String, "MIME media type")
	dsl.Attribute("name", dsl.String, "Display name set in LFX; when present it is shown instead of the filename or link URL")
	dsl.Attribute("filename", dsl.String, "Filename")
	dsl.Attribute("link_url", dsl.String, "URL for link-type artifacts")
	dsl.Attribute("download_url", dsl.String, "Groups.io download URL")
	dsl.Attribute("s3_key", dsl.String, "S3 object key")
	dsl.Attribute("file_uploaded", dsl.Boolean, "Whether the file has been uploaded to S3")
	dsl.Attribute("file_upload_status", dsl.String, "S3 upload status")
	dsl.Attribute("file_uploaded_at", dsl.String, "Timestamp when the file was uploaded")
	dsl.Attribute("message_ids", dsl.ArrayOf(dsl.UInt64), "Groups.io message IDs referencing this artifact")
	dsl.Attribute("last_posted_at", dsl.String, "Timestamp of most recent referencing message")
	dsl.Attribute("last_posted_message_id", dsl.UInt64, "Most recent referencing message ID")
	dsl.Attribute("description", dsl.String, "Artifact description")
	dsl.Attribute("created_by", GroupsioArtifactUserType, "User who created the artifact")
	dsl.Attribute("last_modified_by", GroupsioArtifactUserType, "User who last modified the artifact")
	dsl.Attribute("created_at", dsl.String, "Creation timestamp")
	dsl.Attribute("updated_at", dsl.String, "Last update timestamp")
})

// GroupsioArtifactDownloadType represents an artifact presigned download URL response.
var GroupsioArtifactDownloadType = dsl.Type("groupsio-artifact-download", func() {
	dsl.Description("Presigned S3 download URL for a GroupsIO artifact")
	dsl.Attribute("url", dsl.String, "Presigned S3 download URL (expires in 15 minutes)")
	dsl.Required("url")
})

// PreconditionFailedError represents a 412 Precondition Failed error: the If-Match revision is stale.
var PreconditionFailedError = dsl.Type("precondition-failed-error", func() {
	dsl.Attribute("message", dsl.String, "Error message", func() {
		dsl.Example("The resource has been modified since it was read; fetch it again and retry.")
	})
	dsl.Required("message")
})
