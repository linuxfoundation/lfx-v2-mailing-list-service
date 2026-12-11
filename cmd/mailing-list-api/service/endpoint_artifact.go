// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"

	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
)

// ---- GroupsIO Artifact endpoints ----

func (s *mailingListAPI) GetGroupsioArtifact(ctx context.Context, p *mailinglist.GetGroupsioArtifactPayload) (*mailinglist.GroupsioArtifact, error) {
	artifact, err := s.artifactReader.GetArtifact(ctx, p.SubgroupID, p.ArtifactID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertArtifact(artifact), nil
}

func (s *mailingListAPI) GetGroupsioArtifactDownload(ctx context.Context, p *mailinglist.GetGroupsioArtifactDownloadPayload) (*mailinglist.GroupsioArtifactDownload, error) {
	url, err := s.artifactReader.GetArtifactDownloadURL(ctx, p.SubgroupID, p.ArtifactID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GroupsioArtifactDownload{URL: url}, nil
}

// UpdateGroupsioArtifact sets the display name of an artifact. The writer check on the mailing list is
// enforced by the gateway; ITX confirms the artifact belongs to the mailing list in the path.
func (s *mailingListAPI) UpdateGroupsioArtifact(ctx context.Context, p *mailinglist.UpdateGroupsioArtifactPayload) (*mailinglist.GroupsioArtifact, error) {
	artifact, err := s.artifactWriter.UpdateArtifactName(ctx, p.SubgroupID, p.ArtifactID, p.Name, callerAsArtifactUser(ctx))
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertArtifact(artifact), nil
}

// DeleteGroupsioArtifact soft deletes an artifact. The writer check on the mailing list is enforced by
// the gateway; ITX confirms the artifact belongs to the mailing list in the path.
func (s *mailingListAPI) DeleteGroupsioArtifact(ctx context.Context, p *mailinglist.DeleteGroupsioArtifactPayload) error {
	return mapDomainError(s.artifactWriter.DeleteArtifact(ctx, p.SubgroupID, p.ArtifactID, callerAsArtifactUser(ctx)))
}

// callerAsArtifactUser returns the authenticated caller as the user reference ITX records on an
// artifact change, or nil when the caller is unknown.
func callerAsArtifactUser(ctx context.Context) *model.ArtifactUser {
	username, _ := ctx.Value(constants.PrincipalContextID).(string)
	email, _ := ctx.Value(constants.EmailContextID).(string)
	if username == "" && email == "" {
		return nil
	}
	return &model.ArtifactUser{Username: username, Email: email}
}
