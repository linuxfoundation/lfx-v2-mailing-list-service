// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

// Package proxy provides the ITX HTTP proxy client for GroupsIO operations.
package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/auth0/go-auth0/authentication"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
	pkgauth "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/auth"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/httpclient"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/oauth2"
)

const itxScope = "read:projects manage:groupsio"

// Config holds ITX proxy configuration.
type Config struct {
	BaseURL     string
	ClientID    string
	PrivateKey  string // RSA private key in PEM format
	Auth0Domain string
	Audience    string
	Timeout     time.Duration
}

// itx implements port.GroupsIOServiceWriter via the ITX HTTP API.
type itx struct {
	httpClient *httpclient.Client
	config     Config
}

// writeHeaders returns the headers of an update request: the JSON content type, and the If-Match
// precondition when the caller sent one.
func writeHeaders(ifMatch string) map[string]string {
	headers := map[string]string{"Content-Type": "application/json"}
	if ifMatch != "" {
		headers["If-Match"] = ifMatch
	}
	return headers
}

// buildURL constructs an ITX endpoint URL from path segments using url.JoinPath,
// making it safe regardless of whether BaseURL has a trailing slash.
func (c *itx) buildURL(paths ...string) (string, error) {
	return url.JoinPath(c.config.BaseURL, paths...)
}

// mapHTTPError converts HTTP status codes to domain errors.
func (c *itx) mapHTTPError(statusCode int, body []byte) error {
	msg := string(body)
	switch statusCode {
	case http.StatusNotFound:
		return errs.NewNotFound(fmt.Sprintf("resource not found: %s", msg))
	case http.StatusBadRequest:
		return errs.NewValidation(fmt.Sprintf("bad request: %s", msg))
	case http.StatusConflict:
		return errs.NewConflict(fmt.Sprintf("conflict: %s", msg))
	case http.StatusPreconditionFailed:
		return errs.NewPreconditionFailed(fmt.Sprintf("precondition failed: %s", msg))
	case http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout:
		return errs.NewServiceUnavailable(fmt.Sprintf("ITX service unavailable: %s", msg))
	default:
		return errs.NewUnexpected(fmt.Sprintf("ITX error (status %d): %s", statusCode, msg))
	}
}

// handleRequestError converts a httpclient error into a domain error.
func (c *itx) handleRequestError(err error) error {
	var retryErr *httpclient.RetryableError
	if errors.As(err, &retryErr) {
		return c.mapHTTPError(retryErr.StatusCode, []byte(retryErr.Message))
	}
	return errs.NewServiceUnavailable("ITX service request failed", err)
}

// ---- GroupsIOServiceWriter implementation ----

// CreateService creates a new GroupsIO service.
func (c *itx) CreateService(ctx context.Context, svc *model.GroupsIOService) (*model.GroupsIOService, error) {
	bodyBytes, err := json.Marshal(toWireServiceRequest(svc))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_service")
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(bodyBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	var wire serviceWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireService(&wire), nil
}

// UpdateService updates a GroupsIO service.
func (c *itx) UpdateService(ctx context.Context, serviceID string, svc *model.GroupsIOService) (*model.GroupsIOService, error) {
	bodyBytes, err := json.Marshal(toWireServiceRequest(svc))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_service", serviceID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPut, u, bytes.NewReader(bodyBytes), writeHeaders(svc.IfMatch))
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	// ITX returns 204 No Content on successful update; fetch the updated resource.
	if len(resp.Body) == 0 {
		return c.getService(ctx, serviceID)
	}

	var wire serviceWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireService(&wire), nil
}

// DeleteService deletes a GroupsIO service.
func (c *itx) DeleteService(ctx context.Context, serviceID string) error {
	u, err := c.buildURL("v2", "groupsio_service", serviceID)
	if err != nil {
		return errs.NewUnexpected("failed to build URL", err)
	}
	_, err = c.httpClient.Request(ctx, http.MethodDelete, u, nil, nil)
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// getService retrieves a GroupsIO service by ID (used internally by UpdateService on 204 responses).
func (c *itx) getService(ctx context.Context, serviceID string) (*model.GroupsIOService, error) {
	u, err := c.buildURL("v2", "groupsio_service", serviceID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	var wire serviceWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	svc := fromWireService(&wire)
	svc.ETag = resp.Headers.Get("ETag")
	return svc, nil
}

// ---- GroupsIOMailingListWriter implementation ----

func (c *itx) getSubgroup(ctx context.Context, mailingListID string) (*model.GroupsIOMailingList, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, c.handleRequestError(err)
	}
	var wire subgroupWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	ml := fromWireSubgroup(&wire)
	ml.ETag = resp.Headers.Get("ETag")
	return ml, nil
}

// CreateMailingList creates a new GroupsIO mailing list (subgroup).
func (c *itx) CreateMailingList(ctx context.Context, ml *model.GroupsIOMailingList) (*model.GroupsIOMailingList, error) {
	bodyBytes, err := json.Marshal(toWireSubgroupRequest(ml))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_subgroup")
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(bodyBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	var wire subgroupWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireSubgroup(&wire), nil
}

// UpdateMailingList updates an existing GroupsIO mailing list (subgroup).
func (c *itx) UpdateMailingList(ctx context.Context, mailingListID string, ml *model.GroupsIOMailingList) (*model.GroupsIOMailingList, error) {
	bodyBytes, err := json.Marshal(toWireSubgroupRequest(ml))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPut, u, bytes.NewReader(bodyBytes), writeHeaders(ml.IfMatch))
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	// ITX returns 204 No Content on successful update; fetch the updated resource.
	if len(resp.Body) == 0 {
		return c.getSubgroup(ctx, mailingListID)
	}

	var wire subgroupWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireSubgroup(&wire), nil
}

// DeleteMailingList deletes a GroupsIO mailing list (subgroup).
func (c *itx) DeleteMailingList(ctx context.Context, mailingListID string) error {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID)
	if err != nil {
		return errs.NewUnexpected("failed to build URL", err)
	}
	_, err = c.httpClient.Request(ctx, http.MethodDelete, u, nil, nil)
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// ---- GroupsIOMailingListMemberReader implementation ----

// ListMembers lists all members of a GroupsIO mailing list.
func (c *itx) ListMembers(ctx context.Context, mailingListID string) ([]*model.GrpsIOMember, int, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "members")
	if err != nil {
		return nil, 0, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, 0, c.handleRequestError(err)
	}

	var wire memberListResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, 0, errs.NewUnexpected("failed to parse response", err)
	}

	items := make([]*model.GrpsIOMember, len(wire.Data))
	for i, item := range wire.Data {
		items[i] = fromWireMember(item)
	}
	return items, len(items), nil
}

// GetMember retrieves a GroupsIO member by ID.
func (c *itx) GetMember(ctx context.Context, mailingListID string, memberID string) (*model.GrpsIOMember, error) {
	return c.getMember(ctx, mailingListID, memberID)
}

// CheckSubscriber checks whether an email address is subscribed to a GroupsIO mailing list.
func (c *itx) CheckSubscriber(ctx context.Context, mailingListID string, email string) (bool, error) {
	bodyBytes, err := json.Marshal(&checkSubscriberRequestWire{Email: email, SubgroupID: mailingListID})
	if err != nil {
		return false, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_checksubscriber")
	if err != nil {
		return false, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(bodyBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return false, c.handleRequestError(err)
	}

	var wire checkSubscriberResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return false, errs.NewUnexpected("failed to parse response", err)
	}
	return wire.Subscribed, nil
}

// ---- GroupsIOMailingListMemberWriter implementation ----

// getMember retrieves a GroupsIO member by ID (used internally by UpdateMember on 204 responses).
func (c *itx) getMember(ctx context.Context, mailingListID string, memberID string) (*model.GrpsIOMember, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "members", memberID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, c.handleRequestError(err)
	}
	var wire memberWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	member := fromWireMember(&wire)
	member.ETag = resp.Headers.Get("ETag")
	return member, nil
}

// AddMember adds a new member to a GroupsIO mailing list (subgroup).
func (c *itx) AddMember(ctx context.Context, mailingListID string, member *model.GrpsIOMember) (*model.GrpsIOMember, error) {
	bodyBytes, err := json.Marshal(toWireMemberRequest(member))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "members")
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(bodyBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	var wire memberWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireMember(&wire), nil
}

// UpdateMember updates an existing GroupsIO member.
func (c *itx) UpdateMember(ctx context.Context, mailingListID string, memberID string, member *model.GrpsIOMember) (*model.GrpsIOMember, error) {
	bodyBytes, err := json.Marshal(toWireMemberRequest(member))
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "members", memberID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPut, u, bytes.NewReader(bodyBytes), writeHeaders(member.IfMatch))
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	// ITX returns 204 No Content on successful update; fetch the updated resource.
	if len(resp.Body) == 0 {
		return c.getMember(ctx, mailingListID, memberID)
	}

	var wire memberWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireMember(&wire), nil
}

// DeleteMember removes a member from a GroupsIO mailing list.
func (c *itx) DeleteMember(ctx context.Context, mailingListID string, memberID string) error {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "members", memberID)
	if err != nil {
		return errs.NewUnexpected("failed to build URL", err)
	}
	_, err = c.httpClient.Request(ctx, http.MethodDelete, u, nil, nil)
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// InviteMembers sends invitations to a list of emails for a GroupsIO mailing list.
func (c *itx) InviteMembers(ctx context.Context, mailingListID string, emails []string) error {
	bodyBytes, err := json.Marshal(&inviteMembersRequestWire{Emails: emails})
	if err != nil {
		return errs.NewUnexpected("failed to marshal request", err)
	}

	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "invite_members")
	if err != nil {
		return errs.NewUnexpected("failed to build URL", err)
	}
	_, err = c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(bodyBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// AcceptInvite calls the ITX GroupsIO backend to enrich all mailing-list member records
// tied to email with the accepted username and profile data.
// It satisfies port.InviteAcceptanceClient.
func (c *itx) AcceptInvite(ctx context.Context, email, username string) error {
	body, err := json.Marshal(acceptInviteRequestWire{Email: email, Username: username})
	if err != nil {
		return errs.NewUnexpected("failed to marshal accept-invite request", err)
	}

	u, err := c.buildURL("v2", "groupsio", "invite_accepted")
	if err != nil {
		return errs.NewUnexpected("failed to build accept-invite URL", err)
	}

	_, err = c.httpClient.Request(ctx, http.MethodPost, u, bytes.NewReader(body), map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// ---- GroupsIOMailingListReader implementation ----

// ListMailingLists lists GroupsIO mailing lists filtered by project and/or committee v1 IDs.
// ITX accepts exactly one selector. When both filters are supplied, discover by committee
// and apply the project filter locally (the committee response is not paginated by ITX).
func (c *itx) ListMailingLists(ctx context.Context, projectID string, committeeID string) ([]*model.GroupsIOMailingList, int, error) {
	if projectID == "" && committeeID == "" {
		return nil, 0, errs.NewValidation("a project or committee filter is required")
	}
	u, err := c.buildURL("v2", "groupsio_subgroup")
	if err != nil {
		return nil, 0, errs.NewUnexpected("failed to build URL", err)
	}
	q := url.Values{}
	if committeeID != "" {
		q.Set("committee_id", committeeID)
	} else {
		q.Set("project_id", projectID)
	}
	u += "?" + q.Encode()

	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, 0, c.handleRequestError(err)
	}

	var wire subgroupListResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, 0, errs.NewUnexpected("failed to parse response", err)
	}
	// A missing/unknown envelope must not masquerade as an unlinked committee.
	if wire.Data == nil || wire.Metadata == nil || wire.Metadata.TotalResults == nil {
		return nil, 0, errs.NewUnexpected("invalid mailing list response: expected data and meta.total_results")
	}

	items := make([]*model.GroupsIOMailingList, 0, len(wire.Data))
	for _, item := range wire.Data {
		if item == nil {
			return nil, 0, errs.NewUnexpected("invalid mailing list response: null subgroup")
		}
		if projectID != "" && committeeID != "" && item.ProjectID != projectID {
			continue
		}
		items = append(items, fromWireSubgroup(item))
	}
	total := *wire.Metadata.TotalResults
	if projectID != "" && committeeID != "" {
		total = len(items)
	}
	return items, total, nil
}

// GetMailingList retrieves a GroupsIO mailing list by ID.
func (c *itx) GetMailingList(ctx context.Context, mailingListID string) (*model.GroupsIOMailingList, error) {
	return c.getSubgroup(ctx, mailingListID)
}

// GetMailingListCount returns the count of mailing lists for a given v1 project ID.
func (c *itx) GetMailingListCount(ctx context.Context, projectID string) (int, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", "count")
	if err != nil {
		return 0, errs.NewUnexpected("failed to build URL", err)
	}
	u += "?" + url.Values{"project_id": {projectID}}.Encode()

	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return 0, c.handleRequestError(err)
	}

	var wire countResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return 0, errs.NewUnexpected("failed to parse response", err)
	}
	return wire.Count, nil
}

// GetMailingListMemberCount returns the count of members in a given mailing list.
func (c *itx) GetMailingListMemberCount(ctx context.Context, mailingListID string) (int, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", mailingListID, "member_count")
	if err != nil {
		return 0, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return 0, c.handleRequestError(err)
	}

	var wire countResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return 0, errs.NewUnexpected("failed to parse response", err)
	}
	return wire.Count, nil
}

// ---- GroupsIOServiceReader implementation ----

// listServices retrieves a list of GroupsIO services, optionally filtered by project_id.
func (c *itx) listServices(ctx context.Context, projectID string) (*serviceListResponseWire, error) {
	u, err := c.buildURL("v2", "groupsio_service")
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	if projectID != "" {
		u += "?" + url.Values{"project_id": {projectID}}.Encode()
	}

	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, c.handleRequestError(err)
	}

	var wire serviceListResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return &wire, nil
}

// ListServices lists GroupsIO services, optionally filtered by project_id.
func (c *itx) ListServices(ctx context.Context, projectID string) ([]*model.GroupsIOService, int, error) {
	wire, err := c.listServices(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}

	svcs := make([]*model.GroupsIOService, len(wire.Items))
	for i, item := range wire.Items {
		svcs[i] = fromWireService(item)
	}
	return svcs, wire.Total, nil
}

// GetService retrieves a GroupsIO service by ID.
func (c *itx) GetService(ctx context.Context, serviceID string) (*model.GroupsIOService, error) {
	return c.getService(ctx, serviceID)
}

// GetProjects returns the v1 project IDs that have at least one GroupsIO service.
func (c *itx) GetProjects(ctx context.Context) ([]string, error) {
	wire, err := c.listServices(ctx, "")
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(wire.Items))
	for _, item := range wire.Items {
		if item.ProjectID != "" {
			seen[item.ProjectID] = struct{}{}
		}
	}

	projectIDs := make([]string, 0, len(seen))
	for id := range seen {
		projectIDs = append(projectIDs, id)
	}
	return projectIDs, nil
}

// FindParentService finds the primary service for a given v1 project ID.
func (c *itx) FindParentService(ctx context.Context, projectID string) (*model.GroupsIOService, error) {
	wire, err := c.listServices(ctx, projectID)
	if err != nil {
		return nil, err
	}

	for _, item := range wire.Items {
		if item.Type == "v2_primary" {
			return fromWireService(item), nil
		}
	}
	return nil, errs.NewNotFound("no parent service found for project")
}

// ---- GroupsIOArtifactReader implementation ----

// GetArtifact retrieves a single artifact by subgroup ID and artifact ID.
func (c *itx) GetArtifact(ctx context.Context, subgroupID string, artifactID string) (*model.GroupsIOArtifact, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", subgroupID, "artifacts", artifactID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return nil, c.handleRequestError(err)
	}
	var wire artifactWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireArtifact(&wire), nil
}

// GetArtifactDownloadURL returns a presigned S3 download URL for a file artifact.
func (c *itx) GetArtifactDownloadURL(ctx context.Context, subgroupID string, artifactID string) (string, error) {
	u, err := c.buildURL("v2", "groupsio_subgroup", subgroupID, "artifacts", artifactID, "download")
	if err != nil {
		return "", errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodGet, u, nil, nil)
	if err != nil {
		return "", c.handleRequestError(err)
	}
	var wire artifactDownloadResponseWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return "", errs.NewUnexpected("failed to parse response", err)
	}
	return wire.URL, nil
}

// ---- GroupsIOArtifactWriter implementation ----

var (
	// artifactIDPattern matches an artifact ID, which ITX derives as a UUID.
	artifactIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	// subgroupIDPattern matches a plain path segment. It admits both numeric and UUID subgroup IDs and rejects
	// ".", ".." and anything containing a slash, so an ID cannot change which ITX route is called.
	subgroupIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// validateArtifactWriteIDs rejects IDs that could change the ITX route: url.JoinPath collapses "." and ".."
// elements, so an unchecked artifact ID of ".." would send a write to the mailing list instead of one artifact.
// The service credential makes this the only check on which ITX route a write reaches.
func validateArtifactWriteIDs(subgroupID, artifactID string) error {
	if !subgroupIDPattern.MatchString(subgroupID) {
		return errs.NewValidation("invalid subgroup id")
	}
	if !artifactIDPattern.MatchString(artifactID) {
		return errs.NewValidation("invalid artifact id")
	}
	return nil
}

// UpdateArtifactName sets the display name of an artifact. ITX changes only its own copy: the filename
// and link URL, which mirror Groups.io, are untouched.
func (c *itx) UpdateArtifactName(ctx context.Context, subgroupID string, artifactID string, name string, modifiedBy *model.ArtifactUser) (*model.GroupsIOArtifact, error) {
	if err := validateArtifactWriteIDs(subgroupID, artifactID); err != nil {
		return nil, err
	}
	bodyBytes, err := json.Marshal(&artifactNameRequestWire{Name: name, LastModifiedBy: toWireArtifactUser(modifiedBy)})
	if err != nil {
		return nil, errs.NewUnexpected("failed to marshal request", err)
	}
	u, err := c.buildURL("v2", "groupsio_subgroup", subgroupID, "artifacts", artifactID)
	if err != nil {
		return nil, errs.NewUnexpected("failed to build URL", err)
	}
	resp, err := c.httpClient.Request(ctx, http.MethodPut, u, bytes.NewReader(bodyBytes), writeHeaders(""))
	if err != nil {
		return nil, c.handleRequestError(err)
	}
	var wire artifactWire
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		return nil, errs.NewUnexpected("failed to parse response", err)
	}
	return fromWireArtifact(&wire), nil
}

// DeleteArtifact soft deletes an artifact in ITX. The record is kept with deleted_at and deleted_by.
func (c *itx) DeleteArtifact(ctx context.Context, subgroupID string, artifactID string, deletedBy *model.ArtifactUser) error {
	if err := validateArtifactWriteIDs(subgroupID, artifactID); err != nil {
		return err
	}
	bodyBytes, err := json.Marshal(&artifactDeleteRequestWire{DeletedBy: toWireArtifactUser(deletedBy)})
	if err != nil {
		return errs.NewUnexpected("failed to marshal request", err)
	}
	u, err := c.buildURL("v2", "groupsio_subgroup", subgroupID, "artifacts", artifactID)
	if err != nil {
		return errs.NewUnexpected("failed to build URL", err)
	}
	_, err = c.httpClient.Request(ctx, http.MethodDelete, u, bytes.NewReader(bodyBytes), writeHeaders(""))
	if err != nil {
		return c.handleRequestError(err)
	}
	return nil
}

// NewProxy creates a new ITX proxy client with OAuth2 M2M authentication using private key.
func NewProxy(ctx context.Context, config Config) (port.GroupsIOReaderWriter, error) {

	if config.PrivateKey == "" {
		slog.ErrorContext(ctx, "ITX client private key is not set")
		return nil, fmt.Errorf("ITX client private key is required")
	}

	// Create an otel-instrumented HTTP client for Auth0 token requests;
	// ITX API calls are instrumented separately via oauthHTTPClient below.
	otelClient := &http.Client{
		Transport: otelhttp.NewTransport(http.DefaultTransport),
		Timeout:   config.Timeout,
	}

	authConfig, err := authentication.New(
		ctx,
		config.Auth0Domain,
		authentication.WithClientID(config.ClientID),
		authentication.WithClientAssertion(config.PrivateKey, "RS256"),
		authentication.WithClient(otelClient),
	)
	if err != nil {
		slog.ErrorContext(ctx, "failed to create Auth0 authentication client", "error", err)
		return nil, fmt.Errorf("failed to create Auth0 authentication client: %w", err)
	}

	tokenSource := pkgauth.NewAuth0TokenSource(ctx, authConfig, config.Audience, itxScope)
	// Wrap the oauth2 transport with otelhttp so ITX API calls appear in traces.
	oauthHTTPClient := oauth2.NewClient(ctx, oauth2.ReuseTokenSource(nil, tokenSource))
	oauthHTTPClient.Transport = otelhttp.NewTransport(oauthHTTPClient.Transport)
	oauthHTTPClient.Timeout = config.Timeout

	return &itx{
		httpClient: httpclient.NewClientWithHTTPClient(
			httpclient.Config{
				Timeout: config.Timeout,
			},
			oauthHTTPClient),
		config: config,
	}, nil
}
