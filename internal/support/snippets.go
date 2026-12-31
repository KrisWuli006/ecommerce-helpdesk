package support

import (
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// Canned responses live at the upstream account level, not the inbox level.
// Require both a per-binding allowlist AND the current agent's visibility.
// Never forward upstream attachment URLs or an unresolved template.
type snippet struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type upstreamSnippet struct {
	Account    int64      `json:"account_id"`
	Code       string     `json:"short_code"`
	Content    string     `json:"content"`
	Visibility string     `json:"visibility"`
	Files      []struct{} `json:"files"`
}

func projectSnippets(g Grant, raw []upstreamSnippet) []snippet {
	allowed := make(map[string]bool, len(g.SnippetCodes))
	for _, code := range g.SnippetCodes {
		allowed[code] = true
	}
	valid := make(map[string]string)
	for _, row := range raw {
		body := strings.TrimSpace(row.Content)
		if !allowed[row.Code] || row.Account != g.AccountID || len(row.Files) != 0 ||
			row.Visibility != "shared" && row.Visibility != "personal" || body == "" || utf8.RuneCountInString(body) > 2000 ||
			strings.Contains(body, "{{") || strings.Contains(body, "{%") || strings.ContainsAny(body, "<>\x00") {
			continue
		}
		valid[row.Code] = body
	}
	out := make([]snippet, 0, len(valid))
	for _, code := range g.SnippetCodes {
		if value, ok := valid[code]; ok {
			out = append(out, snippet{Code: code, Text: value})
		}
	}
	return out
}

func (a *API) snippets(c *gin.Context, s *session, id int64) error {
	if !s.grant.Reply && !s.grant.AmazonReview {
		return forbidden
	}
	ctx := c.Request.Context()
	chat, err := s.detail(ctx, id)
	if err != nil {
		return err
	}
	if !chat.CanReply && !chat.CanDraft {
		return forbidden
	}
	var collection []upstreamSnippet
	if len(s.grant.SnippetCodes) > 0 {
		if err = s.call(ctx, s.accountURL()+"/canned_responses", nil, &collection); err != nil {
			return err
		}
		if collection == nil {
			return malformed
		}
	}
	respond(c, projectSnippets(s.grant, collection))
	return nil
}
