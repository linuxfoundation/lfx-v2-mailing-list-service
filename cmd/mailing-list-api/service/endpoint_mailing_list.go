// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"regexp"

	mailinglist "github.com/linuxfoundation/lfx-v2-mailing-list-service/gen/mailing_list"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/converter"
	errs "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
)

// ---- GroupsIO Mailing List endpoints ----

func (s *mailingListAPI) ListGroupsioMailingLists(ctx context.Context, p *mailinglist.ListGroupsioMailingListsPayload) (*mailinglist.GroupsioSubgroupList, error) {
	items, total, err := s.mailingListReader.ListMailingLists(ctx, converter.StringVal(p.ProjectUID), converter.StringVal(p.CommitteeUID))
	if err != nil {
		return nil, mapDomainError(err)
	}
	result := make([]*mailinglist.GroupsioSubgroup, len(items))
	for i, ml := range items {
		result[i] = convertMailingList(ml)
	}
	return &mailinglist.GroupsioSubgroupList{Items: result, Total: &total}, nil
}

func (s *mailingListAPI) CreateGroupsioMailingList(ctx context.Context, p *mailinglist.CreateGroupsioMailingListPayload) (*mailinglist.GroupsioSubgroup, error) {
	if err := validateCommitteeUID(p.CommitteeUID); err != nil {
		return nil, mapDomainError(err)
	}
	ml := &model.GroupsIOMailingList{
		ProjectUID:     converter.StringVal(p.ProjectUID),
		ServiceUID:     converter.StringVal(p.ServiceID),
		GroupName:      converter.StringVal(p.Name),
		Description:    converter.StringVal(p.Description),
		Type:           converter.StringVal(p.Type),
		AudienceAccess: converter.StringVal(p.AudienceAccess),
	}
	if committeeUID, syncMode := converter.StringVal(p.CommitteeUID), converter.StringVal(p.SyncMode); committeeUID != "" || syncMode != "" || p.CommitteeFilters != nil || p.CommitteeRoleFilters != nil {
		ml.Committees = []model.Committee{{
			UID:                   committeeUID,
			SyncMode:              syncMode,
			AllowedVotingStatuses: p.CommitteeFilters,
			CommitteeRoleFilters:  p.CommitteeRoleFilters,
		}}
	}
	resp, err := s.mailingListWriter.CreateMailingList(ctx, ml)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertMailingList(resp), nil
}

func (s *mailingListAPI) GetGroupsioMailingList(ctx context.Context, p *mailinglist.GetGroupsioMailingListPayload) (*mailinglist.GetGroupsioMailingListResult, error) {
	ml, err := s.mailingListReader.GetMailingList(ctx, p.SubgroupID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GetGroupsioMailingListResult{Subgroup: convertMailingList(ml), Etag: etagValue(ml.ETag)}, nil
}

func (s *mailingListAPI) UpdateGroupsioMailingList(ctx context.Context, p *mailinglist.UpdateGroupsioMailingListPayload) (*mailinglist.GroupsioSubgroup, error) {
	ml := &model.GroupsIOMailingList{
		IfMatch:        converter.StringVal(p.IfMatch),
		ProjectUID:     converter.StringVal(p.ProjectUID),
		ServiceUID:     converter.StringVal(p.ServiceID),
		GroupName:      converter.StringVal(p.Name),
		Description:    converter.StringVal(p.Description),
		Type:           converter.StringVal(p.Type),
		AudienceAccess: converter.StringVal(p.AudienceAccess),
	}
	// An empty committee_uid is a request to unlink the committee, so it builds the committee block like any
	// other value the caller sent; a committee_uid the request leaves out does not.
	if err := validateCommitteeUID(p.CommitteeUID); err != nil {
		return nil, mapDomainError(err)
	}
	if committeeUID, syncMode := converter.StringVal(p.CommitteeUID), converter.StringVal(p.SyncMode); p.CommitteeUID != nil || syncMode != "" || p.CommitteeFilters != nil || p.CommitteeRoleFilters != nil {
		ml.Committees = []model.Committee{{
			UID:                   committeeUID,
			SyncMode:              syncMode,
			AllowedVotingStatuses: p.CommitteeFilters,
			CommitteeRoleFilters:  p.CommitteeRoleFilters,
		}}
	}
	resp, err := s.mailingListWriter.UpdateMailingList(ctx, p.SubgroupID, ml)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertMailingList(resp), nil
}

func (s *mailingListAPI) DeleteGroupsioMailingList(ctx context.Context, p *mailinglist.DeleteGroupsioMailingListPayload) error {
	return mapDomainError(s.mailingListWriter.DeleteMailingList(ctx, p.SubgroupID))
}

func (s *mailingListAPI) GetGroupsioMailingListCount(ctx context.Context, p *mailinglist.GetGroupsioMailingListCountPayload) (*mailinglist.GroupsioCount, error) {
	count, err := s.mailingListReader.GetMailingListCount(ctx, p.ProjectUID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GroupsioCount{Count: count}, nil
}

func (s *mailingListAPI) GetGroupsioMailingListMemberCount(ctx context.Context, p *mailinglist.GetGroupsioMailingListMemberCountPayload) (*mailinglist.GroupsioCount, error) {
	count, err := s.mailingListReader.GetMailingListMemberCount(ctx, p.SubgroupID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GroupsioCount{Count: count}, nil
}

func (s *mailingListAPI) GetGroupsioMailingListSyncDiff(ctx context.Context, p *mailinglist.GetGroupsioMailingListSyncDiffPayload) (*mailinglist.GroupsioSyncDiff, error) {
	diff, err := s.syncDiffComputer.ComputeSyncDiff(ctx, p.SubgroupID, converter.StringVal(p.Direction))
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertSyncDiff(diff), nil
}

func (s *mailingListAPI) ApplyGroupsioMailingListSyncDiff(ctx context.Context, p *mailinglist.ApplyGroupsioMailingListSyncDiffPayload) (*mailinglist.GroupsioSyncApplyResult, error) {
	result, err := s.syncApplier.ApplySyncDiff(
		ctx,
		p.SubgroupID,
		p.CommitteeUID,
		convertSyncApplyAddPayload(p.Adds),
		convertSyncApplyRemovePayload(p.Removes),
		converter.StringVal(p.Direction),
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertSyncApplyResult(result), nil
}

func (s *mailingListAPI) StartGroupsioMailingListSyncDiff(ctx context.Context, p *mailinglist.StartGroupsioMailingListSyncDiffPayload) (*mailinglist.GroupsioSyncJobStart, error) {
	jobID, err := s.syncDiffComputer.StartSyncDiff(ctx, p.SubgroupID, converter.StringVal(p.Direction))
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GroupsioSyncJobStart{JobID: jobID}, nil
}

func (s *mailingListAPI) GetGroupsioMailingListSyncDiffStatus(ctx context.Context, p *mailinglist.GetGroupsioMailingListSyncDiffStatusPayload) (*mailinglist.GroupsioSyncDiffStatus, error) {
	status, err := s.syncDiffComputer.GetSyncDiffStatus(ctx, p.SubgroupID, p.JobID, converter.StringVal(p.Direction))
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertSyncDiffJobStatus(status), nil
}

func (s *mailingListAPI) StartGroupsioMailingListSyncApply(ctx context.Context, p *mailinglist.StartGroupsioMailingListSyncApplyPayload) (*mailinglist.GroupsioSyncJobStart, error) {
	jobID, err := s.syncApplier.StartSyncApply(
		ctx,
		p.SubgroupID,
		p.CommitteeUID,
		convertSyncApplyAddPayload(p.Adds),
		convertSyncApplyRemovePayload(p.Removes),
		converter.StringVal(p.Direction),
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &mailinglist.GroupsioSyncJobStart{JobID: jobID}, nil
}

func (s *mailingListAPI) GetGroupsioMailingListSyncApplyStatus(ctx context.Context, p *mailinglist.GetGroupsioMailingListSyncApplyStatusPayload) (*mailinglist.GroupsioSyncApplyStatus, error) {
	status, err := s.syncApplier.GetSyncApplyStatus(ctx, p.SubgroupID, p.JobID)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return convertSyncApplyJobStatus(status), nil
}

// committeeUIDPattern is the dashed 8-4-4-4-12 UUID form the generated code checked before an update could
// carry an empty committee_uid. uuid.Parse accepts more (a urn: prefix, braces, no dashes), which would
// reach the ID translator instead of failing validation.
var committeeUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// validateCommitteeUID rejects a committee_uid that is neither empty nor a UUID. The generated code does not
// check its format, because an update accepts an empty committee_uid to unlink the committee.
func validateCommitteeUID(committeeUID *string) error {
	if committeeUID == nil || *committeeUID == "" {
		return nil
	}
	if !committeeUIDPattern.MatchString(*committeeUID) {
		return errs.NewValidation("committee_uid must be a UUID or an empty string")
	}
	return nil
}
