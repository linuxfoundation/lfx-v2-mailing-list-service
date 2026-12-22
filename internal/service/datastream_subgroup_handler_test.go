// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	fgaconstants "github.com/linuxfoundation/lfx-v2-fga-sync/pkg/constants"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/mock"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
	pkgerrors "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleDataStreamSubgroupUpdate_MissingProjectID_ACK(t *testing.T) {
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{},
		&mock.SpyMessagePublisher{}, mock.NewFakeMappingStore(), mock.NewFakeProjectLookup())
	assert.False(t, nak, "missing project_id should ACK")
}

func TestHandleDataStreamSubgroupUpdate_ProjectMappingAbsent_NAK(t *testing.T) {
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj"},
		&mock.SpyMessagePublisher{}, mock.NewFakeMappingStore(), mock.NewFakeProjectLookup())
	assert.True(t, nak, "unknown project mapping should NAK")
}

func TestHandleDataStreamSubgroupUpdate_ProjectSlugLookupFails_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Err = fmt.Errorf("project service unavailable")

	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"},
		&mock.SpyMessagePublisher{}, m, pl)
	assert.True(t, nak, "project slug lookup failure should NAK")
}

func TestHandleDataStreamSubgroupUpdate_CommitteeMappingAbsent_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
			"committee":  "sfid-committee", // mapping absent
		},
		&mock.SpyMessagePublisher{}, m, pl)
	assert.True(t, nak, "unknown committee mapping should NAK")
}

func TestHandleDataStreamSubgroupUpdate_ParentServiceAbsent_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	// service mapping deliberately absent

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
		},
		&mock.SpyMessagePublisher{}, m, pl)
	assert.True(t, nak, "absent parent service should NAK")
}

func TestHandleDataStreamSubgroupUpdate_ParentServiceDomainAbsent_IndexesWithoutDomain(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"},
		pub, m, pl)

	assert.False(t, nak, "missing parent service domain should not block indexing")
	assert.Len(t, pub.IndexerCalls, 1)
	indexMessage := pub.IndexerCalls[0].Message.(*model.IndexerMessage)
	indexedData := indexMessage.Data.(map[string]any)
	assert.NotContains(t, indexedData, "domain", "domain should be omitted when the parent mapping is unavailable")
}

func TestHandleDataStreamSubgroupUpdate_ParentServiceDomainReadFails_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")
	m.SimulateGetError(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain))

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	pub := &mock.SpyMessagePublisher{}

	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"}, pub, m, pl)

	assert.True(t, nak, "failed domain mapping reads should NAK for retry")
	assert.Empty(t, pub.IndexerCalls, "failed domain reads must not publish an incomplete document")
}

func TestHandleDataStreamSubgroupUpdate_HappyPath_ACKAndPublishesAndWritesMappings(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
			"group_id":   float64(42),
			"group_name": "dev",
		},
		pub, m, pl)

	assert.False(t, nak)
	assert.Len(t, pub.IndexerCalls, 1)
	assert.Equal(t, constants.IndexGroupsIOMailingListSubject, pub.IndexerCalls[0].Subject)
	indexMessage := pub.IndexerCalls[0].Message.(*model.IndexerMessage)
	indexedData := indexMessage.Data.(map[string]any)
	assert.Equal(t, "lists.example.org", indexedData["domain"])
	assert.Len(t, pub.AccessCalls, 1)
	assert.Equal(t, fgaconstants.GenericUpdateAccessSubject, pub.AccessCalls[0].Subject)

	_, present := m.GetMappingValue(context.Background(),
		fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup))
	assert.True(t, present, "forward mapping should be written")

	rev, ok := m.GetMappingValue(context.Background(),
		fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID))
	assert.True(t, ok, "reverse group_id index should be written")
	assert.Equal(t, "sg-1", rev)

	projMapping, ok := m.GetMappingValue(context.Background(),
		fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroupProject))
	assert.True(t, ok, "project mapping should be written")
	assert.Equal(t, "proj-uid|my-project", projMapping)
}

func TestHandleDataStreamSubgroupUpdate_WithCommittee_ResolvesAndPublishes(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.sfid-committee", constants.KVMappingPrefixCommitteeBySFID), "committee-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
			"committee":  "sfid-committee",
		},
		pub, m, pl)

	assert.False(t, nak)
	assert.Len(t, pub.IndexerCalls, 1)
}

func TestHandleDataStreamSubgroupUpdate_NoGroupID_NoReverseIndex(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"},
		&mock.SpyMessagePublisher{}, m, pl)

	_, ok := m.GetMappingValue(context.Background(),
		fmt.Sprintf("%s.0", constants.KVMappingPrefixSubgroupByGroupID))
	assert.False(t, ok, "should not write reverse index when group_id is absent")
}

func TestSubgroupServiceIndex_CreateMoveAndDelete(t *testing.T) {
	ctx := context.Background()
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	m.Set(constants.KVMappingPrefixService+".svc-2", "svc-2")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	pub := &mock.SpyMessagePublisher{}
	update := func(uid, serviceUID string) bool {
		return HandleDataStreamSubgroupUpdate(ctx, uid, map[string]any{
			"project_id": "sfid-proj", "parent_id": serviceUID,
		}, pub, m, pl)
	}

	assert.False(t, update("sg-1", "svc-1"))
	assert.False(t, update("sg-2", "svc-1"))
	assert.False(t, update("sg-3", "svc-2"))
	indexKey := constants.KVMappingPrefixSubgroupByService + ".svc-1.sg-1"
	indexedUID, present := m.GetMappingValue(ctx, indexKey)
	assert.True(t, present)
	assert.Equal(t, "sg-1", indexedUID)
	uids, err := m.ListSubgroupsByService(ctx, "svc-1")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"sg-1", "sg-2"}, uids)
	uids, err = m.ListSubgroupsByService(ctx, "svc-missing")
	require.NoError(t, err)
	assert.Empty(t, uids)

	assert.False(t, update("sg-1", "svc-2"))
	assert.True(t, m.IsTombstoned(ctx, indexKey))
	uids, err = m.ListSubgroupsByService(ctx, "svc-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"sg-2"}, uids)
	uids, err = m.ListSubgroupsByService(ctx, "svc-2")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"sg-1", "sg-3"}, uids)

	assert.False(t, HandleDataStreamSubgroupDelete(ctx, "sg-1", pub, m))
	assert.True(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupByService+".svc-2.sg-1"))
	assert.True(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupParent+".sg-1"))
	uids, err = m.ListSubgroupsByService(ctx, "svc-2")
	require.NoError(t, err)
	assert.Equal(t, []string{"sg-3"}, uids)
}

func TestSubgroupServiceIndex_MoveCleanupFailureRetries(t *testing.T) {
	ctx := context.Background()
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	m.Set(constants.KVMappingPrefixService+".svc-2", "svc-2")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	update := func(serviceUID string) bool {
		return HandleDataStreamSubgroupUpdate(ctx, "sg-1", map[string]any{
			"project_id": "sfid-proj", "parent_id": serviceUID,
		}, &mock.SpyMessagePublisher{}, m, pl)
	}
	require.False(t, update("svc-1"))
	oldIndexKey := constants.KVMappingPrefixSubgroupByService + ".svc-1.sg-1"
	m.SimulateTombstoneError(oldIndexKey, errors.New("connection timeout"))
	assert.True(t, update("svc-2"))
	parent, present := m.GetMappingValue(ctx, constants.KVMappingPrefixSubgroupParent+".sg-1")
	assert.True(t, present)
	assert.Equal(t, "svc-2", parent)
	assert.Equal(t, "svc-1", mustMapping(t, ctx, m, constants.KVMappingPrefixSubgroupPreviousService+".sg-1"))
	m.SimulateTombstoneError(oldIndexKey, nil)
	assert.False(t, update("svc-2"))
	assert.True(t, m.IsTombstoned(ctx, oldIndexKey))
	assert.True(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupPreviousService+".sg-1"))
}

func mustMapping(t *testing.T, ctx context.Context, m *mock.FakeMappingStore, key string) string {
	t.Helper()
	value, present := m.GetMappingValue(ctx, key)
	require.True(t, present, key)
	return value
}

func TestSubgroupServiceIndex_ParentWriteFailurePreservesOldLookup(t *testing.T) {
	ctx := context.Background()
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	m.Set(constants.KVMappingPrefixService+".svc-2", "svc-2")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	update := func(parent string) bool {
		return HandleDataStreamSubgroupUpdate(ctx, "sg-1", map[string]any{"project_id": "sfid-proj", "parent_id": parent}, &mock.SpyMessagePublisher{}, m, pl)
	}
	require.False(t, update("svc-1"))
	parentKey := constants.KVMappingPrefixSubgroupParent + ".sg-1"
	m.SimulatePutError(parentKey, errors.New("connection timeout"))
	require.True(t, update("svc-2"))
	assert.Equal(t, "svc-1", mustMapping(t, ctx, m, parentKey))
	assert.False(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupByService+".svc-1.sg-1"))
	m.SimulatePutError(parentKey, nil)
	require.False(t, update("svc-2"))
	assert.True(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupByService+".svc-1.sg-1"))
}

func TestSubgroupServiceIndex_PendingCleanupSurvivesRedelivery(t *testing.T) {
	ctx := context.Background()
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	m.Set(constants.KVMappingPrefixService+".svc-2", "svc-2")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	update := func(parent string) bool {
		return HandleDataStreamSubgroupUpdate(ctx, "sg-1", map[string]any{"project_id": "sfid-proj", "parent_id": parent}, &mock.SpyMessagePublisher{}, m, pl)
	}
	require.False(t, update("svc-1"))
	oldKey := constants.KVMappingPrefixSubgroupByService + ".svc-1.sg-1"
	m.SimulateTombstoneError(oldKey, errors.New("connection timeout"))
	require.True(t, update("svc-2"))
	assert.Equal(t, "svc-2", mustMapping(t, ctx, m, constants.KVMappingPrefixSubgroupParent+".sg-1"))
	assert.Equal(t, "svc-1", mustMapping(t, ctx, m, constants.KVMappingPrefixSubgroupPreviousService+".sg-1"))
	m.SimulateTombstoneError(oldKey, nil)
	require.False(t, update("svc-2"))
	assert.True(t, m.IsTombstoned(ctx, oldKey))
	assert.True(t, m.IsTombstoned(ctx, constants.KVMappingPrefixSubgroupPreviousService+".sg-1"))
}

func TestSubgroupServiceIndex_PermanentFailureACK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	m.SimulatePutError(constants.KVMappingPrefixSubgroupByService+".svc-1.sg-1", pkgerrors.MarkPermanent(errors.New("invalid key")))
	assert.False(t, HandleDataStreamSubgroupUpdate(context.Background(), "sg-1", map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"}, &mock.SpyMessagePublisher{}, m, pl))
}

func TestSubgroupServiceIndex_FailedWriteRetries(t *testing.T) {
	ctx := context.Background()
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	indexKey := constants.KVMappingPrefixSubgroupByService + ".svc-1.sg-1"
	m.SimulatePutError(indexKey, errors.New("connection timeout"))
	update := func() bool {
		return HandleDataStreamSubgroupUpdate(ctx, "sg-1", map[string]any{
			"project_id": "sfid-proj", "parent_id": "svc-1", "group_id": float64(42),
		}, &mock.SpyMessagePublisher{}, m, pl)
	}
	assert.True(t, update())
	// An unavailable optional lookup bucket must not gate mappings required
	// by member and message handlers, even if event deliveries are exhausted.
	for key, value := range map[string]string{
		constants.KVMappingPrefixSubgroupByGroupID + ".42": "sg-1",
		constants.KVMappingPrefixSubgroupProject + ".sg-1": "proj-uid|my-project",
	} {
		stored, present := m.GetMappingValue(ctx, key)
		assert.True(t, present, key)
		assert.Equal(t, value, stored)
	}
	uids, err := m.ListSubgroupsByService(ctx, "svc-1")
	require.NoError(t, err)
	assert.Empty(t, uids)
	m.SimulatePutError(indexKey, nil)
	assert.False(t, update())
	uids, err = m.ListSubgroupsByService(ctx, "svc-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"sg-1"}, uids)

	m.SimulateTombstoneError(indexKey, errors.New("connection timeout"))
	assert.True(t, HandleDataStreamSubgroupDelete(ctx, "sg-1", &mock.SpyMessagePublisher{}, m))
	m.SimulateTombstoneError(indexKey, nil)
	assert.False(t, HandleDataStreamSubgroupDelete(ctx, "sg-1", &mock.SpyMessagePublisher{}, m))
	uids, err = m.ListSubgroupsByService(ctx, "svc-1")
	require.NoError(t, err)
	assert.Empty(t, uids)
}

func TestHandleDataStreamSubgroupDelete_DuplicateDelete_ACK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	ctx := context.Background()
	_ = m.PutTombstone(ctx, fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupDelete(ctx, "sg-1", pub, m)

	assert.False(t, nak)
	assert.Empty(t, pub.IndexerCalls, "duplicate delete should not publish")
}

func TestHandleDataStreamSubgroupUpdate_PutMappingFailure_Transient_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	mKey := fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup)
	m.SimulatePutError(mKey, errors.New("connection timeout"))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
		},
		pub, m, pl)

	assert.True(t, nak, "transient PutMapping failure should NAK for retry")
	assert.Len(t, pub.IndexerCalls, 1, "indexer message was published before mapping write failed")
	assert.Len(t, pub.AccessCalls, 1, "access message was published before mapping write failed")
}

func TestHandleDataStreamSubgroupUpdate_PutMappingFailure_Permanent_ACK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sfid-proj", constants.KVMappingPrefixProjectBySFID), "proj-uid")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixService), "svc-1")
	m.Set(fmt.Sprintf("%s.svc-1", constants.KVMappingPrefixServiceDomain), "lists.example.org")

	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"

	mKey := fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup)
	m.SimulatePutError(mKey, pkgerrors.MarkPermanent(errors.New("internal server error")))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{
			"project_id": "sfid-proj",
			"parent_id":  "svc-1",
		},
		pub, m, pl)

	assert.False(t, nak, "permanent PutMapping failure should ACK (not retry)")
}

func TestHandleDataStreamSubgroupUpdate_ReadError_NAK(t *testing.T) {
	// A failed read of any mapping the handler depends on must NAK, never be
	// folded into "absent" (which would index an update as a create or skip a check).
	keys := []string{
		constants.KVMappingPrefixProjectBySFID + ".sfid-proj",
		constants.KVMappingPrefixService + ".svc-1",
		constants.KVMappingPrefixServiceDomain + ".svc-1",
		constants.KVMappingPrefixSubgroup + ".sg-1",
		constants.KVMappingPrefixSubgroupParent + ".sg-1",
		constants.KVMappingPrefixSubgroupPreviousService + ".sg-1",
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			m := mock.NewFakeMappingStore()
			m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
			m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
			pl := mock.NewFakeProjectLookup()
			pl.Slugs["proj-uid"] = "my-project"
			m.SimulateGetError(key)

			got := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
				map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"},
				&mock.SpyMessagePublisher{}, m, pl)

			assert.True(t, got)
		})
	}
}

func TestHandleDataStreamSubgroupUpdate_PutMappingFailure_Unclassified_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(constants.KVMappingPrefixProjectBySFID+".sfid-proj", "proj-uid")
	m.Set(constants.KVMappingPrefixService+".svc-1", "svc-1")
	pl := mock.NewFakeProjectLookup()
	pl.Slugs["proj-uid"] = "my-project"
	m.SimulatePutError(constants.KVMappingPrefixSubgroup+".sg-1", errors.New("internal server error"))

	got := HandleDataStreamSubgroupUpdate(context.Background(), "sg-1",
		map[string]any{"project_id": "sfid-proj", "parent_id": "svc-1"},
		&mock.SpyMessagePublisher{}, m, pl)

	assert.True(t, got, "an unclassified PutMapping failure should NAK rather than drop the event")
}

func TestHandleDataStreamSubgroupDelete_ReadError_NAK(t *testing.T) {
	// A failed read must not be mistaken for "never indexed", which would skip the
	// OpenSearch delete and tombstone a subgroup that is still indexed.
	m := mock.NewFakeMappingStore()
	mKey := constants.KVMappingPrefixSubgroup + ".sg-1"
	m.Set(mKey, "sg-1")
	m.SimulateGetError(mKey)
	pub := &mock.SpyMessagePublisher{}

	got := HandleDataStreamSubgroupDelete(context.Background(), "sg-1", pub, m)

	assert.True(t, got)
	assert.Empty(t, pub.IndexerCalls)
}

func TestHandleDataStreamSubgroupDelete_HappyPath_ACKAndTombstones(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup), "sg-1")
	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamSubgroupDelete(context.Background(), "sg-1", pub, m)

	assert.False(t, nak)
	assert.Len(t, pub.IndexerCalls, 1)
	assert.Equal(t, constants.IndexGroupsIOMailingListSubject, pub.IndexerCalls[0].Subject)
	assert.Len(t, pub.AccessCalls, 1)
	assert.Equal(t, fgaconstants.GenericDeleteAccessSubject, pub.AccessCalls[0].Subject)

	assert.True(t, m.IsTombstoned(context.Background(),
		fmt.Sprintf("%s.sg-1", constants.KVMappingPrefixSubgroup)))
}

func TestTransformV1ToGrpsIOMailingList_VisibilityMapping(t *testing.T) {
	tests := []struct {
		name               string
		visibility         any
		wantPublic         bool
		wantAudienceAccess string
	}{
		{"lowercase public", "public", true, "public"},
		{"mixed-case Public", "Public", true, "public"},
		{"uppercase PUBLIC", "PUBLIC", true, "public"},
		{"padded public is unrecognized", " Public ", false, " public "},
		{"approval_required", "approval_required", false, "approval_required"},
		{"uppercase APPROVAL_REQUIRED", "APPROVAL_REQUIRED", false, "approval_required"},
		{"invite_only", "invite_only", false, "invite_only"},
		{"mixed-case Invite_Only", "Invite_Only", false, "invite_only"},
		{"private", "private", false, "approval_required"},
		{"uppercase PRIVATE", "PRIVATE", false, "approval_required"},
		{"custom", "custom", false, "custom"},
		{"uppercase CUSTOM", "CUSTOM", false, "custom"},
		{"missing visibility", nil, false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := map[string]any{}
			if tt.visibility != nil {
				data["visibility"] = tt.visibility
			}

			list := transformV1ToGrpsIOMailingList("sg-1", data)

			assert.Equal(t, tt.wantPublic, list.Public)
			assert.Equal(t, tt.wantAudienceAccess, list.AudienceAccess)
			if tt.visibility == "PUBLIC" {
				assert.Contains(t, list.Tags(), "audience_access:public")
				assert.NotContains(t, list.Tags(), "audience_access:PUBLIC")
			}
		})
	}
}

func TestTransformV1ToGrpsIOMailingList_CommitteeFilters(t *testing.T) {
	data := map[string]any{
		"committee":              "committee-uid-1",
		"committee_filters":      []any{"Voting Rep"},
		"committee_role_filters": []any{"Chair", "Vice Chair"},
		"sync_mode":              "auto_c_to_ml",
	}

	list := transformV1ToGrpsIOMailingList("sg-1", data)

	require.Len(t, list.Committees, 1)
	assert.Equal(t, "committee-uid-1", list.Committees[0].UID)
	assert.Equal(t, []string{"Voting Rep"}, list.Committees[0].AllowedVotingStatuses)
	assert.Equal(t, []string{"Chair", "Vice Chair"}, list.Committees[0].CommitteeRoleFilters)
	assert.Equal(t, "auto_c_to_ml", list.Committees[0].SyncMode)
}

func TestTransformV1ToGrpsIOMailingList_NoSyncMode_EmptyString(t *testing.T) {
	data := map[string]any{
		"committee": "committee-uid-1",
	}

	list := transformV1ToGrpsIOMailingList("sg-1", data)

	require.Len(t, list.Committees, 1)
	assert.Empty(t, list.Committees[0].SyncMode)
}
