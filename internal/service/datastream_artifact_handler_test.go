// Copyright The Linux Foundation and each contributor to LFX.
// SPDX-License-Identifier: MIT

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/domain/model"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/internal/infrastructure/mock"
	"github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/constants"
	pkgerrors "github.com/linuxfoundation/lfx-v2-mailing-list-service/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleDataStreamArtifactUpdate_MissingGroupID_ACK(t *testing.T) {
	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{},
		&mock.SpyMessagePublisher{}, mock.NewFakeMappingStore())
	assert.False(t, nak, "missing group_id should ACK (malformed data, no retry)")
}

func TestHandleDataStreamArtifactUpdate_ParentSubgroupAbsent_NAK(t *testing.T) {
	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{"group_id": float64(42)},
		&mock.SpyMessagePublisher{}, mock.NewFakeMappingStore())
	assert.True(t, nak, "absent subgroup mapping should NAK for retry")
}

func TestHandleDataStreamArtifactUpdate_AccessCheckUsesMailingList(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-123")

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{"group_id": float64(42)},
		pub, m)

	assert.False(t, nak)
	require.Len(t, pub.IndexerCalls, 1)

	msg, ok := pub.IndexerCalls[0].Message.(*model.IndexerMessage)
	require.True(t, ok, "published message should be *model.IndexerMessage")
	require.NotNil(t, msg.IndexingConfig)

	assert.Equal(t, "groupsio_mailing_list:ml-uid-123", msg.IndexingConfig.AccessCheckObject,
		"access_check_object must reference the parent mailing list, not groupsio_artifact")
	assert.Equal(t, "groupsio_mailing_list:ml-uid-123", msg.IndexingConfig.HistoryCheckObject,
		"history_check_object must reference the parent mailing list, not groupsio_artifact")
}

func TestHandleDataStreamArtifactDelete_SendsIndexingConfig(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact), "art-1")

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamArtifactDelete(context.Background(), "art-1", pub, m)

	assert.False(t, nak)
	require.Len(t, pub.IndexerCalls, 1)

	msg, ok := pub.IndexerCalls[0].Message.(*model.IndexerMessage)
	require.True(t, ok)
	require.NotNil(t, msg.IndexingConfig, "delete must include IndexingConfig so the indexer skips ValidateObjectType")
	assert.Equal(t, "art-1", msg.IndexingConfig.ObjectID)
	assert.NotEmpty(t, msg.IndexingConfig.AccessCheckObject)
	assert.NotEmpty(t, msg.IndexingConfig.AccessCheckRelation)
	assert.NotEmpty(t, msg.IndexingConfig.HistoryCheckObject)
	assert.NotEmpty(t, msg.IndexingConfig.HistoryCheckRelation)
}

func TestHandleDataStreamArtifactDelete_NeverIndexed_ACK(t *testing.T) {
	nak := HandleDataStreamArtifactDelete(context.Background(), "art-missing",
		&mock.SpyMessagePublisher{}, mock.NewFakeMappingStore())
	assert.False(t, nak, "artifact never indexed should ACK without publishing")
}

func TestHandleDataStreamArtifactDelete_AlreadyTombstoned_ACK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	_ = m.PutTombstone(context.Background(), fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamArtifactDelete(context.Background(), "art-1", pub, m)

	assert.False(t, nak)
	assert.Empty(t, pub.IndexerCalls, "duplicate delete should ACK without publishing")
}

func TestHandleDataStreamArtifactUpdate_PutMappingFailure_Transient_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-1")
	mKey := fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact)
	m.SimulatePutError(mKey, errors.New("connection timeout"))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{"group_id": float64(42)},
		pub, m)

	assert.True(t, nak, "transient PutMapping failure should NAK for retry")
	assert.Len(t, pub.IndexerCalls, 1, "indexer message was published before mapping write failed")
}

func TestHandleDataStreamArtifactUpdate_PutMappingFailure_Permanent_ACK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-1")
	mKey := fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact)
	m.SimulatePutError(mKey, pkgerrors.MarkPermanent(errors.New("internal server error")))

	pub := &mock.SpyMessagePublisher{}
	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{"group_id": float64(42)},
		pub, m)

	assert.False(t, nak, "permanent PutMapping failure should ACK (not retry)")
}

func TestHandleDataStreamArtifactUpdate_PutMappingFailure_Unclassified_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-1")
	m.SimulatePutError(fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact), errors.New("internal server error"))

	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
		map[string]any{"group_id": float64(42)}, &mock.SpyMessagePublisher{}, m)

	assert.True(t, nak, "an unclassified PutMapping failure should NAK rather than drop the event")
}

func TestHandleDataStreamArtifactUpdate_ReadError_NAK(t *testing.T) {
	for _, key := range []string{
		fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID),
		fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact),
	} {
		t.Run(key, func(t *testing.T) {
			m := mock.NewFakeMappingStore()
			m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-1")
			m.SimulateGetError(key)
			pub := &mock.SpyMessagePublisher{}

			nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1",
				map[string]any{"group_id": float64(42)}, pub, m)

			assert.True(t, nak)
			assert.Empty(t, pub.IndexerCalls)
		})
	}
}

func TestHandleDataStreamArtifactDelete_ReadError_NAK(t *testing.T) {
	m := mock.NewFakeMappingStore()
	mKey := fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact)
	m.Set(mKey, "art-1")
	m.SimulateGetError(mKey)
	pub := &mock.SpyMessagePublisher{}

	nak := HandleDataStreamArtifactDelete(context.Background(), "art-1", pub, m)

	assert.True(t, nak)
	assert.Empty(t, pub.IndexerCalls, "no delete may be published when the prior state is unknown")
}

func TestHandleDataStreamArtifactDelete_TombstoneFailure_NAK(t *testing.T) {
	mKey := fmt.Sprintf("%s.art-1", constants.KVMappingPrefixArtifact)
	tests := []struct {
		name  string
		setup func(m *mock.FakeMappingStore)
	}{
		{name: "after a published delete", setup: func(m *mock.FakeMappingStore) { m.Set(mKey, "art-1") }},
		{name: "never indexed", setup: func(*mock.FakeMappingStore) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mock.NewFakeMappingStore()
			tt.setup(m)
			m.SimulateTombstoneError(mKey, errors.New("boom"))

			nak := HandleDataStreamArtifactDelete(context.Background(), "art-1", &mock.SpyMessagePublisher{}, m)

			assert.True(t, nak, "an unwritten tombstone must be retried so a replayed PUT cannot re-index the artifact")
		})
	}
}

// artifactIndexerMessage runs an artifact update through the handler with the parent mailing list known
// and returns the indexer message it published.
func artifactIndexerMessage(t *testing.T, data map[string]any) *model.IndexerMessage {
	t.Helper()
	m := mock.NewFakeMappingStore()
	m.Set(fmt.Sprintf("%s.42", constants.KVMappingPrefixSubgroupByGroupID), "ml-uid-123")
	pub := &mock.SpyMessagePublisher{}

	nak := HandleDataStreamArtifactUpdate(context.Background(), "art-1", data, pub, m)

	require.False(t, nak)
	require.Len(t, pub.IndexerCalls, 1)
	msg, ok := pub.IndexerCalls[0].Message.(*model.IndexerMessage)
	require.True(t, ok, "published message should be *model.IndexerMessage")
	return msg
}

func TestHandleDataStreamArtifactUpdate_RenamedArtifactIsIndexedUnderItsName(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{"group_id": float64(42), "filename": "minutes.pdf", "name": "Agenda"})

	data, ok := msg.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "Agenda", data["name"])
	assert.Equal(t, "minutes.pdf", data["filename"], "the original filename is kept")
	assert.Equal(t, "Agenda", msg.IndexingConfig.SortName)
	assert.Equal(t, []string{"Agenda", "minutes.pdf"}, msg.IndexingConfig.NameAndAliases)
	assert.NotContains(t, msg.Tags, model.DeletedTag)
}

func TestHandleDataStreamArtifactUpdate_SoftDeletedArtifactStaysIndexedAndTagged(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{
		"group_id":   float64(42),
		"filename":   "minutes.pdf",
		"deleted_at": "2026-12-09T10:00:00Z",
		"deleted_by": map[string]any{"id": "u1", "username": "writer", "email": "writer@example.org"},
	})

	assert.NotEqual(t, model.ActionDeleted, msg.Action, "a soft delete is an update: the artifact is not removed from the index")
	assert.Contains(t, msg.Tags, "deleted:true")
	assert.Contains(t, msg.IndexingConfig.Tags, "deleted:true")
	assert.Equal(t, "groupsio_mailing_list:ml-uid-123", msg.IndexingConfig.AccessCheckObject, "access is unchanged")
	data, ok := msg.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "2026-12-09T10:00:00Z", data["deleted_at"])
	assert.Equal(t, map[string]any{"id": "u1", "username": "writer"}, data["deleted_by"], "the email is not indexed")
}

func TestHandleDataStreamArtifactUpdate_UnparsableDeletedAtIsStillADelete(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{"group_id": float64(42), "deleted_at": "not a date"})

	assert.Contains(t, msg.Tags, model.DeletedTag, "an unreadable deleted_at fails closed")
}

func TestHandleDataStreamArtifactUpdate_MessageIDsAreIndexed(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{
		"group_id":               float64(42),
		"filename":               "deck.pdf",
		"message_ids":            []any{float64(1001), float64(1002)},
		"last_posted_message_id": float64(1002),
	})

	data, ok := msg.Data.(map[string]any)
	require.True(t, ok)
	// The indexed document is JSON, so the IDs read back as numbers.
	assert.Equal(t, []any{float64(1001), float64(1002)}, data["message_ids"])
	assert.Equal(t, float64(1002), data["last_posted_message_id"])
}

func TestHandleDataStreamArtifactUpdate_LargeAndMsgpackMessageIDsAreIndexed(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{
		"group_id":               float64(42),
		"filename":               "deck.pdf",
		"message_ids":            []any{int64(1001), uint64(9223372036854775808)},
		"last_posted_message_id": "9223372036854775808",
	})

	data, ok := msg.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{float64(1001), float64(9223372036854775808)}, data["message_ids"])
	assert.Equal(t, float64(9223372036854775808), data["last_posted_message_id"], "above int64 max still indexes")
}

func TestHandleDataStreamArtifactUpdate_NoMessageIDsStaysOmitted(t *testing.T) {
	msg := artifactIndexerMessage(t, map[string]any{"group_id": float64(42), "filename": "deck.pdf", "last_posted_message_id": float64(0)})

	data, ok := msg.Data.(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, data, "message_ids")
	assert.NotContains(t, data, "last_posted_message_id", "a zero ID is not a message")
}

func TestArtifactUserFromMap(t *testing.T) {
	t.Run("reads the nested user", func(t *testing.T) {
		got := artifactUserFromMap(map[string]any{"deleted_by": map[string]any{"id": "1", "username": "writer", "name": "A Writer", "email": "w@example.org", "profile_picture": "p"}}, "deleted_by")
		assert.Equal(t, &model.ArtifactUser{ID: "1", Username: "writer"}, got, "only id and username are kept")
	})
	t.Run("nil when the key is absent, not a map, or carries no values", func(t *testing.T) {
		assert.Nil(t, artifactUserFromMap(map[string]any{}, "deleted_by"))
		assert.Nil(t, artifactUserFromMap(map[string]any{"deleted_by": "writer"}, "deleted_by"))
		assert.Nil(t, artifactUserFromMap(map[string]any{"deleted_by": map[string]any{"username": ""}}, "deleted_by"))
	})
}
