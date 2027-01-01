package support

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type copilotKBStub struct {
	queries  []string
	articles map[string]Article
}

func (k *copilotKBStub) Search(_ context.Context, _ Grant, q string) ([]Article, error) {
	k.queries = append(k.queries, q)
	var out []Article
	for _, a := range k.articles {
		out = append(out, a)
	}
	return out, nil
}

func (k *copilotKBStub) Source(_ context.Context, _ Grant, id string) (*Article, error) {
	a, ok := k.articles[id]
	if !ok {
		return nil, denied
	}
	cp := a
	return &cp, nil
}

type fakeCompleter struct {
	reply  string
	ok     bool
	calls  int
	id     string
	prompt string
}

func (f *fakeCompleter) Complete(_ context.Context, modelID, _, user string) (string, bool) {
	f.calls++
	f.id, f.prompt = modelID, user
	return f.reply, f.ok
}

func TestSearchAnnotatesEcommerceSpecsAndCategory(t *testing.T) {
	f := setup(t)
	kb := &copilotKBStub{
		articles: map[string]Article{
			"c-exchange": {
				ChunkID:    "c-exchange",
				DocumentID: "doc-1",
				KBID:       "kb-1",
				KBName:     "青岚户外 · 售后知识",
				Title:      "防风外套换货与运费说明",
				Content:    "换货条件：签收后 7 天内，仅试穿、未水洗，吊牌和包装完整，不影响二次销售的防风外套可申请换货。尺码不合适等个人原因换货，寄回运费由买家承担，换出商品的运费由店铺承担。",
			},
		},
	}
	f.api.knowledge = kb
	w := f.do("POST", conv+"/search", "", map[string]string{"query": "Can I exchange size? 13800001111"})
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NotEmpty(t, kb.queries)
	require.Contains(t, kb.queries[0], "换货")
	require.NotContains(t, kb.queries[0], "13800001111")

	var out struct{ Data []Article }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	require.Len(t, out.Data, 1)
	require.Equal(t, "exchange_return", out.Data[0].Category)
	require.NotEmpty(t, out.Data[0].Specs)
	require.Zero(t, f.writes.Load())
}

func TestCopilotGroundedDraftRewriteAndTranslateNeverWritesUpstream(t *testing.T) {
	f := setup(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/messages") && r.Method == "GET" {
			_, _ = w.Write([]byte(`{"payload":[{"id":5,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content":"I tried on my jacket once. Can I exchange it for a smaller size? Who pays for return shipping?","content_type":"text","sender":{"name":"Casey M."}}]}`))
			return true
		}
		return false
	}
	f.api.knowledge = &copilotKBStub{
		articles: map[string]Article{
			"c-jacket": {
				ChunkID:    "c-jacket",
				DocumentID: "doc-1",
				KBID:       "kb-1",
				KBName:     "青岚户外 · 售后知识",
				Title:      "防风外套换货与运费说明",
				Content:    "换货条件：签收后 7 天内，仅试穿、未水洗，吊牌和包装完整，不影响二次销售的防风外套可申请换货。寄回运费由买家承担，换出商品的运费由店铺承担。",
			},
			"c-size": {
				ChunkID:    "c-size",
				DocumentID: "doc-2",
				KBID:       "kb-1",
				KBName:     "青岚户外 · 售后知识",
				Title:      "山岚系列 · 外套尺码与洗护",
				Content:    "山岚轻量防风外套为宽松版型。M 码胸围 112 厘米，衣长 68 厘米；L 码胸围 116 厘米，衣长 70 厘米。",
			},
		},
	}

	rev := f.rev(t)
	w := f.do("POST", conv+"/copilot", "", map[string]any{
		"revision":    rev,
		"mode":        "draft",
		"tone":        "warm",
		"target_lang": "auto",
	})
	require.Equal(t, 200, w.Code, w.Body.String())

	var draftOut struct{ Data copilotResult }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &draftOut))
	require.Equal(t, "en", draftOut.Data.TargetLang)
	require.True(t, draftOut.Data.Grounded)
	require.Equal(t, "kb-grounded", draftOut.Data.Engine)
	require.Contains(t, draftOut.Data.Draft, "7 days")
	require.Contains(t, draftOut.Data.Draft, "buyer")
	require.NotContains(t, draftOut.Data.Draft, "invoices")
	require.Contains(t, draftOut.Data.Translation, "签收后 7 天内")
	require.NotEmpty(t, draftOut.Data.Specs)
	require.Zero(t, f.writes.Load())

	// Translate Chinese operator draft to English
	tw := f.do("POST", conv+"/copilot", "", map[string]any{
		"revision":    rev,
		"mode":        "translate",
		"tone":        "professional",
		"target_lang": "en",
		"draft":       "您好，签收后 7 天内仅试穿、未水洗、吊牌和原包装完整可申请换货，寄回运费由买家承担。",
	})
	require.Equal(t, 200, tw.Code, tw.Body.String())
	var transOut struct{ Data copilotResult }
	require.NoError(t, json.Unmarshal(tw.Body.Bytes(), &transOut))
	require.Contains(t, transOut.Data.Draft, "within 7 days of delivery")
	require.Contains(t, transOut.Data.Draft, "return shipping is covered by the buyer")

	// LLM path falls back cleanly if unavailable or uses structured LLM response when active.
	llm := &fakeCompleter{reply: `{"draft":"Hello Casey, you may exchange within 7 days.","translation":"您好 Casey，您可在 7 天内换货。"}`, ok: true}
	f.api.SetCompleter(llm)
	f.document.Bindings[0].CopilotModelID = "selected-model"
	f.save(t)
	rev = f.rev(t)
	lw := f.do("POST", conv+"/copilot", "", map[string]any{
		"revision":    rev,
		"mode":        "draft",
		"tone":        "concise",
		"target_lang": "en",
	})
	require.Equal(t, 200, lw.Code, lw.Body.String())
	var llmOut struct{ Data copilotResult }
	require.NoError(t, json.Unmarshal(lw.Body.Bytes(), &llmOut))
	require.Equal(t, "llm+kb", llmOut.Data.Engine)
	require.Equal(t, "Hello Casey, you may exchange within 7 days.", llmOut.Data.Draft)
	require.Equal(t, 1, llm.calls)
	require.Zero(t, f.writes.Load())

	// Stale revision or readonly viewer is rejected.
	require.Equal(t, 409, f.do("POST", conv+"/copilot", "", map[string]any{
		"revision": strings.Repeat("0", 64),
		"mode":     "draft",
	}).Code)
	f.actor.Writer = false
	require.Equal(t, 403, f.do("POST", conv+"/copilot", "", map[string]any{
		"revision": rev,
		"mode":     "draft",
	}).Code)
}

func TestScopedSearchPreservesPlainQueryForSimpleMock(t *testing.T) {
	// Ensure existing query redaction contract works without adding noise when no EN terms exist.
	require.Equal(t, "换货", crossLingualQuery("换货 13800001111 user@example.org"))
}

func TestOfflineDraftOnlyUsesExactStoreTerms(t *testing.T) {
	for _, text := range []string{
		"只有门店自提，不提供免费上门取件。", "可申请换货但不提供免费取件。", "尺码请参考图片，不接受换货。",
	} {
		zh, en := composeGroundedReply("lamp exchange size", "warm", "", []Article{{Title: "月白台灯 换货 尺码", Content: text}})
		for _, word := range []string{"7 天", "7 days", "112", "免费", "free", "tags", "pickup"} {
			require.NotContains(t, zh+en, word)
		}
	}
	zh, en := composeGroundedReply("exchange", "concise", "", []Article{{Content: "签收后 14 天内，仅试穿、未水洗，吊牌和包装完整可申请换货。"}})
	require.Contains(t, en, "14 days")
	require.Contains(t, zh, "14 天")
	require.NotContains(t, en, "7 days")
	_, size := composeGroundedReply("chest measurement", "professional", "", []Article{{Content: "M 码胸围 106 厘米，衣长 67 厘米。"}})
	require.Contains(t, size, "106 cm")
	require.NotContains(t, size, "112 cm")
}
func TestDraftExcludesChangedPinsAndRejectsUnavailableChosenSource(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	pin := sourceCommand(t, f, 0, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	old := k.refs["a"]
	old.Content = "outdated material"
	k.refs["a"] = old
	w := f.do("POST", conv+"/copilot", "", gin.H{"revision": pin.Revision, "mode": "draft"})
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "outdated material")
	delete(k.refs, "a")
	require.Equal(t, 404, f.do("POST", conv+"/copilot", "", gin.H{"revision": pin.Revision, "mode": "draft", "chunk_id": "a"}).Code)
}

func TestExchangeTermsNeverSubstituteForReturnConditions(t *testing.T) {
	policy := []Article{{Content: "签收后 7 天内，仅试穿、未水洗，吊牌和包装完整可申请换货。寄回运费由买家承担，换出商品的运费由店铺承担。"}}
	for _, message := range []string{"I need a return label.", "A refund only, not an exchange.", "谁付退货运费？", "我不要换货，能退款吗？"} {
		zh, en := groundedClauses(message, policy)
		require.Empty(t, zh)
		require.Empty(t, en)
	}
	_, en := composeGroundedReply("exchange", "concise", "1001", policy)
	require.Contains(t, en, "We checked your order ending in 1001.")
	require.Contains(t, en, "7 days")
	require.Contains(t, en, "buyer pays")
}

func TestConciseRewriteKeepsTheLastCondition(t *testing.T) {
	for _, sample := range []string{strings.Repeat("details ", 64) + "Only if this is unused.", strings.Repeat("详情。", 100) + "仅未使用时适用。"} {
		require.Equal(t, sample, polishDraftText(sample, detectLang(sample), "concise"))
	}
}
