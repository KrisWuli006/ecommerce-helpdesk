package router

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/support"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type supportTestBase struct {
	interfaces.KnowledgeBaseService
}

func (supportTestBase) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	tenant := uint64(7)
	if id == "foreign" {
		tenant = 8
	}
	return &types.KnowledgeBase{ID: id, TenantID: tenant, Name: "Store A"}, nil
}

type supportTestChunk struct{ interfaces.ChunkService }

func (supportTestChunk) GetChunkByID(_ context.Context, id string) (*types.Chunk, error) {
	kb := "allowed"
	if id == "unbound" {
		kb = "another"
	}
	if id == "foreign" {
		kb = "foreign"
	}
	return &types.Chunk{ID: id, KnowledgeBaseID: kb, TenantID: 7, KnowledgeID: "doc", Content: "text", IsEnabled: id != "disabled"}, nil
}

type supportTestDocument struct{ interfaces.KnowledgeService }

func (supportTestDocument) GetKnowledgeByID(_ context.Context, id string) (*types.Knowledge, error) {
	return &types.Knowledge{ID: id, TenantID: 7, KnowledgeBaseID: "allowed", EnableStatus: "enabled", ParseStatus: types.ParseStatusCompleted}, nil
}

type supportTestSearch struct {
	interfaces.SessionService
	seen []string
}

func (s *supportTestSearch) SearchKnowledge(ctx context.Context, kb, docs []string, _ []types.TagScope, _ string, _ *types.KnowledgeSearchOptions) (*types.RetrievalResult, error) {
	s.seen = kb
	return &types.RetrievalResult{Results: []*types.SearchResult{{ID: "chunk", KnowledgeID: "doc", KnowledgeBaseID: "allowed", Content: "untrusted merged result"}, {ID: "chunk"}, {ID: "unbound"}, {ID: "disabled"}, {ID: "foreign"}}}, nil
}
func TestSupportScopedRetrievalAndDocumentValidation(t *testing.T) {
	search := &supportTestSearch{}
	k := supportKnowledge{supportTestBase{}, supportTestChunk{}, supportTestDocument{}, search}
	g := support.Grant{Binding: support.Binding{TenantID: 7, KnowledgeBases: []string{"allowed", "foreign"}}}
	ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 7, UserID: "operator", Role: types.TenantRoleViewer})
	result, err := k.Search(ctx, g, "support")
	require.NoError(t, err)
	require.Equal(t, []string{"allowed"}, search.seen)
	require.Len(t, result, 1)
	require.Equal(t, "text", result[0].Content)
	for _, id := range []string{"disabled", "unbound", "foreign"} {
		_, err = k.Source(ctx, g, id)
		require.Error(t, err)
	}
	g.KnowledgeBases = nil
	search.seen = nil
	_, err = k.Search(ctx, g, "no fallback")
	require.Error(t, err)
	require.Nil(t, search.seen)
}

type supportModels struct {
	interfaces.ModelService
	model  *types.Model
	opened []string
}

func (m *supportModels) GetModelByID(_ context.Context, _ string) (*types.Model, error) {
	return m.model, nil
}
func (m *supportModels) GetChatModel(_ context.Context, id string) (chat.Chat, error) {
	m.opened = append(m.opened, id)
	return nil, nil
}

func TestSupportModelNeverFallsThroughToAnotherTenantOrDefault(t *testing.T) {
	ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 7, UserID: "agent"})
	service := &supportModels{}
	l := supportLLM{models: service}
	for _, model := range []*types.Model{
		nil,
		{ID: "other", TenantID: 7, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive, IsDefault: true},
		{ID: "store", TenantID: 8, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive},
		{ID: "store", TenantID: 7, Type: types.ModelTypeEmbedding, Status: types.ModelStatusActive},
		{ID: "store", TenantID: 7, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusDownloading},
	} {
		service.model = model
		_, ok := l.Complete(ctx, "store", "", "")
		require.False(t, ok)
	}
	require.Empty(t, service.opened)
	service.model = &types.Model{ID: "store", TenantID: 7, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}
	l.Complete(ctx, "store", "", "")
	require.Equal(t, []string{"store"}, service.opened)
}
