// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package proxy

import (
	"strconv"
	"strings"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/converter"
)

// ---- wire ↔ domain translation helpers ----

func fromWireService(w *serviceWire) *model.GroupsIOService {
	if w == nil {
		return nil
	}
	createdAt, _ := converter.ParseRFC3339(w.CreatedAt)
	updatedAt, _ := converter.ParseRFC3339(w.UpdatedAt)
	return &model.GroupsIOService{
		UID:        w.ID,
		ProjectUID: w.ProjectID,
		Type:       w.Type,
		GroupID:    converter.NonZeroInt64(w.GroupID),
		Domain:     w.Domain,
		Prefix:     w.Prefix,
		Status:     w.Status,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}
}

func toWireServiceRequest(svc *model.GroupsIOService) *serviceRequestWire {
	return &serviceRequestWire{
		ProjectID: svc.ProjectUID,
		Type:      svc.Type,
		GroupID:   converter.Int64Val(svc.GroupID),
		Domain:    svc.Domain,
		Prefix:    svc.Prefix,
		Status:    svc.Status,
	}
}

func fromWireSubgroup(w *subgroupWire) *model.GroupsIOMailingList {
	if w == nil {
		return nil
	}
	// ITX identifies mailing lists by their numeric group_id, not a UUID.
	uid := strconv.FormatInt(w.GroupID, 10)
	createdAt, _ := converter.ParseRFC3339(w.CreatedAt)
	updatedAt, _ := converter.ParseRFC3339(w.UpdatedAt)
	ml := &model.GroupsIOMailingList{
		UID:         uid,
		ProjectUID:  w.ProjectID,
		ServiceUID:  w.ParentID,
		GroupID:     converter.NonZeroInt64(w.GroupID),
		GroupName:   w.Name,
		Description: w.Description,
		Type:        w.Type,
		// Public mirrors transformV1ToGrpsIOMailingList's visibility handling: ITX's
		// "visibility" wire field is "public" | "private" (or "custom" when the subgroup's
		// Groups.io settings match neither preset), and only "public" grants public access —
		// any other or unrecognized value is treated as private. ITX "private" reads back as
		// audience_access "approval_required"; other values pass through unchanged.
		Public:         strings.EqualFold(w.AudienceAccess, "public"),
		AudienceAccess: model.AudienceAccessFromITXVisibility(w.AudienceAccess),
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}
	if w.CommitteeID != "" {
		ml.Committees = []model.Committee{{
			UID:                   w.CommitteeID,
			AllowedVotingStatuses: w.CommitteeFilters,
			CommitteeRoleFilters:  w.CommitteeRoleFilters,
			SyncMode:              w.SyncMode,
		}}
	}
	return ml
}

// ITX subgroup "visibility" values. ITX accepts only these two on create, plus "custom" on update.
const (
	itxVisibilityPublic  = "public"
	itxVisibilityPrivate = "private"
)

// toWireVisibility translates a v2 audience_access value into ITX's subgroup "visibility" wire
// field. ITX accepts only "public" or "private" on create (and also "custom" on update, when it
// is not a change), so:
//   - "public" is sent as "public", unless the request's public flag is explicitly false (archives
//     for members only): then it is sent as "private", the only ITX preset that hides archives;
//   - "approval_required", "invite_only" and "private" are sent as "private" (ITX makes an
//     unlisted Groups.io subgroup, restricted unless the list type is "announcement", so the
//     two private audiences behave the same);
//   - any other value, including "" and "custom", is returned unchanged. An empty value stays
//     omitted on the wire so an update keeps the stored visibility, and ITX validates the rest.
//
// public is nil when the request omits it, and is ignored for every audience other than "public".
// Matching is case-insensitive, like fromWireSubgroup's read-side "public" check.
func toWireVisibility(audienceAccess string, public *bool) string {
	switch {
	case strings.EqualFold(audienceAccess, model.AudienceAccessPublic):
		if public != nil && !*public {
			return itxVisibilityPrivate
		}
		return itxVisibilityPublic
	case strings.EqualFold(audienceAccess, model.AudienceAccessApprovalRequired),
		strings.EqualFold(audienceAccess, model.AudienceAccessInviteOnly),
		strings.EqualFold(audienceAccess, itxVisibilityPrivate):
		return itxVisibilityPrivate
	default:
		return audienceAccess
	}
}

func toWireSubgroupRequest(ml *model.GroupsIOMailingList) *subgroupRequestWire {
	req := &subgroupRequestWire{
		ProjectID:      ml.ProjectUID,
		ParentID:       ml.ServiceUID,
		Name:           ml.GroupName,
		Description:    ml.Description,
		Type:           ml.Type,
		AudienceAccess: toWireVisibility(ml.AudienceAccess, ml.RequestedPublic),
	}
	if len(ml.Committees) > 0 {
		committeeID := ml.Committees[0].UID
		req.CommitteeID = &committeeID
		req.SyncMode = ml.Committees[0].SyncMode
		// Preserve nil (field not touched) vs. non-nil-empty (explicitly cleared) through
		// to the wire: see the omitempty note on subgroupRequestWire.
		if votingStatuses := ml.Committees[0].AllowedVotingStatuses; votingStatuses != nil {
			req.CommitteeFilters = &votingStatuses
		}
		if roleFilters := ml.Committees[0].CommitteeRoleFilters; roleFilters != nil {
			req.CommitteeRoleFilters = &roleFilters
		}
	}
	return req
}

// ---- member wire ↔ domain translation helpers ----

func fromWireMember(w *memberWire) *model.GrpsIOMember {
	if w == nil {
		return nil
	}
	createdAt, _ := converter.ParseRFC3339(w.CreatedAt)
	updatedAt, _ := converter.ParseRFC3339(w.UpdatedAt)
	// Resolve UID: POST responses return member_id (int), GET responses return id (string).
	uid := w.ID
	if uid == "" && w.MemberID != 0 {
		uid = strconv.FormatInt(w.MemberID, 10)
	}
	m := &model.GrpsIOMember{
		UID:            uid,
		Email:          w.Email,
		GroupsFullName: w.Name,
		Username:       w.Username,
		DeliveryMode:   w.DeliveryMode,
		ModStatus:      w.ModStatus,
		Status:         w.Status,
		MemberType:     w.MemberType,
		VotingStatus:   w.VotingStatus,
		Organization:   w.Organization,
		JobTitle:       w.JobTitle,
		Role:           w.Role,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}
	if w.MemberID != 0 {
		m.MemberID = &w.MemberID
	} else if w.ID != "" {
		if id, err := strconv.ParseInt(w.ID, 10, 64); err == nil {
			m.MemberID = &id
		}
	}
	return m
}

func fromWireArtifactUser(w *artifactUserWire) *model.ArtifactUser {
	if w == nil {
		return nil
	}
	return &model.ArtifactUser{
		ID:             w.ID,
		Username:       w.Username,
		Name:           w.Name,
		Email:          w.Email,
		ProfilePicture: w.ProfilePicture,
	}
}

// toWireArtifactUser returns the ITX form of a user reference, or nil when there is no user.
func toWireArtifactUser(u *model.ArtifactUser) *artifactUserWire {
	if u == nil {
		return nil
	}
	return &artifactUserWire{
		ID:             u.ID,
		Username:       u.Username,
		Name:           u.Name,
		Email:          u.Email,
		ProfilePicture: u.ProfilePicture,
	}
}

func fromWireArtifact(w *artifactWire) *model.GroupsIOArtifact {
	if w == nil {
		return nil
	}
	createdAt, _ := converter.ParseRFC3339(w.CreatedAt)
	updatedAt, _ := converter.ParseRFC3339(w.UpdatedAt)
	a := &model.GroupsIOArtifact{
		ArtifactID:          w.ArtifactID,
		GroupID:             w.GroupID,
		ProjectUID:          w.ProjectID,
		CommitteeUID:        w.CommitteeID,
		Type:                w.Type,
		MediaType:           w.MediaType,
		Name:                w.Name,
		Filename:            w.Filename,
		LinkURL:             w.LinkURL,
		DownloadURL:         w.DownloadURL,
		S3Key:               w.S3Key,
		FileUploaded:        w.FileUploaded,
		FileUploadStatus:    w.FileUploadStatus,
		MessageIDs:          w.MessageIDs,
		LastPostedMessageID: w.LastPostedMessageID,
		Description:         w.Description,
		CreatedBy:           fromWireArtifactUser(w.CreatedBy),
		LastModifiedBy:      fromWireArtifactUser(w.LastModifiedBy),
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	}
	if t, err := converter.ParseRFC3339(w.FileUploadedAt); err == nil && !t.IsZero() {
		a.FileUploadedAt = &t
	}
	if t, err := converter.ParseRFC3339(w.LastPostedAt); err == nil && !t.IsZero() {
		a.LastPostedAt = &t
	}
	return a
}

func toWireMemberRequest(m *model.GrpsIOMember) *memberRequestWire {
	return &memberRequestWire{
		Email:        m.Email,
		Name:         m.GroupsFullName,
		DeliveryMode: m.DeliveryMode,
		MemberType:   m.MemberType,
		ModStatus:    m.ModStatus,
		Organization: m.Organization,
		JobTitle:     m.JobTitle,
	}
}
