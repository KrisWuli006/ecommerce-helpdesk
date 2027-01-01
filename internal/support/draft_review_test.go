package support

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func previewForTest(t *testing.T, f *fixture) copilotResult {
	t.Helper()
	response := f.do("POST", conv+"/copilot", "", gin.H{"mode": "draft", "revision": f.rev(t)})
	require.Equal(t, 200, response.Code, response.Body.String())
	var out struct{ Data copilotResult }
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &out))
	return out.Data
}
func TestComposerRechecksBeforeInsertion(t *testing.T) {
	f := queueFixture(t)
	f.handler = demoHistory("Exchange jacket: "+demoID, "outdoor@shops.example", "Channel::Email")
	kb := withKB(f)
	article := kb.refs["a"]
	article.Content = "换货条件：签收后 14 天内，仅试穿、未水洗，吊牌和包装完整可申请换货。"
	kb.refs["a"] = article
	editCase(t, f, 0, "pending", "packaging")
	p := previewForTest(t, f)
	require.True(t, p.Grounded)
	require.Equal(t, []string{"packaging"}, p.Pending)
	require.Len(t, p.Evidence, 1)
	require.Len(t, p.Review.Sources, 1)
	require.False(t, p.Review.OrderChecked)
	require.Contains(t, p.Draft, "14 days")
	review := func(r draftReview, status int, code string) {
		t.Helper()
		response := f.do("POST", conv+"/copilot/review", "", r)
		require.Equal(t, status, response.Code, response.Body.String())
		if status == 200 {
			require.JSONEq(t, `{"success":true,"data":{"current":true}}`, response.Body.String())
		} else {
			require.Contains(t, response.Body.String(), code)
		}
	}
	review(p.Review, 200, "")
	invalidReq := p.Review
	invalidReq.Revision = strings.Repeat("0", 64)
	review(invalidReq, 409, "CONVERSATION_CHANGED")
	invalidReq = p.Review
	invalidReq.Sources = append(invalidReq.Sources, invalidReq.Sources[0])
	review(invalidReq, 400, "INVALID_INPUT")
	edited := article
	edited.Content = "新版只支持到店换货。"
	kb.refs["a"] = edited
	review(p.Review, 409, "SOURCE_CHANGED")
	delete(kb.refs, "a")
	review(p.Review, 409, "SOURCE_CHANGED")
	kb.refs["a"] = article
	editCase(t, f, 1, "done", "packaging")
	review(p.Review, 409, "MEMORY_CHANGED")
	fresh := previewForTest(t, f)
	require.Empty(t, fresh.Pending)
	check := f.do("POST", conv+"/amazon/order", "", gin.H{"revision": f.rev(t)})
	require.Equal(t, 200, check.Code)
	fresh = previewForTest(t, f)
	require.True(t, fresh.Review.OrderChecked)
	require.Contains(t, fresh.Draft, "1001")
	review(fresh.Review, 200, "")
	require.NoError(t, f.db.Model(&caseAnchor{}).Where("slot = ?", "order").Update("created_at", time.Now().UTC().Add(-31*time.Minute)).Error)
	review(fresh.Review, 409, "ORDER_RECHECK_REQUIRED")
	f.actor.Writer = false
	require.Equal(t, 403, f.do("POST", conv+"/copilot/review", "", fresh.Review).Code)
	require.Zero(t, f.writes.Load())
}
func TestPreviewRecheckDoesNotInvokeTheModelAgain(t *testing.T) {
	f := setup(t)
	withKB(f)
	model := &fakeCompleter{ok: true, reply: `{"draft":"I'll check your return request.","translation":"我会核实您的退货申请。"}`}
	f.api.SetCompleter(model)
	previewForTest(t, f)
	require.Zero(t, model.calls, "configured workspace models do not opt a store in")
	f.document.Bindings[0].CopilotModelID = "local-chat"
	f.save(t)
	result := previewForTest(t, f)
	require.Equal(t, "local-chat", model.id)
	require.Equal(t, 1, model.calls)
	for range 2 {
		require.Equal(t, 200, f.do("POST", conv+"/copilot/review", "", result.Review).Code)
	}
	require.Equal(t, 1, model.calls)
	require.Equal(t, 400, f.do("POST", conv+"/copilot/review", "", gin.H{"draft": "extra"}).Code)
	require.Zero(t, f.writes.Load())
}

func TestChangedIncomingBodyExpiresDraftEvenIfLatestEventIsOutgoing(t *testing.T) {
	f := queueFixture(t)
	f.handler = demoHistory("Can I exchange it?", "outdoor@shops.example", "Channel::Email")
	preview := previewForTest(t, f)
	f.handler = demoHistory("Actually I need an invoice", "outdoor@shops.example", "Channel::Email")
	require.Equal(t, preview.Review.Revision, f.rev(t))
	check := f.do("POST", conv+"/copilot/review", "", preview.Review)
	require.Equal(t, 409, check.Code)
	require.Contains(t, check.Body.String(), "CONVERSATION_CHANGED")
	require.Zero(t, f.writes.Load())
}

func TestModelEditingIsLimitedToExplicitStoreAndOperatorText(t *testing.T) {
	f := queueFixture(t)
	f.handler = demoHistory("Sensitive buyer request "+demoID, "outdoor@shops.example", "Channel::Email")
	f.document.Bindings[0].CopilotModelID = "approved"
	f.save(t)
	require.Equal(t, 200, f.do("POST", conv+"/amazon/order", "", gin.H{"revision": f.rev(t)}).Code)
	model := &fakeCompleter{ok: true, reply: `{"draft":"Here is an edited note."}`}
	f.api.SetCompleter(model)
	edit := gin.H{"mode": "rewrite", "draft": "Please check the tags. buyer@example.org 13800001111 " + demoID, "revision": f.rev(t)}
	response := f.do("POST", conv+"/copilot", "", edit)
	require.Equal(t, 200, response.Code)
	require.Contains(t, model.prompt, "Please check the tags.")
	for _, term := range []string{"Sensitive buyer", "checked_order_suffix", "buyer_message", "buyer@example.org", "13800001111", demoID} {
		require.NotContains(t, model.prompt, term)
	}
	require.Equal(t, "approved", model.id)
	require.NotContains(t, response.Body.String(), "approved")
	edit["copilot_model_id"] = "other"
	require.Equal(t, 400, f.do("POST", conv+"/copilot", "", edit).Code)
	require.Equal(t, 1, model.calls)
	require.Zero(t, f.writes.Load())
}

func TestIncompleteLocalTranslationIsNotAnInsertableReply(t *testing.T) {
	f := setup(t)
	for _, draft := range []string{"您好，这款已经停产，请勿寄回。", "Please do not return this exchange by mail."} {
		response := f.do("POST", conv+"/copilot", "", gin.H{"revision": f.rev(t), "mode": "translate", "draft": draft})
		require.Equal(t, 422, response.Code)
		require.Contains(t, response.Body.String(), "TRANSLATION_UNAVAILABLE")
	}
	require.Zero(t, f.writes.Load())
}
