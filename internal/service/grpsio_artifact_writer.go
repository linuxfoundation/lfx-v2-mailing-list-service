// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
)

// GroupsIOArtifactWriterOrchestrator implements port.GroupsIOArtifactWriter by wrapping an inner
// GroupsIOArtifactWriter. Artifact and subgroup IDs are native ITX identifiers (UUID and numeric
// group ID respectively), so no v1/v2 ID translation is needed.
type GroupsIOArtifactWriterOrchestrator struct {
	writer port.GroupsIOArtifactWriter
}

// ArtifactWriterOrchestratorOption configures a GroupsIOArtifactWriterOrchestrator.
type ArtifactWriterOrchestratorOption func(*GroupsIOArtifactWriterOrchestrator)

// WithArtifactWriter sets the underlying writer (e.g. the ITX proxy client).
func WithArtifactWriter(w port.GroupsIOArtifactWriter) ArtifactWriterOrchestratorOption {
	return func(o *GroupsIOArtifactWriterOrchestrator) {
		o.writer = w
	}
}

// UpdateArtifactName sets the display name of an artifact.
func (o *GroupsIOArtifactWriterOrchestrator) UpdateArtifactName(ctx context.Context, subgroupID string, artifactID string, name string, modifiedBy *model.ArtifactUser) (*model.GroupsIOArtifact, error) {
	return o.writer.UpdateArtifactName(ctx, subgroupID, artifactID, name, modifiedBy)
}

// DeleteArtifact soft deletes an artifact.
func (o *GroupsIOArtifactWriterOrchestrator) DeleteArtifact(ctx context.Context, subgroupID string, artifactID string, deletedBy *model.ArtifactUser) error {
	return o.writer.DeleteArtifact(ctx, subgroupID, artifactID, deletedBy)
}

// NewGroupsIOArtifactWriterOrchestrator creates a new artifact writer orchestrator with the given options.
func NewGroupsIOArtifactWriterOrchestrator(opts ...ArtifactWriterOrchestratorOption) port.GroupsIOArtifactWriter {
	o := &GroupsIOArtifactWriterOrchestrator{}
	for _, opt := range opts {
		opt(o)
	}
	return o
}
