package support

import (
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

// This is a retrieval plan, not a prompt assembled from customer text.
// A buyer cannot cause a tool invocation, select a KB, or inject instructions
// by writing a message. Only agent-selected topics and tasks become queries.
var topicTerms = map[string][2]string{
	"exchange": {"换货条件", "exchange policy"},
	"return":   {"退货退款", "return and refund"},
	"shipping": {"物流配送", "shipping and delivery"},
	"product":  {"商品使用 尺码", "product details and sizing"},
	"invoice":  {"发票", "invoice"},
}
var recallTerms = map[string][2]string{
	"product_specs":   {"商品规格 尺码", "product specifications and sizing"},
	"invoice_details": {"发票开具条件", "invoice eligibility and instructions"},
	"delivery":        {"签收时间 退换期限", "delivery date exchange window"},
	"packaging":       {"退换货 包装 吊牌", "return packaging tags"},
	"return_fee":      {"换货 寄回运费", "exchange return postage"},
	"replacement":     {"换货 库存 补发", "replacement availability"},
	"follow_up":       {"售后 跟进", "after-sales follow-up"},
}

type recalledContext struct {
	Query   string    `json:"query"`
	Pinned  []Article `json:"pinned"`
	Matches []Article `json:"matches"`
	Skipped int       `json:"skipped"`
	Partial bool      `json:"partial"`
}

func (a *API) recall(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	if a.knowledge == nil || len(s.grant.KnowledgeBases) == 0 {
		return fail(403, "NO_KNOWLEDGE_ACCESS")
	}
	var req struct {
		Revision string `json:"revision"`
		Version  *int64 `json:"version"`
		Language string `json:"language"`
	}
	if !parse(c, &req) {
		return nil
	}
	if len(req.Revision) != 64 || req.Version == nil || *req.Version < 0 || req.Language != "zh" && req.Language != "en" {
		return invalid
	}
	ctx := c.Request.Context()
	db := a.db.WithContext(ctx)
	page, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	if page.Chat.Revision != req.Revision {
		return changed
	}
	rows, version, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	if version != *req.Version {
		return memoryConflict
	}
	out := recalledContext{Pinned: []Article{}, Matches: []Article{}}
	seen := map[string]bool{}
	var terms []string
	language := 0
	if req.Language == "en" {
		language = 1
	}
	topic, topicSeq := currentTopic(rows)
	if term, ok := topicTerms[topic]; ok {
		terms = append(terms, term[language])
	}
	incoming := latestInbound(page)
	for _, row := range rows {
		if row.State == "clear" {
			continue
		}
		if phrase, ok := recallTerms[row.Slot]; ok && needsCheck(row, incoming, topicSeq) {
			terms = append(terms, phrase[language])
		}
	}
	out.Query = strings.Join(terms, " · ")
	var matches []Article
	if out.Query != "" {
		matches, err = a.knowledge.Search(ctx, s.grant, out.Query)
		out.Partial = err != nil
		if err != nil {
			matches = nil
		}
	}
	for _, row := range rows {
		if row.State != "pinned" {
			continue
		}
		ref := a.liveSource(ctx, s.grant, row.ChunkID)
		if row.Seq < topicSeq || ref == nil || articleDigest(ref) != row.Digest {
			out.Skipped++
			continue
		}
		copy := *ref
		copy.Version = row.Digest
		copy.Content = clip(copy.Content, 320)
		out.Pinned = append(out.Pinned, annotateArticle(copy))
		seen[ref.ChunkID] = true
	}
	for _, hit := range matches {
		if seen[hit.ChunkID] || !slices.Contains(s.grant.KnowledgeBases, hit.KBID) {
			continue
		}
		ref := a.liveSource(ctx, s.grant, hit.ChunkID)
		if ref == nil || ref.KBID != hit.KBID || ref.DocumentID != hit.DocumentID {
			continue
		}
		copy := *ref
		copy.Version = articleDigest(ref)
		copy.Content = clip(copy.Content, 320)
		out.Matches = append(out.Matches, annotateArticle(copy))
		seen[ref.ChunkID] = true
		if len(out.Matches) == 3 {
			break
		}
	}
	if err = a.recheck(ctx, s, page.Chat); err != nil {
		return err
	}
	if _, after, err := s.anchors(db, id); err != nil {
		return err
	} else if after != version {
		return memoryConflict
	}
	respond(c, out)
	return nil
}
