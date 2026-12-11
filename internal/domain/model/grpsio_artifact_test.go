// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGroupsIOArtifactDisplayName(t *testing.T) {
	tests := []struct {
		name     string
		artifact *GroupsIOArtifact
		want     string
	}{
		{"the name set in LFX wins", &GroupsIOArtifact{Name: "Agenda", Filename: "minutes.pdf", LinkURL: "https://example.org"}, "Agenda"},
		{"filename when there is no name", &GroupsIOArtifact{Filename: "minutes.pdf", LinkURL: "https://example.org"}, "minutes.pdf"},
		{"link URL when there is no name or filename", &GroupsIOArtifact{LinkURL: "https://example.org"}, "https://example.org"},
		{"empty when nothing is set", &GroupsIOArtifact{}, ""},
		{"nil artifact", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.artifact.DisplayName())
			assert.Equal(t, tt.want, tt.artifact.SortName())
		})
	}
}

func TestGroupsIOArtifactNameAndAliases(t *testing.T) {
	assert.Equal(t, []string{"Agenda", "minutes.pdf", "https://example.org"},
		(&GroupsIOArtifact{Name: "Agenda", Filename: "minutes.pdf", LinkURL: "https://example.org"}).NameAndAliases(),
		"a renamed artifact stays searchable by its original name")
	assert.Equal(t, []string{"minutes.pdf"}, (&GroupsIOArtifact{Filename: "minutes.pdf"}).NameAndAliases())
	assert.Nil(t, (&GroupsIOArtifact{}).NameAndAliases())
	assert.Nil(t, (*GroupsIOArtifact)(nil).NameAndAliases())
}

func TestGroupsIOArtifactFulltext(t *testing.T) {
	assert.Equal(t, "Agenda notes", (&GroupsIOArtifact{Name: "Agenda", Filename: "minutes.pdf", Description: "notes"}).Fulltext())
	assert.Equal(t, "minutes.pdf", (&GroupsIOArtifact{Filename: "minutes.pdf"}).Fulltext())
	assert.Equal(t, "notes", (&GroupsIOArtifact{Description: "notes"}).Fulltext())
	assert.Empty(t, (*GroupsIOArtifact)(nil).Fulltext())
}

func TestGroupsIOArtifactTags(t *testing.T) {
	deletedAt := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	live := (&GroupsIOArtifact{ArtifactID: "art-1", GroupID: 42, ProjectUID: "p1", CommitteeUID: "c1"}).Tags()
	assert.ElementsMatch(t, []string{"art-1", "group_artifact_id:art-1", "group_id:42", "project_uid:p1", "committee_uid:c1"}, live)
	assert.NotContains(t, live, DeletedTag, "a live artifact carries no deletion tag")

	deleted := (&GroupsIOArtifact{ArtifactID: "art-1", GroupID: 42, ProjectUID: "p1", CommitteeUID: "c1", DeletedAt: &deletedAt}).Tags()
	assert.Contains(t, deleted, "deleted:true")
	assert.Contains(t, deleted, "committee_uid:c1", "a deleted artifact keeps its other tags so it is still found by them")
	assert.Equal(t, "deleted:true", DeletedTag)
}
