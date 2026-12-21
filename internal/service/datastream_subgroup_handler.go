// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	fgatypes "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/types"
	indexertypes "github.com/linuxfoundation/lfx-v2-indexer-service/pkg/types"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/port"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/mapconv"
)

// HandleDataStreamSubgroupUpdate transforms the v1 payload into a GrpsIOMailingList and publishes
// indexer + access control messages. Returns true to NAK when the parent service mapping
// is absent (ordering guarantee), the project slug lookup fails, or a storage or publish step
// fails with anything not known to be permanent.
func HandleDataStreamSubgroupUpdate(ctx context.Context, uid string, data map[string]any, publisher port.MessagePublisher, mappings port.MappingReaderWriter, projectLookup port.ProjectLookup) bool {
	return handleSubgroupUpdate(ctx, uid, data, publisher, mappings, projectLookup).requeue()
}

func handleSubgroupUpdate(ctx context.Context, uid string, data map[string]any, publisher port.MessagePublisher, mappings port.MappingReaderWriter, projectLookup port.ProjectLookup) outcome {
	// Resolve v1 project SFID → v2 project UID via the shared project.sfid.{sfid} mapping
	// written by lfx-v1-sync-helper. NAK if the project hasn't been processed yet.
	projectSFID := mapconv.StringVal(data, "project_id")
	if projectSFID == "" {
		slog.WarnContext(ctx, "missing project_id in subgroup event, discarding", "uid", uid)
		return ack // malformed data, retrying won't help
	}
	projectEntry, err := mappings.Lookup(ctx, fmt.Sprintf("%s.%s", constants.KVMappingPrefixProjectBySFID, projectSFID))
	if err != nil {
		return failed(ctx, "failed to look up project mapping", err, "uid", uid, "project_sfid", projectSFID)
	}
	if !projectEntry.Present() {
		slog.WarnContext(ctx, "project mapping not yet available, NAKing subgroup for retry",
			"uid", uid, "project_sfid", projectSFID)
		return nak // retry with backoff
	}
	projectUID := projectEntry.Value
	data["project_id"] = projectUID

	// Resolve optional v1 committee SFID → v2 committee UID. NAK if the committee
	// has been specified but hasn't been synced yet (ordering guarantee).
	if committeeSFID := mapconv.StringVal(data, "committee"); committeeSFID != "" {
		committeeEntry, err := mappings.Lookup(ctx, fmt.Sprintf("%s.%s", constants.KVMappingPrefixCommitteeBySFID, committeeSFID))
		if err != nil {
			return failed(ctx, "failed to look up committee mapping", err, "uid", uid, "committee_sfid", committeeSFID)
		}
		if !committeeEntry.Present() {
			slog.WarnContext(ctx, "committee mapping not yet available, NAKing subgroup for retry",
				"uid", uid, "committee_sfid", committeeSFID)
			return nak // retry with backoff
		}
		data["committee"] = committeeEntry.Value
	}

	list := transformV1ToGrpsIOMailingList(uid, data)

	if list.ServiceUID == "" {
		slog.ErrorContext(ctx, "missing parent_id in subgroup event, discarding", "uid", uid)
		return ack // malformed data, retrying won't help
	}

	// Parent dependency check: the indexer must have the parent service record before
	// the child mailing list to avoid orphaned documents in OpenSearch.
	serviceKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixService, list.ServiceUID)
	serviceEntry, err := mappings.Lookup(ctx, serviceKey)
	if err != nil {
		return failed(ctx, "failed to look up parent service mapping", err, "uid", uid, "service_uid", list.ServiceUID)
	}
	if !serviceEntry.Present() {
		slog.WarnContext(ctx, "parent service not yet processed, NAKing subgroup for retry",
			"uid", uid, "service_uid", list.ServiceUID)
		return nak // retry with backoff
	}

	// The parent service is access-restricted for some callers. Copy its domain onto
	// the mailing-list resource when available, without blocking indexing while the
	// parent service is being fully configured.
	domainKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixServiceDomain, list.ServiceUID)
	domainEntry, err := mappings.Lookup(ctx, domainKey)
	if err != nil {
		return failed(ctx, "failed to read parent service domain mapping", err, "uid", uid, "service_uid", list.ServiceUID)
	}
	if domainEntry.Present() && domainEntry.Value != "" {
		list.Domain = domainEntry.Value
	} else {
		slog.InfoContext(ctx, "parent service domain absent or empty, indexing subgroup without domain",
			"uid", uid, "service_uid", list.ServiceUID)
	}

	// Look up project slug from the project service. NAK on transient errors so the
	// subgroup is retried once the project service is available. This is done after
	// dependency checks to avoid unnecessary RPCs when the record will NAK anyway.
	projectSlug, err := projectLookup.GetProjectSlug(ctx, projectUID)
	if err != nil {
		slog.WarnContext(ctx, "project slug lookup failed, NAKing subgroup for retry",
			"uid", uid, "project_uid", projectUID, "error", err)
		return nak // retry with backoff
	}

	mKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroup, uid)

	mEntry, err := mappings.Lookup(ctx, mKey)
	if err != nil {
		return failed(ctx, "failed to look up subgroup mapping", err, "uid", uid, "mapping_key", mKey)
	}
	if mEntry.Tombstoned() {
		slog.InfoContext(ctx, "subgroup mapping is tombstoned, skipping update", "uid", uid)
		return ack
	}
	action := mEntry.Action()

	isPublic := list.Public
	listRef := fmt.Sprintf("groupsio_mailing_list:%s", uid)
	indexingConfig := &indexertypes.IndexingConfig{
		ObjectID:             uid,
		Public:               &isPublic,
		AccessCheckObject:    listRef,
		AccessCheckRelation:  "viewer",
		HistoryCheckObject:   listRef,
		HistoryCheckRelation: "auditor",
		ParentRefs:           list.ParentRefs(),
		NameAndAliases:       list.NameAndAliases(),
		SortName:             list.SortName(),
		Fulltext:             list.Fulltext(),
		Tags:                 list.Tags(),
	}

	msg := &model.IndexerMessage{Action: action, Tags: list.Tags()}
	built, err := msg.BuildWithIndexingConfig(ctx, list, indexingConfig)
	if err != nil {
		slog.ErrorContext(ctx, "failed to build subgroup indexer message", "uid", uid, "error", err)
		return ack
	}

	if err := publisher.Indexer(ctx, constants.IndexGroupsIOMailingListSubject, built); err != nil {
		return failed(ctx, "failed to publish subgroup indexer message", err, "uid", uid)
	}

	// Publish settings indexer message when writers or auditors are present.
	settings := buildMailingListSettings(uid, data)
	if settings != nil {
		settingsRef := fmt.Sprintf("groupsio_mailing_list:%s", uid)
		settingsConfig := &indexertypes.IndexingConfig{
			ObjectID:             uid,
			AccessCheckObject:    settingsRef,
			AccessCheckRelation:  "auditor",
			HistoryCheckObject:   settingsRef,
			HistoryCheckRelation: "auditor",
			ParentRefs:           settings.ParentRefs(),
			Tags:                 settings.Tags(),
		}
		settingsMsg := &model.IndexerMessage{Action: action, Tags: settings.Tags()}
		builtSettings, errSettings := settingsMsg.BuildWithIndexingConfig(ctx, settings, settingsConfig)
		if errSettings != nil {
			slog.ErrorContext(ctx, "failed to build subgroup settings indexer message", "uid", uid, "error", errSettings)
		}
		if errSettings == nil {
			if errPublish := publisher.Indexer(ctx, constants.IndexGroupsIOMailingListSettingsSubject, builtSettings); errPublish != nil {
				slog.ErrorContext(ctx, "failed to publish subgroup settings indexer message", "uid", uid, "error", errPublish)
			}
		}
	}

	references := map[string][]string{
		// Project access is inherited through the service — only service reference needed.
		constants.RelationGroupsIOService: {list.ServiceUID},
	}
	for _, committee := range list.Committees {
		if committee.UID != "" {
			references[constants.RelationCommittee] = append(references[constants.RelationCommittee], committee.UID)
		}
	}
	relations := map[string][]string{}
	if settings != nil {
		if writers := userInfoUsernames(settings.Writers); len(writers) > 0 {
			relations[constants.RelationWriter] = writers
		}
		if auditors := userInfoUsernames(settings.Auditors); len(auditors) > 0 {
			relations[constants.RelationAuditor] = auditors
		}
	}
	if list.Public {
		relations[constants.RelationPublic] = []string{constants.UserWildcard}
	}
	accessData := fgatypes.GenericAccessData{
		UID:        uid,
		Public:     list.Public,
		References: references,
		// member relations are managed separately via member_put and must not be overwritten here
		ExcludeRelations: []string{constants.RelationMember},
	}
	if len(relations) > 0 {
		accessData.Relations = relations
	}
	accessMsg := fgatypes.GenericFGAMessage{
		ObjectType: constants.ObjectTypeGroupsIOMailingList,
		Operation:  "update_access",
		Data:       accessData,
	}
	if err := publisher.Access(ctx, fgaconstants.GenericUpdateAccessSubject, accessMsg); err != nil {
		slog.WarnContext(ctx, "failed to publish subgroup access message", "uid", uid, "error", err)
	}

	if err := mappings.PutMapping(ctx, mKey, uid); err != nil {
		return failed(ctx, "failed to put mapping key", err, "mapping_key", mKey)
	}

	// Store reverse index: group_id → subgroup UID so member events can resolve MailingListUID.
	if list.GroupID != nil {
		gidKey := fmt.Sprintf("%s.%d", constants.KVMappingPrefixSubgroupByGroupID, *list.GroupID)
		if err := mappings.PutMapping(ctx, gidKey, uid); err != nil {
			return failed(ctx, "failed to put mapping key", err, "mapping_key", gidKey)
		}
	}

	// Store project mapping: project_uid and project_slug for the member handler.
	// Value format: "{project_uid}|{project_slug}"
	// NAK on failure — member events depend on this mapping to resolve project fields.
	projectKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroupProject, uid)
	if err := mappings.PutMapping(ctx, projectKey, projectUID+"|"+projectSlug); err != nil {
		return failed(ctx, "failed to put project mapping key", err, "mapping_key", projectKey)
	}

	// Index each subgroup under its parent service after the mappings needed by
	// member and message events. Concurrent subgroups write separate index keys.
	if !constants.ValidKVKeySegment(uid) || !constants.ValidKVKeySegment(list.ServiceUID) {
		slog.ErrorContext(ctx, "invalid subgroup or service UID for service index", "uid", uid, "service_uid", list.ServiceUID)
		return ack
	}
	parentKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroupParent, uid)
	parentEntry, err := mappings.Lookup(ctx, parentKey)
	if err != nil {
		return subgroupIndexFailed(ctx, uid, parentKey, "read subgroup parent mapping", err)
	}
	previousService := parentEntry.Value
	pendingKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroupPreviousService, uid)
	pendingEntry, err := mappings.Lookup(ctx, pendingKey)
	if err != nil {
		return subgroupIndexFailed(ctx, uid, pendingKey, "read pending subgroup move", err)
	}
	pendingService := pendingEntry.Value
	serviceIndexKey := fmt.Sprintf("%s.%s.%s", constants.KVMappingPrefixSubgroupByService, list.ServiceUID, uid)
	if err := mappings.PutMapping(ctx, serviceIndexKey, uid); err != nil {
		return subgroupIndexFailed(ctx, uid, serviceIndexKey, "index subgroup by service", err)
	}
	if previousService != "" && previousService != list.ServiceUID {
		if !constants.ValidKVKeySegment(previousService) {
			slog.ErrorContext(ctx, "invalid previous service UID for index cleanup", "uid", uid, "service_uid", previousService)
			return ack
		}
		// Persist the old service before switching the parent, so a retry can
		// finish cleanup even after the parent has already changed.
		if err := mappings.PutMapping(ctx, pendingKey, previousService); err != nil {
			return subgroupIndexFailed(ctx, uid, pendingKey, "record pending subgroup move", err)
		}
		pendingService = previousService
	}
	if err := mappings.PutMapping(ctx, parentKey, list.ServiceUID); err != nil {
		return subgroupIndexFailed(ctx, uid, parentKey, "store subgroup parent service", err)
	}
	if pendingService != "" {
		if !constants.ValidKVKeySegment(pendingService) {
			slog.ErrorContext(ctx, "invalid pending service UID for index cleanup", "uid", uid, "service_uid", pendingService)
			return ack
		}
		if pendingService != list.ServiceUID {
			oldIndexKey := fmt.Sprintf("%s.%s.%s", constants.KVMappingPrefixSubgroupByService, pendingService, uid)
			if err := mappings.PutTombstone(ctx, oldIndexKey); err != nil {
				return subgroupIndexFailed(ctx, uid, oldIndexKey, "remove previous service subgroup index", err)
			}
		}
		if err := mappings.PutTombstone(ctx, pendingKey); err != nil {
			return subgroupIndexFailed(ctx, uid, pendingKey, "clear pending subgroup move", err)
		}
	}

	return ack
}

func subgroupIndexFailed(ctx context.Context, uid, key, operation string, err error) outcome {
	return failed(ctx, "subgroup service index failure", err, "uid", uid, "mapping_key", key, "operation", operation)
}

// HandleDataStreamSubgroupDelete publishes a delete indexer message and tombstones the mapping.
func HandleDataStreamSubgroupDelete(ctx context.Context, uid string, publisher port.MessagePublisher, mappings port.MappingReaderWriter) bool {
	return handleSubgroupDelete(ctx, uid, publisher, mappings).requeue()
}

func handleSubgroupDelete(ctx context.Context, uid string, publisher port.MessagePublisher, mappings port.MappingReaderWriter) outcome {
	mKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroup, uid)
	parentKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroupParent, uid)

	entry, err := mappings.Lookup(ctx, mKey)
	if err != nil {
		return failed(ctx, "failed to look up subgroup mapping", err, "uid", uid, "mapping_key", mKey)
	}
	if entry.Tombstoned() {
		if removeSubgroupServiceIndex(ctx, uid, mKey, parentKey, mappings) == nak {
			return nak
		}
		slog.InfoContext(ctx, "subgroup already deleted, ACKing duplicate", "uid", uid)
		return ack
	}

	// If there is no mapping entry, this record was never indexed — nothing to delete.
	if !entry.Present() {
		slog.InfoContext(ctx, "subgroup was never indexed, skipping OpenSearch delete", "uid", uid)
		return removeSubgroupServiceIndex(ctx, uid, mKey, parentKey, mappings)
	}

	msg := &model.IndexerMessage{Action: model.ActionDeleted}
	built, err := msg.Build(ctx, uid)
	if err != nil {
		slog.ErrorContext(ctx, "failed to build subgroup delete indexer message", "uid", uid, "error", err)
		return ack
	}

	if err := publisher.Indexer(ctx, constants.IndexGroupsIOMailingListSubject, built); err != nil {
		return failed(ctx, "failed to publish subgroup delete indexer message", err, "uid", uid)
	}

	deleteMsg := fgatypes.GenericFGAMessage{
		ObjectType: constants.ObjectTypeGroupsIOMailingList,
		Operation:  "delete_access",
		Data:       fgatypes.GenericDeleteData{UID: uid},
	}
	if err := publisher.Access(ctx, fgaconstants.GenericDeleteAccessSubject, deleteMsg); err != nil {
		slog.WarnContext(ctx, "failed to publish subgroup delete access message", "uid", uid, "error", err)
	}

	return removeSubgroupServiceIndex(ctx, uid, mKey, parentKey, mappings)
}

// removeSubgroupServiceIndex clears the parent pointer before the forward mapping,
// so redelivery can finish cleanup even after an intermediate failure.
func removeSubgroupServiceIndex(ctx context.Context, uid, subgroupKey, parentKey string, mappings port.MappingReaderWriter) outcome {
	parentEntry, err := mappings.Lookup(ctx, parentKey)
	if err != nil {
		return subgroupIndexFailed(ctx, uid, parentKey, "read subgroup parent for deletion", err)
	}
	if parentEntry.Present() {
		parentUID := parentEntry.Value
		if !constants.ValidKVKeySegment(uid) || !constants.ValidKVKeySegment(parentUID) {
			slog.ErrorContext(ctx, "invalid subgroup or parent UID for service index cleanup", "uid", uid, "parent_uid", parentUID)
			return ack
		}
		indexKey := fmt.Sprintf("%s.%s.%s", constants.KVMappingPrefixSubgroupByService, parentUID, uid)
		if err := mappings.PutTombstone(ctx, indexKey); err != nil {
			return subgroupIndexFailed(ctx, uid, indexKey, "remove subgroup service index", err)
		}
		if err := mappings.PutTombstone(ctx, parentKey); err != nil {
			return subgroupIndexFailed(ctx, uid, parentKey, "remove subgroup parent mapping", err)
		}
	}
	pendingKey := fmt.Sprintf("%s.%s", constants.KVMappingPrefixSubgroupPreviousService, uid)
	pendingEntry, err := mappings.Lookup(ctx, pendingKey)
	if err != nil {
		return subgroupIndexFailed(ctx, uid, pendingKey, "read pending subgroup move for deletion", err)
	}
	if pendingEntry.Present() {
		pendingService := pendingEntry.Value
		if !constants.ValidKVKeySegment(uid) || !constants.ValidKVKeySegment(pendingService) {
			slog.ErrorContext(ctx, "invalid pending service UID for index cleanup", "uid", uid, "service_uid", pendingService)
			return ack
		}
		oldIndexKey := fmt.Sprintf("%s.%s.%s", constants.KVMappingPrefixSubgroupByService, pendingService, uid)
		if err := mappings.PutTombstone(ctx, oldIndexKey); err != nil {
			return subgroupIndexFailed(ctx, uid, oldIndexKey, "remove previous service subgroup index", err)
		}
		if err := mappings.PutTombstone(ctx, pendingKey); err != nil {
			return subgroupIndexFailed(ctx, uid, pendingKey, "clear pending subgroup move", err)
		}
	}
	if err := mappings.PutTombstone(ctx, subgroupKey); err != nil {
		slog.ErrorContext(ctx, "failed to put tombstone, will retry", "mapping_key", subgroupKey, "error", err)
		return nak
	}
	return ack
}

// buildMailingListSettings constructs a GrpsIOMailingListSettings from v1 writers/auditors.
// Returns nil when both slices are empty (no settings message needed).
func buildMailingListSettings(uid string, data map[string]any) *model.GroupsIOMailingListSettings {
	writers := toUserInfoSlice(mapconv.StringSliceVal(data, "writers"))
	auditors := toUserInfoSlice(mapconv.StringSliceVal(data, "auditors"))
	if len(writers) == 0 && len(auditors) == 0 {
		return nil
	}
	return &model.GroupsIOMailingListSettings{
		UID:      uid,
		Writers:  writers,
		Auditors: auditors,
	}
}

// toUserInfoSlice converts a slice of username strings to UserInfo values.
func toUserInfoSlice(usernames []string) []model.UserInfo {
	if len(usernames) == 0 {
		return nil
	}
	out := make([]model.UserInfo, len(usernames))
	for i, u := range usernames {
		username := u
		out[i] = model.UserInfo{Username: &username}
	}
	return out
}

// userInfoUsernames extracts the non-empty Username pointers from a []UserInfo slice.
func userInfoUsernames(users []model.UserInfo) []string {
	out := make([]string, 0, len(users))
	for _, u := range users {
		if u.Username != nil && *u.Username != "" {
			out = append(out, *u.Username)
		}
	}
	return out
}

// transformV1ToGrpsIOMailingList maps v1 DynamoDB fields to the GrpsIOMailingList domain model.
func transformV1ToGrpsIOMailingList(uid string, data map[string]any) *model.GroupsIOMailingList {
	// visibility is the legacy ITX/DynamoDB field (itx-groupsio-v2-subgroup.visibility), synced
	// verbatim via lfx-v1-sync-helper with no casing normalization upstream — hence EqualFold below.
	// "private" is normalized to audience_access "approval_required", matching the ITX proxy read
	// path; other values pass through unchanged.
	visibility := mapconv.StringVal(data, "visibility")
	list := &model.GroupsIOMailingList{
		UID:            uid,
		GroupID:        mapconv.Int64Ptr(data, "group_id"),
		GroupName:      mapconv.StringVal(data, "group_name"),
		Public:         strings.EqualFold(visibility, "public"),
		AudienceAccess: model.AudienceAccessFromITXVisibility(visibility),
		Type:           mapconv.StringVal(data, "type"),
		Description:    mapconv.StringVal(data, "description"),
		Title:          mapconv.StringVal(data, "title"),
		SubjectTag:     mapconv.StringVal(data, "subject_tag"),
		URL:            mapconv.StringVal(data, "url"),
		Flags:          mapconv.StringSliceVal(data, "flags"),
		ServiceUID:     mapconv.StringVal(data, "parent_id"),
		ProjectUID:     mapconv.StringVal(data, "project_id"),
		Source:         "v1-sync",
	}

	if n := mapconv.Int64Ptr(data, "subscriber_count"); n != nil {
		list.SubscriberCount = int(*n)
	}

	if committeeUID := mapconv.StringVal(data, "committee"); committeeUID != "" {
		list.Committees = []model.Committee{{
			UID:                   committeeUID,
			AllowedVotingStatuses: mapconv.StringSliceVal(data, "committee_filters"),
			CommitteeRoleFilters:  mapconv.StringSliceVal(data, "committee_role_filters"),
			// ITX is the system of record for sync_mode and proxies it through on the wire under
			// this same key (proxy.subgroupWire.SyncMode) — mirror that here so indexed reads
			// carry it too, instead of only the live ITX-proxied read path.
			SyncMode: mapconv.StringVal(data, "sync_mode"),
		}}
	}

	if ts := mapconv.StringVal(data, "created_at"); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			list.CreatedAt = t
		}
	}

	if ts := mapconv.StringVal(data, "last_modified_at"); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			list.UpdatedAt = t
		}
	}

	if ts := mapconv.StringVal(data, "last_system_modified_at"); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			list.SystemUpdatedAt = &t
		}
	}

	return list
}
