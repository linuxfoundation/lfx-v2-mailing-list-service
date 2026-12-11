// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package port

import (
	"context"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
)

// GroupsIOArtifactWriter defines the application-level interface for GroupsIO artifact write operations.
// Neither operation changes anything in Groups.io: they change how LFX shows the artifact.
type GroupsIOArtifactWriter interface {
	// UpdateArtifactName sets the display name of an artifact and returns the updated artifact.
	// modifiedBy is the caller, recorded as the last modifier when it is known.
	UpdateArtifactName(ctx context.Context, subgroupID string, artifactID string, name string, modifiedBy *model.ArtifactUser) (*model.GroupsIOArtifact, error)

	// DeleteArtifact soft deletes an artifact. deletedBy is the caller, recorded when it is known.
	// Deleting an artifact that is already deleted succeeds.
	DeleteArtifact(ctx context.Context, subgroupID string, artifactID string, deletedBy *model.ArtifactUser) error
}
