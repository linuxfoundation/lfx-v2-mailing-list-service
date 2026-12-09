// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingArtifactWriter is a test double for port.GroupsIOArtifactWriter.
type recordingArtifactWriter struct {
	artifact *model.GroupsIOArtifact
	err      error

	subgroupID, artifactID, name string
	user                         *model.ArtifactUser
}

func (r *recordingArtifactWriter) UpdateArtifactName(_ context.Context, subgroupID, artifactID, name string, modifiedBy *model.ArtifactUser) (*model.GroupsIOArtifact, error) {
	r.subgroupID, r.artifactID, r.name, r.user = subgroupID, artifactID, name, modifiedBy
	return r.artifact, r.err
}

func (r *recordingArtifactWriter) DeleteArtifact(_ context.Context, subgroupID, artifactID string, deletedBy *model.ArtifactUser) error {
	r.subgroupID, r.artifactID, r.user = subgroupID, artifactID, deletedBy
	return r.err
}

func TestGroupsIOArtifactWriterOrchestratorForwardsUnchanged(t *testing.T) {
	ctx := context.Background()
	user := &model.ArtifactUser{Username: "writer"}
	want := &model.GroupsIOArtifact{ArtifactID: "art-1", Name: "Agenda"}

	t.Run("rename", func(t *testing.T) {
		inner := &recordingArtifactWriter{artifact: want}
		o := NewGroupsIOArtifactWriterOrchestrator(WithArtifactWriter(inner))

		got, err := o.UpdateArtifactName(ctx, "12", "art-1", "Agenda", user)

		require.NoError(t, err)
		assert.Same(t, want, got)
		assert.Equal(t, "12", inner.subgroupID)
		assert.Equal(t, "art-1", inner.artifactID)
		assert.Equal(t, "Agenda", inner.name)
		assert.Same(t, user, inner.user)
	})

	t.Run("delete", func(t *testing.T) {
		inner := &recordingArtifactWriter{}
		o := NewGroupsIOArtifactWriterOrchestrator(WithArtifactWriter(inner))

		require.NoError(t, o.DeleteArtifact(ctx, "12", "art-1", user))

		assert.Equal(t, "12", inner.subgroupID)
		assert.Equal(t, "art-1", inner.artifactID)
		assert.Same(t, user, inner.user)
	})

	t.Run("errors from the writer are returned", func(t *testing.T) {
		boom := errors.New("boom")
		o := NewGroupsIOArtifactWriterOrchestrator(WithArtifactWriter(&recordingArtifactWriter{err: boom}))

		_, err := o.UpdateArtifactName(ctx, "12", "art-1", "Agenda", nil)
		assert.ErrorIs(t, err, boom)
		assert.ErrorIs(t, o.DeleteArtifact(ctx, "12", "art-1", nil), boom)
	})
}
