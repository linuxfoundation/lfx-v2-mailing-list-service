// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package design defines the Goa API design for the mailing list service.
package design

import (
	"goa.design/goa/v3/dsl"
)

// API describes the global properties of the API server.
var _ = dsl.API("mailing-list", func() {
	dsl.Title("Mailing List Service")
	dsl.Description("Service for proxying GroupsIO operations to the ITX API")
})

// JWTAuth defines the JWT security scheme for authenticated endpoints
var JWTAuth = dsl.JWTSecurity("jwt", func() {
	dsl.Description("Heimdall authorization")
})

// MailingListService defines the mailing list service.
var _ = dsl.Service("mailing-list", func() {
	dsl.Description("The mailing list service proxies GroupsIO operations to the ITX API")

	// Health check endpoints
	dsl.Method("livez", func() {
		dsl.Description("Check if the service is alive.")
		dsl.Result(dsl.Bytes, func() {
			dsl.Example("OK")
		})
		dsl.HTTP(func() {
			dsl.GET("/livez")
			dsl.Response(dsl.StatusOK, func() {
				dsl.ContentType("text/plain")
			})
		})
	})

	dsl.Method("readyz", func() {
		dsl.Description("Check if the service is able to take inbound requests.")
		dsl.Result(dsl.Bytes, func() {
			dsl.Example("OK")
		})
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/readyz")
			dsl.Response(dsl.StatusOK, func() {
				dsl.ContentType("text/plain")
			})
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// ---- GroupsIO Service endpoints ----

	dsl.Method("list-groupsio-services", func() {
		dsl.Description("List GroupsIO services, optionally filtered by project UID")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID filter", func() {
				dsl.Format(dsl.FormatUUID)
			})
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioServiceListType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/services")
			dsl.Param("project_uid")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("create-groupsio-service", func() {
		dsl.Description("Create a GroupsIO service")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Extend(GroupsioServiceRequestType)
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioServiceType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("Conflict", ConflictError, "Conflict")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/services")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusCreated)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-service", func() {
		dsl.Description("Get a GroupsIO service by ID. The ETag response header carries the resource's revision for use as If-Match on update")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("service_id", dsl.String, "Service ID")
			dsl.Required("service_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(func() {
			dsl.Attribute("service", GroupsioServiceType)
			EtagAttribute()
			dsl.Required("service")
		})
		dsl.Error("NotFound", NotFoundError, "Service not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/services/{service_id}")
			dsl.Param("service_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK, func() {
				dsl.Body("service")
				dsl.Header("etag:ETag")
			})
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("update-groupsio-service", func() {
		dsl.Description("Update a GroupsIO service. An optional If-Match header (the ETag from a GET) makes the update fail with 412 if the resource changed since it was read. " +
			"Update semantics: although this is a PUT, it is not a full replacement. Only the fields the request supplies are sent to ITX; " +
			"an omitted field, and an empty value for an unconstrained string field (domain, prefix, status), is left out of the ITX request rather than sent as a zero value, so those fields cannot be cleared through this endpoint. " +
			"Constrained fields are validated when present, so an empty value is rejected with 400: type must be one of v2_primary, v2_formation, v2_shared, and project_uid must be a UUID. " +
			"No field other than service_id is required. " +
			"If-Match: optional; a stale value returns 412 Precondition Failed, a missing or empty value applies the update unconditionally (no 428), " +
			"and the value is forwarded to ITX without format validation. " +
			"This deviates from the platform policy (PUT is full replacement, If-Match required with 428), which this endpoint does not yet follow. " +
			"Policy: https://github.com/linuxfoundation/lfx-skills/blob/main/skills/lfx-platform-architecture/references/update-semantics-policy.md")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("service_id", dsl.String, "Service ID")
			dsl.Extend(GroupsioServiceRequestType)
			dsl.Required("service_id")
			IfMatchAttribute()
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioServiceType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Service not found")
		dsl.Error("PreconditionFailed", PreconditionFailedError, "If-Match is stale: the resource changed since it was read")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.PUT("/groupsio/services/{service_id}")
			dsl.Param("service_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Header("if_match:If-Match")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("PreconditionFailed", dsl.StatusPreconditionFailed)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("delete-groupsio-service", func() {
		dsl.Description("Delete a GroupsIO service")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("service_id", dsl.String, "Service ID")
			dsl.Required("service_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Error("NotFound", NotFoundError, "Service not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.DELETE("/groupsio/services/{service_id}")
			dsl.Param("service_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusNoContent)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-service-projects", func() {
		dsl.Description("Get projects that have GroupsIO services")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioProjectsResponseType)
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/services/_projects")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("find-parent-groupsio-service", func() {
		dsl.Description("Find the parent GroupsIO service for a project")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
				dsl.Format(dsl.FormatUUID)
			})
			dsl.Required("project_uid")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioServiceType)
		dsl.Error("NotFound", NotFoundError, "Parent service not found")
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/services/find_parent")
			dsl.Param("project_uid")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// ---- GroupsIO Mailing List endpoints ----

	dsl.Method("list-groupsio-mailing-lists", func() {
		dsl.Description("List GroupsIO subgroups, optionally filtered by project UID and/or committee UID")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID filter", func() {
				dsl.Format(dsl.FormatUUID)
			})
			dsl.Attribute("committee_uid", dsl.String, "LFX v2 committee UID filter", func() {
				dsl.Format(dsl.FormatUUID)
			})
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSubgroupListType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists")
			dsl.Param("project_uid")
			dsl.Param("committee_uid")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("create-groupsio-mailing-list", func() {
		dsl.Description("Create a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Extend(GroupsioSubgroupRequestType)
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSubgroupType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Conflict")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusCreated)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list", func() {
		dsl.Description("Get a GroupsIO subgroup by ID. The ETag response header carries the resource's revision for use as If-Match on update")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(func() {
			dsl.Attribute("subgroup", GroupsioSubgroupType)
			EtagAttribute()
			dsl.Required("subgroup")
		})
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK, func() {
				dsl.Body("subgroup")
				dsl.Header("etag:ETag")
			})
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("update-groupsio-mailing-list", func() {
		dsl.Description("Update a GroupsIO subgroup. A field the request leaves out keeps its stored value. Only committee_uid (an empty string unlinks the committee) and the committee filter lists (an empty list clears them) can be cleared. An empty value for an unconstrained string field is treated as omitted, and an empty value for an enum or UUID field is rejected with a 400, so omit those fields to keep their stored value. An optional If-Match header (the ETag from a GET) makes the update fail with 412 if the resource changed since it was read. " +
			"Update semantics: although this is a PUT, it is a partial merge, not a full replacement, as described above: omitted fields keep their stored value. " +
			"Committee fields depend on each other: committee_filters and committee_role_filters (even as empty lists) and sync_mode are rejected with 400 unless the same request also sends committee_uid, even if the list already has a committee; and a non-empty committee_uid requires service_id in the same request. " +
			"When a non-empty committee_uid and service_id are sent, the server sets the project from the service and sends that to ITX as project_id, replacing any project_uid in the request, which is not rejected. " +
			"The server rejects an empty enum or UUID value with 400 and does not let a client clear any other field. " +
			"If-Match: optional; a stale value returns 412 Precondition Failed, a missing or empty value applies the update unconditionally (no 428), " +
			"and the value is forwarded to ITX without format validation. " +
			"This deviates from the platform policy (a merge should be a PATCH; If-Match required with 428), which this endpoint does not yet follow. " +
			"Policy: https://github.com/linuxfoundation/lfx-skills/blob/main/skills/lfx-platform-architecture/references/update-semantics-policy.md")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Extend(GroupsioSubgroupRequestType)
			dsl.Required("subgroup_id")
			IfMatchAttribute()
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSubgroupType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("PreconditionFailed", PreconditionFailedError, "If-Match is stale: the resource changed since it was read")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.PUT("/groupsio/mailing-lists/{subgroup_id}")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Header("if_match:If-Match")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("PreconditionFailed", dsl.StatusPreconditionFailed)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("delete-groupsio-mailing-list", func() {
		dsl.Description("Delete a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.DELETE("/groupsio/mailing-lists/{subgroup_id}")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusNoContent)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list-count", func() {
		dsl.Description("Get count of GroupsIO subgroups for a project")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("project_uid", dsl.String, "LFX v2 project UID", func() {
				dsl.Format(dsl.FormatUUID)
			})
			dsl.Required("project_uid")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioCountType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/count")
			dsl.Param("project_uid")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list-member-count", func() {
		dsl.Description("Get count of members in a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioCountType)
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/member_count")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list-sync-diff", func() {
		dsl.Description("Compute the membership reconciliation diff between a GroupsIO subgroup and its linked committee")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			DirectionOverrideAttribute()
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncDiffType)
		dsl.Error("NotFound", NotFoundError, "Subgroup or linked committee not found")
		dsl.Error("BadRequest", BadRequestError, "Subgroup has no linked committee, or its sync_mode does not support sync-diff")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Mailing list's linked committee changed while the sync-diff job was running")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/sync-diff")
			dsl.Param("subgroup_id")
			dsl.Param("direction")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("apply-groupsio-mailing-list-sync-diff", func() {
		dsl.Description("Apply an admin-approved subset of a previously computed sync-diff: add and remove " +
			"members on the sync-diff's target side (committee or mailing list, per the linked committee's " +
			"sync_mode) to reconcile it against the source side")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Extend(GroupsioSyncApplyRequestType)
			dsl.Required("subgroup_id", "committee_uid", "adds", "removes")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncApplyResultType)
		dsl.Error("NotFound", NotFoundError, "Subgroup or linked committee not found")
		dsl.Error("BadRequest", BadRequestError, "Subgroup has no linked committee, or its sync_mode does not support sync-apply")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Mailing list's linked committee changed since the diff was computed or while the sync-apply job was running")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists/{subgroup_id}/sync-apply")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("start-groupsio-mailing-list-sync-diff", func() {
		dsl.Description("Start computing the membership reconciliation diff between a GroupsIO subgroup and its " +
			"linked committee asynchronously, returning a job ID to poll instead of waiting for it to complete")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			DirectionOverrideAttribute()
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncJobStartType)
		dsl.Error("NotFound", NotFoundError, "Subgroup or linked committee not found")
		dsl.Error("BadRequest", BadRequestError, "Subgroup has no linked committee, or its sync_mode does not support sync-diff")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists/{subgroup_id}/sync-diff/start")
			dsl.Param("subgroup_id")
			dsl.Param("direction")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list-sync-diff-status", func() {
		dsl.Description("Get the progress/result of a sync-diff job started by start-groupsio-mailing-list-sync-diff")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Attribute("job_id", dsl.String, "Sync-diff job ID")
			DirectionOverrideAttribute()
			dsl.Required("subgroup_id", "job_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncDiffStatusType)
		dsl.Error("NotFound", NotFoundError, "Subgroup, linked committee, or job not found")
		dsl.Error("BadRequest", BadRequestError, "job_id is not a valid sync-diff job ID")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Mailing list's linked committee changed since the job was started")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/sync-diff/{job_id}/status")
			dsl.Param("subgroup_id")
			dsl.Param("job_id")
			dsl.Param("direction")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("start-groupsio-mailing-list-sync-apply", func() {
		dsl.Description("Start applying an admin-approved subset of a previously computed sync-diff asynchronously, " +
			"returning a job ID to poll instead of waiting for it to complete")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Extend(GroupsioSyncApplyRequestType)
			dsl.Required("subgroup_id", "committee_uid", "adds", "removes")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncJobStartType)
		dsl.Error("NotFound", NotFoundError, "Subgroup or linked committee not found")
		dsl.Error("BadRequest", BadRequestError, "Subgroup has no linked committee, or its sync_mode does not support sync-apply")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Mailing list's linked committee no longer matches the sync-diff this apply was approved against")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists/{subgroup_id}/sync-apply/start")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-mailing-list-sync-apply-status", func() {
		dsl.Description("Get the progress/result of a sync-apply job started by start-groupsio-mailing-list-sync-apply")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Attribute("job_id", dsl.String, "Sync-apply job ID")
			dsl.Required("subgroup_id", "job_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioSyncApplyStatusType)
		dsl.Error("NotFound", NotFoundError, "Subgroup, linked committee, or job not found")
		dsl.Error("BadRequest", BadRequestError, "job_id is not a valid sync-apply job ID")
		dsl.Error("Unauthorized", UnauthorizedError, "Caller lacks writer access to the linked committee")
		dsl.Error("Conflict", ConflictError, "Mailing list's linked committee changed since the job was started")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/sync-apply/{job_id}/status")
			dsl.Param("subgroup_id")
			dsl.Param("job_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// ---- GroupsIO Member endpoints ----

	dsl.Method("list-groupsio-members", func() {
		dsl.Description("List members of a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioMemberListType)
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/members")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("add-groupsio-member", func() {
		dsl.Description("Add a member to a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Extend(GroupsioMemberRequestType)
			dsl.Required("subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioMemberType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("Unauthorized", UnauthorizedError, "Self-service subscription not permitted")
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("Conflict", ConflictError, "Member already exists")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists/{subgroup_id}/members")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusCreated)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("Unauthorized", dsl.StatusForbidden)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("Conflict", dsl.StatusConflict)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-member", func() {
		dsl.Description("Get a member of a GroupsIO subgroup by ID. The ETag response header carries the resource's revision for use as If-Match on update")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Attribute("member_id", dsl.String, "Member ID")
			dsl.Required("subgroup_id", "member_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(func() {
			dsl.Attribute("member", GroupsioMemberType)
			EtagAttribute()
			dsl.Required("member")
		})
		dsl.Error("NotFound", NotFoundError, "Member not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/members/{member_id}")
			dsl.Param("subgroup_id")
			dsl.Param("member_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK, func() {
				dsl.Body("member")
				dsl.Header("etag:ETag")
			})
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("update-groupsio-member", func() {
		dsl.Description("Update a member of a GroupsIO subgroup. An optional If-Match header (the ETag from a GET) makes the update fail with 412 if the resource changed since it was read. " +
			"Update semantics: although this is a PUT, it is not a full replacement. Only the fields the request supplies are sent to ITX; " +
			"an omitted field, and an empty value for an unconstrained string field (name, organization, job_title), is left out of the ITX request rather than sent as a zero value, so those fields cannot be cleared through this endpoint. " +
			"Constrained fields are validated when present, so an empty or invalid value is rejected with 400: email must be a valid email address, member_type must be direct, mod_status must be one of none, moderator, owner, and delivery_mode must be one of the supported email_delivery_* modes. " +
			"No field other than subgroup_id and member_id is required. " +
			"If-Match: optional; a stale value returns 412 Precondition Failed, a missing or empty value applies the update unconditionally (no 428), " +
			"and the value is forwarded to ITX without format validation. " +
			"This deviates from the platform policy (PUT is full replacement, If-Match required with 428), which this endpoint does not yet follow. " +
			"Policy: https://github.com/linuxfoundation/lfx-skills/blob/main/skills/lfx-platform-architecture/references/update-semantics-policy.md")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Attribute("member_id", dsl.String, "Member ID")
			dsl.Extend(GroupsioMemberRequestType)
			dsl.Required("subgroup_id", "member_id")
			IfMatchAttribute()
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioMemberType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Member not found")
		dsl.Error("PreconditionFailed", PreconditionFailedError, "If-Match is stale: the resource changed since it was read")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.PUT("/groupsio/mailing-lists/{subgroup_id}/members/{member_id}")
			dsl.Param("subgroup_id")
			dsl.Param("member_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Header("if_match:If-Match")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("PreconditionFailed", dsl.StatusPreconditionFailed)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("delete-groupsio-member", func() {
		dsl.Description("Delete a member from a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Attribute("member_id", dsl.String, "Member ID")
			dsl.Required("subgroup_id", "member_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Error("NotFound", NotFoundError, "Member not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.DELETE("/groupsio/mailing-lists/{subgroup_id}/members/{member_id}")
			dsl.Param("subgroup_id")
			dsl.Param("member_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusNoContent)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("invite-groupsio-members", func() {
		dsl.Description("Invite members to a GroupsIO subgroup by email")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID")
			dsl.Extend(GroupsioInviteMembersRequestType)
			dsl.Required("subgroup_id", "emails")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Subgroup not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/mailing-lists/{subgroup_id}/invitemembers")
			dsl.Param("subgroup_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusNoContent)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// ---- Other endpoints ----

	dsl.Method("check-groupsio-subscriber", func() {
		dsl.Description("Check if an email address is subscribed to a GroupsIO subgroup")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Extend(GroupsioCheckSubscriberRequestType)
			dsl.Required("email", "subgroup_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioCheckSubscriberResponseType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.POST("/groupsio/checksubscriber")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// ---- GroupsIO Artifact endpoints ----

	dsl.Method("get-groupsio-artifact", func() {
		dsl.Description("Get a GroupsIO subgroup artifact by ID")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID (GroupsIO group ID)")
			dsl.Attribute("artifact_id", dsl.String, "Artifact UUID")
			dsl.Required("subgroup_id", "artifact_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioArtifactType)
		dsl.Error("NotFound", NotFoundError, "Artifact not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}")
			dsl.Param("subgroup_id")
			dsl.Param("artifact_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("get-groupsio-artifact-download", func() {
		dsl.Description("Get a presigned S3 download URL for a GroupsIO subgroup artifact")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID (GroupsIO group ID)")
			dsl.Attribute("artifact_id", dsl.String, "Artifact UUID")
			dsl.Required("subgroup_id", "artifact_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioArtifactDownloadType)
		dsl.Error("NotFound", NotFoundError, "Artifact not found or no file available")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.GET("/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}/download")
			dsl.Param("subgroup_id")
			dsl.Param("artifact_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("update-groupsio-artifact", func() {
		dsl.Description("Set the display name of a GroupsIO subgroup artifact. This is a targeted action: only the name LFX shows changes; the filename and link URL stay as Groups.io has them, and nothing changes in Groups.io. If-Match is not honored: the rename applies unconditionally (last write wins, no 412 or 428)")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID (GroupsIO group ID)")
			dsl.Attribute("artifact_id", dsl.String, "Artifact UUID")
			dsl.Attribute("name", dsl.String, "Display name (1 to 255 characters)", func() {
				dsl.MinLength(1)
				dsl.MaxLength(255)
				dsl.Pattern(`\S`) // not blank
			})
			dsl.Required("subgroup_id", "artifact_id", "name")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Result(GroupsioArtifactType)
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Artifact not found or deleted")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.PUT("/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}")
			dsl.Param("subgroup_id")
			dsl.Param("artifact_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusOK)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	dsl.Method("delete-groupsio-artifact", func() {
		dsl.Description("Soft delete a GroupsIO subgroup artifact. The artifact is kept with deleted_at and deleted_by and stays indexed, but is hidden from the app; the message it came from is not changed in Groups.io. Deleting an artifact that is already deleted succeeds")
		dsl.Security(JWTAuth)
		dsl.Payload(func() {
			BearerTokenAttribute()
			dsl.Attribute("subgroup_id", dsl.String, "Subgroup ID (GroupsIO group ID)")
			dsl.Attribute("artifact_id", dsl.String, "Artifact UUID")
			dsl.Required("subgroup_id", "artifact_id")
			dsl.Token("bearer_token", dsl.String)
		})
		dsl.Error("BadRequest", BadRequestError, "Bad request")
		dsl.Error("NotFound", NotFoundError, "Artifact not found")
		dsl.Error("InternalServerError", InternalServerError, "Internal server error")
		dsl.Error("ServiceUnavailable", ServiceUnavailableError, "Service unavailable")
		dsl.HTTP(func() {
			dsl.DELETE("/groupsio/mailing-lists/{subgroup_id}/artifacts/{artifact_id}")
			dsl.Param("subgroup_id")
			dsl.Param("artifact_id")
			dsl.Header("bearer_token:Authorization")
			dsl.Response(dsl.StatusNoContent)
			dsl.Response("BadRequest", dsl.StatusBadRequest)
			dsl.Response("NotFound", dsl.StatusNotFound)
			dsl.Response("InternalServerError", dsl.StatusInternalServerError)
			dsl.Response("ServiceUnavailable", dsl.StatusServiceUnavailable)
		})
	})

	// Serve OpenAPI spec files under the /_groupsio/ prefix to match the httproute and ruleset.
	dsl.Files("/_groupsio/openapi.json", "gen/http/openapi.json", func() {
		dsl.Meta("swagger:generate", "false")
	})
	dsl.Files("/_groupsio/openapi3.json", "gen/http/openapi3.json", func() {
		dsl.Meta("swagger:generate", "false")
	})
	dsl.Files("/_groupsio/openapi.yaml", "gen/http/openapi.yaml", func() {
		dsl.Meta("swagger:generate", "false")
	})
	dsl.Files("/_groupsio/openapi3.yaml", "gen/http/openapi3.yaml", func() {
		dsl.Meta("swagger:generate", "false")
	})
})
