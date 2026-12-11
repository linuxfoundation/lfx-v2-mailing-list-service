// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package model

import (
	"fmt"
	"time"
)

// ArtifactUser represents a user reference on an artifact (creator or last modifier).
type ArtifactUser struct {
	ID             string `json:"id,omitempty"`
	Username       string `json:"username,omitempty"`
	Name           string `json:"name,omitempty"`
	Email          string `json:"email,omitempty"`
	ProfilePicture string `json:"profile_picture,omitempty"`
}

// GroupsIOArtifact represents a GroupsIO subgroup artifact.
//
// Name is a display name set in LFX; Filename and LinkURL mirror Groups.io and are never edited.
// DeletedAt and DeletedBy are set when the artifact is soft deleted in LFX: it stays indexed (tagged
// DeletedTag) so the record and its history are kept, and consumers must skip it.
type GroupsIOArtifact struct {
	ArtifactID          string        `json:"artifact_id"`
	GroupID             uint64        `json:"group_id"`
	ProjectUID          string        `json:"project_uid,omitempty"`
	CommitteeUID        string        `json:"committee_uid,omitempty"`
	Type                string        `json:"type,omitempty"`
	MediaType           string        `json:"media_type,omitempty"`
	Name                string        `json:"name,omitempty"`
	Filename            string        `json:"filename,omitempty"`
	LinkURL             string        `json:"link_url,omitempty"`
	DownloadURL         string        `json:"download_url,omitempty"`
	S3Key               string        `json:"s3_key,omitempty"`
	FileUploaded        *bool         `json:"file_uploaded,omitempty"`
	FileUploadStatus    string        `json:"file_upload_status,omitempty"`
	FileUploadedAt      *time.Time    `json:"file_uploaded_at,omitempty"`
	MessageIDs          []uint64      `json:"message_ids,omitempty"`
	LastPostedAt        *time.Time    `json:"last_posted_at,omitempty"`
	LastPostedMessageID *uint64       `json:"last_posted_message_id,omitempty"`
	Description         string        `json:"description,omitempty"`
	CreatedBy           *ArtifactUser `json:"created_by,omitempty"`
	LastModifiedBy      *ArtifactUser `json:"last_modified_by,omitempty"`
	DeletedAt           *time.Time    `json:"deleted_at,omitempty"`
	DeletedBy           *ArtifactUser `json:"deleted_by,omitempty"`
	CreatedAt           time.Time     `json:"created_at"`
	UpdatedAt           time.Time     `json:"updated_at"`
}

// ParentRefs returns the parent resource references for indexing (project, committee, group).
func (a *GroupsIOArtifact) ParentRefs() []string {
	if a == nil {
		return nil
	}
	var refs []string
	if a.ProjectUID != "" {
		refs = append(refs, fmt.Sprintf("project:%s", a.ProjectUID))
	}
	if a.CommitteeUID != "" {
		refs = append(refs, fmt.Sprintf("committee:%s", a.CommitteeUID))
	}
	if a.GroupID != 0 {
		refs = append(refs, fmt.Sprintf("groupsio_mailing_list:%d", a.GroupID))
	}
	return refs
}

// DeletedTag is the tag a soft deleted artifact carries. Live artifacts have no deletion tag, so a
// query counts the deleted ones with it and subtracts them from the total.
const DeletedTag = "deleted:true"

// DisplayName returns the name to show for the artifact: the name set in LFX, otherwise the filename,
// otherwise the link URL.
func (a *GroupsIOArtifact) DisplayName() string {
	if a == nil {
		return ""
	}
	if a.Name != "" {
		return a.Name
	}
	if a.Filename != "" {
		return a.Filename
	}
	return a.LinkURL
}

// NameAndAliases returns display names for search: the name set in LFX first, then the filename and
// link URL, so a renamed artifact can still be found by its original name.
func (a *GroupsIOArtifact) NameAndAliases() []string {
	if a == nil {
		return nil
	}
	var names []string
	for _, n := range []string{a.Name, a.Filename, a.LinkURL} {
		if n != "" {
			names = append(names, n)
		}
	}
	return names
}

// SortName returns the primary sort name for the artifact (its display name).
func (a *GroupsIOArtifact) SortName() string {
	return a.DisplayName()
}

// Fulltext returns a concatenated string for full-text search.
func (a *GroupsIOArtifact) Fulltext() string {
	if a == nil {
		return ""
	}
	name := a.DisplayName()
	if a.Description == "" {
		return name
	}
	if name == "" {
		return a.Description
	}
	return name + " " + a.Description
}

// Tags generates a consistent set of tags for the artifact.
func (a *GroupsIOArtifact) Tags() []string {
	if a == nil {
		return nil
	}
	var tags []string
	if a.ArtifactID != "" {
		tags = append(tags, a.ArtifactID)
		tags = append(tags, fmt.Sprintf("group_artifact_id:%s", a.ArtifactID))
	}
	if a.GroupID != 0 {
		tags = append(tags, fmt.Sprintf("group_id:%d", a.GroupID))
	}
	if a.ProjectUID != "" {
		tags = append(tags, fmt.Sprintf("project_uid:%s", a.ProjectUID))
	}
	if a.CommitteeUID != "" {
		tags = append(tags, fmt.Sprintf("committee_uid:%s", a.CommitteeUID))
	}
	if a.DeletedAt != nil {
		tags = append(tags, DeletedTag)
	}
	return tags
}
