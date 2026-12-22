// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"testing"

	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/require"
)

// fakeSyncDiffComputer is a test double for port.SyncDiffComputer that captures its call
// arguments and returns canned results.
type fakeSyncDiffComputer struct {
	startJobID        string
	startErr          error
	startCalledWith   string
	startDirectionArg string

	status             *model.SyncDiffJobStatus
	statusErr          error
	statusJobIDArg     string
	statusDirectionArg string
}

func (f *fakeSyncDiffComputer) ComputeSyncDiff(_ context.Context, _ string, _ string) (*model.SyncDiff, error) {
	return nil, nil
}

func (f *fakeSyncDiffComputer) StartSyncDiff(_ context.Context, mailingListID string, directionOverride string) (string, error) {
	f.startCalledWith = mailingListID
	f.startDirectionArg = directionOverride
	return f.startJobID, f.startErr
}

func (f *fakeSyncDiffComputer) GetSyncDiffStatus(_ context.Context, _, jobID string, directionOverride string) (*model.SyncDiffJobStatus, error) {
	f.statusJobIDArg = jobID
	f.statusDirectionArg = directionOverride
	return f.status, f.statusErr
}

// fakeSyncApplier is a test double for port.SyncApplier that captures its call arguments and
// returns canned results.
type fakeSyncApplier struct {
	startJobID        string
	startErr          error
	startAddsArg      []model.SyncDiffAdd
	startRemovesArg   []model.SyncDiffRemove
	startDirectionArg string

	applyResult *model.SyncApplyResult
	applyErr    error

	status         *model.SyncApplyJobStatus
	statusErr      error
	statusJobIDArg string
}

func (f *fakeSyncApplier) ApplySyncDiff(_ context.Context, _, _ string, _ []model.SyncDiffAdd, _ []model.SyncDiffRemove, directionOverride string) (*model.SyncApplyResult, error) {
	f.startDirectionArg = directionOverride
	if f.applyResult != nil || f.applyErr != nil {
		return f.applyResult, f.applyErr
	}
	return &model.SyncApplyResult{}, nil
}

func (f *fakeSyncApplier) StartSyncApply(_ context.Context, _, _ string, approvedAdds []model.SyncDiffAdd, approvedRemoves []model.SyncDiffRemove, directionOverride string) (string, error) {
	f.startAddsArg = approvedAdds
	f.startRemovesArg = approvedRemoves
	f.startDirectionArg = directionOverride
	return f.startJobID, f.startErr
}

func (f *fakeSyncApplier) GetSyncApplyStatus(_ context.Context, _, jobID string) (*model.SyncApplyJobStatus, error) {
	f.statusJobIDArg = jobID
	return f.status, f.statusErr
}

func TestApplyGroupsioMailingListSyncDiff_DirectionOverride(t *testing.T) {
	applier := &fakeSyncApplier{}
	s := &mailingListAPI{syncApplier: applier}

	payload := &mailinglist.ApplyGroupsioMailingListSyncDiffPayload{
		SubgroupID:   "ml-1",
		CommitteeUID: "c-1",
		Direction:    strp("ml_to_c"),
	}
	_, err := s.ApplyGroupsioMailingListSyncDiff(context.Background(), payload)
	require.NoError(t, err)
	require.Equal(t, "ml_to_c", applier.startDirectionArg)
}

func TestStartGroupsioMailingListSyncDiff(t *testing.T) {
	computer := &fakeSyncDiffComputer{startJobID: "job-1"}
	s := &mailingListAPI{syncDiffComputer: computer}

	got, err := s.StartGroupsioMailingListSyncDiff(context.Background(), &mailinglist.StartGroupsioMailingListSyncDiffPayload{SubgroupID: "ml-1"})
	require.NoError(t, err)
	require.Equal(t, "job-1", got.JobID)
	require.Equal(t, "ml-1", computer.startCalledWith)
}

func TestStartGroupsioMailingListSyncDiff_DirectionOverride(t *testing.T) {
	computer := &fakeSyncDiffComputer{startJobID: "job-1"}
	s := &mailingListAPI{syncDiffComputer: computer}

	_, err := s.StartGroupsioMailingListSyncDiff(context.Background(), &mailinglist.StartGroupsioMailingListSyncDiffPayload{SubgroupID: "ml-1", Direction: strp("c_to_ml")})
	require.NoError(t, err)
	require.Equal(t, "c_to_ml", computer.startDirectionArg)
}

func TestStartGroupsioMailingListSyncDiff_Error(t *testing.T) {
	computer := &fakeSyncDiffComputer{startErr: errs.NewServiceUnavailable("itx down")}
	s := &mailingListAPI{syncDiffComputer: computer}

	_, err := s.StartGroupsioMailingListSyncDiff(context.Background(), &mailinglist.StartGroupsioMailingListSyncDiffPayload{SubgroupID: "ml-1"})
	require.Error(t, err)
}

func TestGetGroupsioMailingListSyncDiffStatus(t *testing.T) {
	computer := &fakeSyncDiffComputer{status: &model.SyncDiffJobStatus{JobID: "job-1", Status: "ongoing"}}
	s := &mailingListAPI{syncDiffComputer: computer}

	got, err := s.GetGroupsioMailingListSyncDiffStatus(context.Background(), &mailinglist.GetGroupsioMailingListSyncDiffStatusPayload{SubgroupID: "ml-1", JobID: "job-1"})
	require.NoError(t, err)
	require.Equal(t, "job-1", got.JobID)
	require.Equal(t, "ongoing", got.Status)
	require.Equal(t, "job-1", computer.statusJobIDArg)
}

func TestGetGroupsioMailingListSyncDiffStatus_DirectionOverride(t *testing.T) {
	computer := &fakeSyncDiffComputer{status: &model.SyncDiffJobStatus{JobID: "job-1", Status: "ongoing"}}
	s := &mailingListAPI{syncDiffComputer: computer}

	_, err := s.GetGroupsioMailingListSyncDiffStatus(context.Background(), &mailinglist.GetGroupsioMailingListSyncDiffStatusPayload{SubgroupID: "ml-1", JobID: "job-1", Direction: strp("ml_to_c")})
	require.NoError(t, err)
	require.Equal(t, "ml_to_c", computer.statusDirectionArg)
}

func TestGetGroupsioMailingListSyncDiffStatus_Error(t *testing.T) {
	computer := &fakeSyncDiffComputer{statusErr: errs.NewConflict("relinked")}
	s := &mailingListAPI{syncDiffComputer: computer}

	_, err := s.GetGroupsioMailingListSyncDiffStatus(context.Background(), &mailinglist.GetGroupsioMailingListSyncDiffStatusPayload{SubgroupID: "ml-1", JobID: "job-1"})
	require.Error(t, err)
}

func TestStartGroupsioMailingListSyncApply(t *testing.T) {
	applier := &fakeSyncApplier{startJobID: "apply-1"}
	s := &mailingListAPI{syncApplier: applier}

	payload := &mailinglist.StartGroupsioMailingListSyncApplyPayload{
		SubgroupID:   "ml-1",
		CommitteeUID: "c-1",
		Adds: []*mailinglist.GroupsioSyncDiffAdd{
			{Email: "alice@example.com", MemberID: "cm-1", MemberType: "committee_member"},
		},
	}
	got, err := s.StartGroupsioMailingListSyncApply(context.Background(), payload)
	require.NoError(t, err)
	require.Equal(t, "apply-1", got.JobID)
	require.Len(t, applier.startAddsArg, 1)
	require.Equal(t, "alice@example.com", applier.startAddsArg[0].Email)
}

func TestStartGroupsioMailingListSyncApply_DirectionOverride(t *testing.T) {
	applier := &fakeSyncApplier{startJobID: "apply-1"}
	s := &mailingListAPI{syncApplier: applier}

	payload := &mailinglist.StartGroupsioMailingListSyncApplyPayload{
		SubgroupID:   "ml-1",
		CommitteeUID: "c-1",
		Direction:    strp("c_to_ml"),
	}
	_, err := s.StartGroupsioMailingListSyncApply(context.Background(), payload)
	require.NoError(t, err)
	require.Equal(t, "c_to_ml", applier.startDirectionArg)
}

func TestStartGroupsioMailingListSyncApply_Error(t *testing.T) {
	applier := &fakeSyncApplier{startErr: errs.NewValidation("mismatch")}
	s := &mailingListAPI{syncApplier: applier}

	_, err := s.StartGroupsioMailingListSyncApply(context.Background(), &mailinglist.StartGroupsioMailingListSyncApplyPayload{SubgroupID: "ml-1", CommitteeUID: "c-1"})
	require.Error(t, err)
}

func TestGetGroupsioMailingListSyncApplyStatus(t *testing.T) {
	applier := &fakeSyncApplier{status: &model.SyncApplyJobStatus{JobID: "apply-1", Status: "completed", AddedCount: 1}}
	s := &mailingListAPI{syncApplier: applier}

	got, err := s.GetGroupsioMailingListSyncApplyStatus(context.Background(), &mailinglist.GetGroupsioMailingListSyncApplyStatusPayload{SubgroupID: "ml-1", JobID: "apply-1"})
	require.NoError(t, err)
	require.Equal(t, "apply-1", got.JobID)
	require.Equal(t, 1, got.AddedCount)
	require.Equal(t, "apply-1", applier.statusJobIDArg)
}

func TestGetGroupsioMailingListSyncApplyStatus_Error(t *testing.T) {
	applier := &fakeSyncApplier{statusErr: errs.NewConflict("relinked")}
	s := &mailingListAPI{syncApplier: applier}

	_, err := s.GetGroupsioMailingListSyncApplyStatus(context.Background(), &mailinglist.GetGroupsioMailingListSyncApplyStatusPayload{SubgroupID: "ml-1", JobID: "apply-1"})
	require.Error(t, err)
}

// Committee UIDs the update and create handlers accept: the handlers check that a committee_uid is a UUID.
const (
	committeeOneUID = "7cad5a8d-19d0-41a4-81a6-043453daf9ee"
	committeeTwoUID = "0e2b5c1a-6d3f-4f7e-9a41-2b8c7d9e1f00"
)

// fakeMailingListWriter is a test double for port.GroupsIOMailingListWriter that
// captures the domain model it was called with.
type fakeMailingListWriter struct {
	captured *model.GroupsIOMailingList
}

func (f *fakeMailingListWriter) CreateMailingList(_ context.Context, ml *model.GroupsIOMailingList) (*model.GroupsIOMailingList, error) {
	f.captured = ml
	return ml, nil
}

func (f *fakeMailingListWriter) UpdateMailingList(_ context.Context, _ string, ml *model.GroupsIOMailingList) (*model.GroupsIOMailingList, error) {
	f.captured = ml
	return ml, nil
}

func (f *fakeMailingListWriter) DeleteMailingList(_ context.Context, _ string) error {
	return nil
}

func TestCreateGroupsioMailingListCommitteeFilters(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	payload := &mailinglist.CreateGroupsioMailingListPayload{
		CommitteeUID:         strp(committeeOneUID),
		SyncMode:             strp("auto_c_to_ml"),
		CommitteeFilters:     []string{"Voting Rep", "Alternate Voting Rep"},
		CommitteeRoleFilters: []string{"chair"},
	}

	got, err := s.CreateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.NotNil(t, writer.captured)

	require.Len(t, writer.captured.Committees, 1)
	require.Equal(t, committeeOneUID, writer.captured.Committees[0].UID)
	require.Equal(t, "auto_c_to_ml", writer.captured.Committees[0].SyncMode)
	require.Equal(t, []string{"Voting Rep", "Alternate Voting Rep"}, writer.captured.Committees[0].AllowedVotingStatuses)
	require.Equal(t, []string{"chair"}, writer.captured.Committees[0].CommitteeRoleFilters)

	require.Equal(t, []string{"Voting Rep", "Alternate Voting Rep"}, got.CommitteeFilters)
	require.Equal(t, []string{"chair"}, got.CommitteeRoleFilters)
}

func TestCreateUpdateGroupsioMailingListPassesPublic(t *testing.T) {
	tests := []struct {
		name   string
		public *bool
	}{
		{"false", new(false)},
		{"true", new(true)},
		{"omitted", nil},
	}
	for _, tt := range tests {
		t.Run("create "+tt.name, func(t *testing.T) {
			writer := &fakeMailingListWriter{}
			s := &mailingListAPI{mailingListWriter: writer}

			_, err := s.CreateGroupsioMailingList(context.Background(), &mailinglist.CreateGroupsioMailingListPayload{
				AudienceAccess: strp("public"),
				Public:         tt.public,
			})
			require.NoError(t, err)
			require.Equal(t, tt.public, writer.captured.RequestedPublic)
			require.Equal(t, "public", writer.captured.AudienceAccess)
		})
		t.Run("update "+tt.name, func(t *testing.T) {
			writer := &fakeMailingListWriter{}
			s := &mailingListAPI{mailingListWriter: writer}

			_, err := s.UpdateGroupsioMailingList(context.Background(), &mailinglist.UpdateGroupsioMailingListPayload{
				SubgroupID:     "ml-1",
				AudienceAccess: strp("public"),
				Public:         tt.public,
			})
			require.NoError(t, err)
			require.Equal(t, tt.public, writer.captured.RequestedPublic)
			require.Equal(t, "public", writer.captured.AudienceAccess)
		})
	}
}

func TestCreateGroupsioMailingListFiltersWithoutCommitteeUIDOrSyncMode(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	// Filters present but no committee_uid/sync_mode still triggers Committees population;
	// validation of "requires committee_uid" happens in the orchestrator, not here.
	payload := &mailinglist.CreateGroupsioMailingListPayload{
		CommitteeFilters: []string{"Voting Rep"},
	}

	_, err := s.CreateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.Len(t, writer.captured.Committees, 1)
	require.Equal(t, []string{"Voting Rep"}, writer.captured.Committees[0].AllowedVotingStatuses)
}

func TestCreateGroupsioMailingListNoCommitteeFieldsLeavesCommitteesEmpty(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	payload := &mailinglist.CreateGroupsioMailingListPayload{}

	_, err := s.CreateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.Empty(t, writer.captured.Committees)
}

// An explicit, non-nil empty committee_filters array (distinct from an omitted field) must still
// populate Committees so the orchestrator's "requires committee_uid" guard can reject it —
// len(...) > 0 would treat this identically to an omitted field and silently drop it (PR #110).
func TestCreateGroupsioMailingListEmptyCommitteeFiltersWithoutCommitteeUID(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	payload := &mailinglist.CreateGroupsioMailingListPayload{
		CommitteeFilters: []string{},
	}

	_, err := s.CreateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.Len(t, writer.captured.Committees, 1)
	require.NotNil(t, writer.captured.Committees[0].AllowedVotingStatuses)
}

func TestUpdateGroupsioMailingListEmptyCommitteeFiltersWithoutCommitteeUID(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	payload := &mailinglist.UpdateGroupsioMailingListPayload{
		SubgroupID:           "ml-1",
		CommitteeRoleFilters: []string{},
	}

	_, err := s.UpdateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.Len(t, writer.captured.Committees, 1)
	require.NotNil(t, writer.captured.Committees[0].CommitteeRoleFilters)
}

func TestUpdateGroupsioMailingListCommitteeFilters(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	payload := &mailinglist.UpdateGroupsioMailingListPayload{
		SubgroupID:           "ml-1",
		CommitteeUID:         strp(committeeTwoUID),
		CommitteeFilters:     []string{"Voting Rep"},
		CommitteeRoleFilters: []string{"secretary"},
	}

	_, err := s.UpdateGroupsioMailingList(context.Background(), payload)
	require.NoError(t, err)
	require.Len(t, writer.captured.Committees, 1)
	require.Equal(t, committeeTwoUID, writer.captured.Committees[0].UID)
	require.Equal(t, []string{"Voting Rep"}, writer.captured.Committees[0].AllowedVotingStatuses)
	require.Equal(t, []string{"secretary"}, writer.captured.Committees[0].CommitteeRoleFilters)
}

// An empty committee_uid on an update is a request to unlink the committee, so it must reach the
// writer as a committee block with an empty UID; a committee_uid the request leaves out must not.
func TestUpdateGroupsioMailingListEmptyCommitteeUIDUnlinksCommittee(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	_, err := s.UpdateGroupsioMailingList(context.Background(), &mailinglist.UpdateGroupsioMailingListPayload{
		SubgroupID:   "ml-1",
		CommitteeUID: strp(""),
	})
	require.NoError(t, err)
	require.Len(t, writer.captured.Committees, 1)
	require.Equal(t, "", writer.captured.Committees[0].UID)
}

func TestUpdateGroupsioMailingListOmittedCommitteeUIDLeavesCommitteesEmpty(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	_, err := s.UpdateGroupsioMailingList(context.Background(), &mailinglist.UpdateGroupsioMailingListPayload{SubgroupID: "ml-1"})
	require.NoError(t, err)
	require.Empty(t, writer.captured.Committees)
}

// The generated code no longer checks the UUID format of committee_uid, so the handlers must.
func TestMailingListHandlersRejectCommitteeUIDThatIsNotAUUID(t *testing.T) {
	writer := &fakeMailingListWriter{}
	s := &mailingListAPI{mailingListWriter: writer}

	_, err := s.UpdateGroupsioMailingList(context.Background(), &mailinglist.UpdateGroupsioMailingListPayload{
		SubgroupID:   "ml-1",
		CommitteeUID: strp("not-a-uuid"),
	})
	var badRequest *mailinglist.BadRequestError
	require.ErrorAs(t, err, &badRequest)

	_, err = s.CreateGroupsioMailingList(context.Background(), &mailinglist.CreateGroupsioMailingListPayload{
		CommitteeUID: strp("not-a-uuid"),
	})
	require.ErrorAs(t, err, &badRequest)
	require.Nil(t, writer.captured, "a rejected request must not reach the writer")
}

// The check accepts what the generated format check accepted: every form uuid.Parse reads (dashed, urn:, braces,
// no dashes, either letter case) as long as the variant is RFC 4122. An empty or omitted value is allowed.
func TestValidateCommitteeUID(t *testing.T) {
	valid := []*string{
		nil,
		strp(""),
		strp(committeeOneUID),
		strp("7CAD5A8D-19D0-41A4-81A6-043453DAF9EE"),
		strp("urn:uuid:7cad5a8d-19d0-41a4-81a6-043453daf9ee"),
		strp("{7cad5a8d-19d0-41a4-81a6-043453daf9ee}"),
		strp("7cad5a8d19d041a481a6043453daf9ee"),
	}
	for _, uid := range valid {
		require.NoError(t, validateCommitteeUID(uid))
	}

	invalid := []string{
		"not-a-uuid",
		" 7cad5a8d-19d0-41a4-81a6-043453daf9ee",
		"7cad5a8d-19d0-41a4-c1a6-043453daf9ee", // Microsoft variant, not RFC 4122
	}
	for _, uid := range invalid {
		require.Error(t, validateCommitteeUID(strp(uid)), uid)
	}
}
