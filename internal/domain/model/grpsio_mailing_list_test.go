// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupsIOMailingList_Tags(t *testing.T) {
	tests := []struct {
		name         string
		mailingList  *GroupsIOMailingList
		expectedTags []string
	}{
		{
			name:         "nil mailing list",
			mailingList:  nil,
			expectedTags: nil,
		},
		{
			name:        "empty mailing list - only public tag",
			mailingList: &GroupsIOMailingList{},
			expectedTags: []string{
				"public:false",
			},
		},
		{
			name: "public mailing list",
			mailingList: &GroupsIOMailingList{
				Public: true,
			},
			expectedTags: []string{
				"public:true",
			},
		},
		{
			name: "complete mailing list - no committees",
			mailingList: &GroupsIOMailingList{
				UID:            "ml-123",
				ProjectUID:     "project-456",
				ServiceUID:     "service-789",
				GroupName:      "test-group",
				Type:           TypeDiscussionOpen,
				Public:         true,
				AudienceAccess: "public",
			},
			expectedTags: []string{
				"project_uid:project-456",
				"service_uid:service-789",
				"type:discussion_open",
				"public:true",
				"audience_access:public",
				"groupsio_mailing_list_uid:ml-123",
				"group_name:test-group",
			},
		},
		{
			name: "mailing list with single committee - no voting statuses",
			mailingList: &GroupsIOMailingList{
				UID:    "ml-111",
				Public: false,
				Committees: []Committee{
					{UID: "committee-aaa"},
				},
			},
			expectedTags: []string{
				"public:false",
				"committee_uid:committee-aaa",
				"groupsio_mailing_list_uid:ml-111",
			},
		},
		{
			name: "mailing list with single committee - with voting statuses",
			mailingList: &GroupsIOMailingList{
				UID:    "ml-222",
				Public: true,
				Committees: []Committee{
					{
						UID:                   "committee-bbb",
						AllowedVotingStatuses: []string{"Voting Rep", "Alternate Voting Rep"},
					},
				},
			},
			expectedTags: []string{
				"public:true",
				"committee_uid:committee-bbb",
				"committee_voting_status:Voting Rep",
				"committee_voting_status:Alternate Voting Rep",
				"groupsio_mailing_list_uid:ml-222",
			},
		},
		{
			name: "mailing list with multiple committees",
			mailingList: &GroupsIOMailingList{
				UID:    "ml-333",
				Public: false,
				Committees: []Committee{
					{
						UID:                   "committee-ccc",
						AllowedVotingStatuses: []string{"Voting Rep"},
					},
					{
						UID:                   "committee-ddd",
						AllowedVotingStatuses: []string{"Observer"},
					},
				},
			},
			expectedTags: []string{
				"public:false",
				"committee_uid:committee-ccc",
				"committee_voting_status:Voting Rep",
				"committee_uid:committee-ddd",
				"committee_voting_status:Observer",
				"groupsio_mailing_list_uid:ml-333",
			},
		},
		{
			name: "committee with empty UID - skips committee_uid tag but keeps voting statuses",
			mailingList: &GroupsIOMailingList{
				Public: false,
				Committees: []Committee{
					{
						UID:                   "",
						AllowedVotingStatuses: []string{"Voting Rep"},
					},
				},
			},
			expectedTags: []string{
				"public:false",
				"committee_voting_status:Voting Rep",
			},
		},
		{
			name: "mailing list with only project UID",
			mailingList: &GroupsIOMailingList{
				ProjectUID: "project-only",
			},
			expectedTags: []string{
				"project_uid:project-only",
				"public:false",
			},
		},
		{
			name: "mailing list with only service UID",
			mailingList: &GroupsIOMailingList{
				ServiceUID: "service-only",
			},
			expectedTags: []string{
				"service_uid:service-only",
				"public:false",
			},
		},
		{
			name: "mailing list with only type",
			mailingList: &GroupsIOMailingList{
				Type: "announcement",
			},
			expectedTags: []string{
				"type:announcement",
				"public:false",
			},
		},
		{
			name: "mailing list with only audience access",
			mailingList: &GroupsIOMailingList{
				AudienceAccess: "invite_only",
			},
			expectedTags: []string{
				"public:false",
				"audience_access:invite_only",
			},
		},
		{
			name: "mailing list with only group name",
			mailingList: &GroupsIOMailingList{
				GroupName: "my-group",
			},
			expectedTags: []string{
				"public:false",
				"group_name:my-group",
			},
		},
		{
			name: "tag order - project before service before type before public",
			mailingList: &GroupsIOMailingList{
				ProjectUID: "proj-1",
				ServiceUID: "svc-1",
				Type:       TypeDiscussionModerated,
				Public:     true,
			},
			expectedTags: []string{
				"project_uid:proj-1",
				"service_uid:svc-1",
				"type:discussion_moderated",
				"public:true",
			},
		},
		{
			name: "mailing list with single committee - with role filters",
			mailingList: &GroupsIOMailingList{
				UID:    "ml-444",
				Public: true,
				Committees: []Committee{
					{
						UID:                  "committee-eee",
						CommitteeRoleFilters: []string{"Chair", "Vice Chair"},
					},
				},
			},
			expectedTags: []string{
				"public:true",
				"committee_uid:committee-eee",
				"committee_role_filter:Chair",
				"committee_role_filter:Vice Chair",
				"groupsio_mailing_list_uid:ml-444",
			},
		},
		{
			name: "mailing list with single committee - both voting status and role filters",
			mailingList: &GroupsIOMailingList{
				UID:    "ml-555",
				Public: true,
				Committees: []Committee{
					{
						UID:                   "committee-fff",
						AllowedVotingStatuses: []string{"Voting Rep"},
						CommitteeRoleFilters:  []string{"Chair"},
					},
				},
			},
			expectedTags: []string{
				"public:true",
				"committee_uid:committee-fff",
				"committee_voting_status:Voting Rep",
				"committee_role_filter:Chair",
				"groupsio_mailing_list_uid:ml-555",
			},
		},
		{
			name: "tag order - committees appear after audience_access and before uid",
			mailingList: &GroupsIOMailingList{
				UID:            "ml-order",
				AudienceAccess: "approval_required",
				Public:         false,
				Committees: []Committee{
					{UID: "committee-order"},
				},
			},
			expectedTags: []string{
				"public:false",
				"audience_access:approval_required",
				"committee_uid:committee-order",
				"groupsio_mailing_list_uid:ml-order",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := tt.mailingList.Tags()
			assert.Equal(t, tt.expectedTags, tags)
		})
	}
}

func TestGroupsIOMailingListSettings_Tags(t *testing.T) {
	tests := []struct {
		name         string
		settings     *GroupsIOMailingListSettings
		expectedTags []string
	}{
		{
			name:         "nil settings",
			settings:     nil,
			expectedTags: nil,
		},
		{
			name:         "empty UID",
			settings:     &GroupsIOMailingListSettings{},
			expectedTags: nil,
		},
		{
			name: "with UID",
			settings: &GroupsIOMailingListSettings{
				UID: "ml-settings-123",
			},
			expectedTags: []string{
				"ml-settings-123",
				"mailing_list_uid:ml-settings-123",
			},
		},
		{
			name: "UID produces bare uid tag and prefixed tag",
			settings: &GroupsIOMailingListSettings{
				UID: "settings-uid-456",
			},
			expectedTags: []string{
				"settings-uid-456",
				"mailing_list_uid:settings-uid-456",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := tt.settings.Tags()
			assert.Equal(t, tt.expectedTags, tags)
		})
	}
}

func BenchmarkGroupsIOMailingList_Tags(b *testing.B) {
	ml := &GroupsIOMailingList{
		UID:            "ml-" + uuid.New().String(),
		ProjectUID:     "project-" + uuid.New().String(),
		ServiceUID:     "service-" + uuid.New().String(),
		GroupName:      "benchmark-group",
		Type:           "discussion_open",
		Public:         true,
		AudienceAccess: "public",
		Committees: []Committee{
			{
				UID:                   "committee-" + uuid.New().String(),
				AllowedVotingStatuses: []string{"Voting Rep", "Alternate Voting Rep"},
			},
		},
	}

	for b.Loop() {
		_ = ml.Tags()
	}
}

func BenchmarkGroupsIOMailingListSettings_Tags(b *testing.B) {
	settings := &GroupsIOMailingListSettings{
		UID: "ml-settings-" + uuid.New().String(),
	}

	for b.Loop() {
		_ = settings.Tags()
	}
}

// TestGroupsIOMailingList_SystemUpdatedAt_Serialization verifies the omitempty
// behaviour of the SystemUpdatedAt pointer field introduced to fix zero-time
// serialization. A nil pointer must be omitted entirely; a non-nil value must
// round-trip as an RFC3339 timestamp.
func TestGroupsIOMailingList_SystemUpdatedAt_Serialization(t *testing.T) {
	t.Run("nil omits field", func(t *testing.T) {
		ml := &GroupsIOMailingList{SystemUpdatedAt: nil}
		data, err := json.Marshal(ml)
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(data, &m))
		_, present := m["system_updated_at"]
		assert.False(t, present, "system_updated_at must be absent when SystemUpdatedAt is nil")
	})

	t.Run("non-nil serializes as RFC3339", func(t *testing.T) {
		ts := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
		ml := &GroupsIOMailingList{SystemUpdatedAt: &ts}
		data, err := json.Marshal(ml)
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(data, &m))
		val, present := m["system_updated_at"]
		assert.True(t, present, "system_updated_at must be present when SystemUpdatedAt is non-nil")
		assert.Equal(t, "2026-01-15T12:00:00Z", val)
	})
}

// createValidTestMailingList returns a fully populated GroupsIOMailingList for use in tests
// across the model package.
func createValidTestMailingList() *GroupsIOMailingList {
	return &GroupsIOMailingList{
		UID:            "ml-" + uuid.New().String(),
		ProjectUID:     "project-" + uuid.New().String(),
		ServiceUID:     "service-" + uuid.New().String(),
		GroupName:      "test-group",
		Type:           TypeDiscussionOpen,
		Public:         true,
		AudienceAccess: "public",
		Description:    "A valid test mailing list",
		Title:          "Test Mailing List",
		Committees: []Committee{
			{
				UID:                   "committee-" + uuid.New().String(),
				AllowedVotingStatuses: []string{"Voting Rep"},
			},
		},
	}
}

func TestNormalizeAudienceAccess(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"uppercase PUBLIC", "PUBLIC", AudienceAccessPublic},
		{"mixed-case Invite_Only", "Invite_Only", AudienceAccessInviteOnly},
		{"uppercase APPROVAL_REQUIRED", "APPROVAL_REQUIRED", AudienceAccessApprovalRequired},
		{"mixed-case Private", "Private", AudienceAccessPrivate},
		{"padded invite_only", "  invite_only ", AudienceAccessInviteOnly},
		{"custom", "custom", "custom"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, NormalizeAudienceAccess(tt.input))
		})
	}
}

func TestAudienceAccessFromITXVisibility(t *testing.T) {
	tests := []struct {
		name       string
		visibility string
		want       string
	}{
		{"private reads back as approval_required", "private", AudienceAccessApprovalRequired},
		{"uppercase PRIVATE reads back as approval_required", "PRIVATE", AudienceAccessApprovalRequired},
		{"padded private reads back as approval_required", " private ", AudienceAccessApprovalRequired},
		{"public unchanged", "public", "public"},
		{"mixed-case Public lowercased", "Public", "public"},
		{"uppercase PUBLIC lowercased", "PUBLIC", "public"},
		{"custom unchanged", "custom", "custom"},
		{"uppercase CUSTOM lowercased", "CUSTOM", "custom"},
		{"empty unchanged", "", ""},
		{"invite_only unchanged", "invite_only", "invite_only"},
		{"mixed-case Invite_Only lowercased", "Invite_Only", "invite_only"},
		{"approval_required unchanged", "approval_required", "approval_required"},
		{"uppercase APPROVAL_REQUIRED lowercased", "APPROVAL_REQUIRED", "approval_required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, AudienceAccessFromITXVisibility(tt.visibility))
		})
	}
}
