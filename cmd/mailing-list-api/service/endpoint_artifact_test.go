// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"testing"

	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeArtifactWriter is a test double for port.GroupsIOArtifactWriter that records what it was asked.
type fakeArtifactWriter struct {
	artifact *model.GroupsIOArtifact
	err      error

	subgroupID, artifactID, name string
	caller                       *model.ArtifactUser
	calls                        int
}

func (f *fakeArtifactWriter) UpdateArtifactName(_ context.Context, subgroupID, artifactID, name string, modifiedBy *model.ArtifactUser) (*model.GroupsIOArtifact, error) {
	f.calls++
	f.subgroupID, f.artifactID, f.name, f.caller = subgroupID, artifactID, name, modifiedBy
	return f.artifact, f.err
}

func (f *fakeArtifactWriter) DeleteArtifact(_ context.Context, subgroupID, artifactID string, deletedBy *model.ArtifactUser) error {
	f.calls++
	f.subgroupID, f.artifactID, f.caller = subgroupID, artifactID, deletedBy
	return f.err
}

func callerContext() context.Context {
	ctx := context.WithValue(context.Background(), constants.PrincipalContextID, "writer1")
	return context.WithValue(ctx, constants.EmailContextID, "writer1@example.org")
}

func TestUpdateGroupsioArtifact(t *testing.T) {
	t.Run("renames the artifact as the caller and returns it", func(t *testing.T) {
		writer := &fakeArtifactWriter{artifact: &model.GroupsIOArtifact{ArtifactID: "art-1", GroupID: 12, Name: "Agenda", Filename: "minutes.pdf"}}
		api := &mailingListAPI{artifactWriter: writer}

		got, err := api.UpdateGroupsioArtifact(callerContext(), &mailinglist.UpdateGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: "art-1", Name: "Agenda"})

		require.NoError(t, err)
		assert.Equal(t, "12", writer.subgroupID)
		assert.Equal(t, "art-1", writer.artifactID)
		assert.Equal(t, "Agenda", writer.name)
		assert.Equal(t, &model.ArtifactUser{Username: "writer1", Email: "writer1@example.org"}, writer.caller)
		require.NotNil(t, got.Name)
		assert.Equal(t, "Agenda", *got.Name)
		require.NotNil(t, got.Filename)
		assert.Equal(t, "minutes.pdf", *got.Filename)
	})

	t.Run("a missing artifact is a NotFoundError", func(t *testing.T) {
		api := &mailingListAPI{artifactWriter: &fakeArtifactWriter{err: errs.NewNotFound("artifact not found")}}

		_, err := api.UpdateGroupsioArtifact(callerContext(), &mailinglist.UpdateGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: "art-1", Name: "Agenda"})

		var notFound *mailinglist.NotFoundError
		require.ErrorAs(t, err, &notFound)
	})

	t.Run("an invalid name is a BadRequestError", func(t *testing.T) {
		api := &mailingListAPI{artifactWriter: &fakeArtifactWriter{err: errs.NewValidation("name must not be blank")}}

		_, err := api.UpdateGroupsioArtifact(callerContext(), &mailinglist.UpdateGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: "art-1", Name: " "})

		var badRequest *mailinglist.BadRequestError
		require.ErrorAs(t, err, &badRequest)
	})
}

func TestDeleteGroupsioArtifact(t *testing.T) {
	t.Run("deletes the artifact as the caller", func(t *testing.T) {
		writer := &fakeArtifactWriter{}
		api := &mailingListAPI{artifactWriter: writer}

		err := api.DeleteGroupsioArtifact(callerContext(), &mailinglist.DeleteGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: "art-1"})

		require.NoError(t, err)
		assert.Equal(t, 1, writer.calls)
		assert.Equal(t, "12", writer.subgroupID)
		assert.Equal(t, "art-1", writer.artifactID)
		assert.Equal(t, &model.ArtifactUser{Username: "writer1", Email: "writer1@example.org"}, writer.caller)
	})

	t.Run("a missing artifact is a NotFoundError", func(t *testing.T) {
		api := &mailingListAPI{artifactWriter: &fakeArtifactWriter{err: errs.NewNotFound("artifact not found")}}

		err := api.DeleteGroupsioArtifact(callerContext(), &mailinglist.DeleteGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: "art-1"})

		var notFound *mailinglist.NotFoundError
		require.ErrorAs(t, err, &notFound)
	})

	t.Run("an invalid id is a BadRequestError", func(t *testing.T) {
		api := &mailingListAPI{artifactWriter: &fakeArtifactWriter{err: errs.NewValidation("invalid artifact id")}}

		err := api.DeleteGroupsioArtifact(callerContext(), &mailinglist.DeleteGroupsioArtifactPayload{SubgroupID: "12", ArtifactID: ".."})

		var badRequest *mailinglist.BadRequestError
		require.ErrorAs(t, err, &badRequest)
	})
}

func TestCallerAsArtifactUser(t *testing.T) {
	assert.Equal(t, &model.ArtifactUser{Username: "writer1", Email: "writer1@example.org"}, callerAsArtifactUser(callerContext()))

	onlyPrincipal := context.WithValue(context.Background(), constants.PrincipalContextID, "writer1")
	assert.Equal(t, &model.ArtifactUser{Username: "writer1"}, callerAsArtifactUser(onlyPrincipal))

	assert.Nil(t, callerAsArtifactUser(context.Background()), "an unknown caller is not recorded")
	assert.Nil(t, callerAsArtifactUser(context.WithValue(context.Background(), constants.PrincipalContextID, "")))
	assert.Nil(t, callerAsArtifactUser(context.WithValue(context.Background(), constants.PrincipalContextID, 42)), "a non-string principal is ignored")
}
