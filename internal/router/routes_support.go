package router

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/support"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// Amazon's login and final redirect cannot attach workspace bearer headers.
// They set only an encrypted one-use envelope; completion still requires login.
func registerMerchantReturns(r *gin.Engine) { support.RegisterAmazonReturns(r) }

// WeKnora workspace and Chatwoot account must both authorize each request.
// Never enable this route for machine principals or shared-resource grants.
func registerSupportRoutes(v1 *gin.RouterGroup, p RouterParams, g *rbacGuards) {
	auth := func(ctx context.Context) (support.Actor, bool) {
		actor := types.CallerFromContext(ctx)
		if actor.UserID == "" || actor.TenantID == 0 || types.IsSyntheticUserID(actor.UserID) || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb || p.TenantMemberService == nil {
			return support.Actor{}, false
		}
		if _, apiKey := types.TenantAPIKeyScopeFromContext(ctx); apiKey {
			return support.Actor{}, false
		}
		member, err := p.TenantMemberService.GetMembership(ctx, actor.UserID, actor.TenantID)
		if err != nil || member == nil || member.UserID != actor.UserID || member.TenantID != actor.TenantID || member.Status != types.TenantMemberStatusActive || !member.Role.IsValid() {
			return support.Actor{}, false
		}
		return support.Actor{Tenant: actor.TenantID, User: actor.UserID, Writer: member.Role.HasPermission(types.TenantRoleContributor)}, true
	}
	kb := supportKnowledge{p.KBService, p.ChunkService, p.KnowledgeService, p.SessionService}
	service := support.New(strings.TrimSpace(os.Getenv("WEKNORA_CHATWOOT_CONFIG")), p.SupportDB, auth, kb)
	if p.ModelService != nil {
		service.SetCompleter(supportLLM{models: p.ModelService})
	}
	service.Register(v1, g.Viewer(), g.Contributor())
}

type supportLLM struct {
	models interfaces.ModelService
}

func (l supportLLM) Complete(ctx context.Context, modelID, systemPrompt, userPrompt string) (string, bool) {
	tenant := types.CallerFromContext(ctx).TenantID
	if l.models == nil || modelID == "" || tenant == 0 {
		return "", false
	}
	cctx, cancel := context.WithTimeout(privateSearch(ctx), 12*time.Second)
	defer cancel()
	chosen, err := l.models.GetModelByID(cctx, modelID)
	if err != nil || chosen == nil || chosen.ID != modelID || chosen.TenantID != tenant ||
		chosen.Type != types.ModelTypeKnowledgeQA || chosen.Status != types.ModelStatusActive {
		return "", false
	}
	client, err := l.models.GetChatModel(cctx, modelID)
	if err != nil || client == nil {
		return "", false
	}
	resp, err := client.Chat(cctx, []chat.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}, &chat.ChatOptions{Temperature: 0.2, MaxTokens: 900})
	if err != nil || resp == nil || strings.TrimSpace(resp.Content) == "" {
		return "", false
	}
	return resp.Content, true
}

type supportKnowledge struct {
	bases     interfaces.KnowledgeBaseService
	chunks    interfaces.ChunkService
	documents interfaces.KnowledgeService
	sessions  interfaces.SessionService
}

var errSupportKnowledge = errors.New("knowledge is not available to this binding")

// SearchKnowledge logs the query with its request-scoped logger in the normal
// knowledge UI. Customer requests use a private logger and no QA session.
func privateSearch(ctx context.Context) context.Context {
	sink := logrus.New()
	sink.SetOutput(io.Discard)
	return context.WithValue(ctx, types.LoggerContextKey, logrus.NewEntry(sink))
}
func (k supportKnowledge) allowed(ctx context.Context, g support.Grant, id string) (*types.KnowledgeBase, error) {
	if !slices.Contains(g.KnowledgeBases, id) || g.TenantID != types.CallerFromContext(ctx).TenantID {
		return nil, errSupportKnowledge
	}
	kb, err := k.bases.GetKnowledgeBaseByID(ctx, id)
	if err != nil || kb == nil || kb.TenantID != g.TenantID || kb.ID != id {
		return nil, errSupportKnowledge
	}
	// Cross-space shares are deliberately excluded for a store-bound search.
	if err = access.AuthorizeKBAccess(ctx, nil, []*types.KnowledgeBase{kb}); err != nil {
		return nil, errSupportKnowledge
	}
	return kb, nil
}

func (k supportKnowledge) Source(ctx context.Context, g support.Grant, id string) (*support.Article, error) {
	ctx = privateSearch(ctx)
	chunk, err := k.chunks.GetChunkByID(ctx, id)
	if err != nil || chunk == nil || chunk.ID != id || !chunk.IsEnabled || chunk.TenantID != g.TenantID {
		return nil, errSupportKnowledge
	}
	kb, err := k.allowed(ctx, g, chunk.KnowledgeBaseID)
	if err != nil {
		return nil, err
	}
	doc, err := k.documents.GetKnowledgeByID(ctx, chunk.KnowledgeID)
	if err != nil || doc == nil || doc.ID != chunk.KnowledgeID || doc.TenantID != g.TenantID || doc.KnowledgeBaseID != kb.ID || doc.EnableStatus != "enabled" || doc.ParseStatus != types.ParseStatusCompleted {
		return nil, errSupportKnowledge
	}
	title := doc.Title
	if title == "" {
		title = doc.FileName
	}
	source := &support.Article{ChunkID: id, DocumentID: doc.ID, KBID: kb.ID, KBName: kb.Name, Title: title, Content: chunk.Content, Index: chunk.ChunkIndex}
	if len(chunk.SourceLocators) > 0 {
		source.Page = chunk.SourceLocators[0].Page
	}
	return source, nil
}

func (k supportKnowledge) Search(ctx context.Context, g support.Grant, query string) ([]support.Article, error) {
	ctx = privateSearch(ctx)
	ids := make([]string, 0, len(g.KnowledgeBases))
	for _, id := range g.KnowledgeBases {
		if _, err := k.allowed(ctx, g, id); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, errSupportKnowledge
	}
	result, err := k.sessions.SearchKnowledge(ctx, ids, nil, nil, query, &types.KnowledgeSearchOptions{MatchCount: 5})
	if err != nil || result == nil {
		return nil, errSupportKnowledge
	}
	var out []support.Article
	seen := map[string]bool{}
	for _, r := range result.Results {
		if r == nil || r.ID == "" || seen[r.ID] || r.KnowledgeBaseID != "" && !slices.Contains(ids, r.KnowledgeBaseID) {
			continue
		}
		seen[r.ID] = true
		// Fetch the exact indexed chunk rather than returning unverified surrounding
		// text or a merged excerpt from another document.
		source, e := k.Source(ctx, g, r.ID)
		if e != nil || !slices.Contains(ids, source.KBID) || r.KnowledgeID != "" && source.DocumentID != r.KnowledgeID || r.KnowledgeBaseID != "" && source.KBID != r.KnowledgeBaseID {
			continue
		}
		if body := []rune(source.Content); len(body) > 320 {
			source.Content = string(body[:320]) + "…"
		}
		out = append(out, *source)
		if len(out) == 5 {
			break
		}
	}
	return out, nil
}
