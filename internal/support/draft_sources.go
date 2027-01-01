package support

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Never use the order number typed by a customer as if it had been verified.
// Re-read only an unambiguous, recent, case-bound server check.
func verifiedOrderSuffix(s *session, page chatPage, rows []caseAnchor) string {
	if !s.grant.AmazonReview || s.grant.Amazon == nil || page.candidate.State() != "unique" {
		return ""
	}
	for _, r := range rows {
		if r.Slot == "order" && r.State == "checked" && r.IncomingID == latestInbound(page) &&
			r.Digest == page.candidate.Reference(r.Scope) && time.Since(r.CreatedAt) >= 0 && time.Since(r.CreatedAt) < 30*time.Minute {
			return page.candidate.Suffix()
		}
	}
	return ""
}

func (a *API) draftSources(ctx context.Context, s *session, req copilotRequest, rows []caseAnchor, incoming Message) ([]Article, error) {
	if req.Mode != "draft" {
		return nil, nil
	}
	if a.knowledge == nil || len(s.grant.KnowledgeBases) == 0 {
		if req.ChunkID != "" {
			return nil, denied
		}
		return nil, nil
	}
	var items []Article
	seen := map[string]bool{}
	add := func(ref *Article) {
		if ref == nil || seen[ref.ChunkID] || len(items) >= 3 {
			return
		}
		seen[ref.ChunkID] = true
		item := annotateArticle(*ref)
		item.Version = articleDigest(ref)
		items = append(items, item)
	}
	if req.ChunkID != "" {
		ref := a.liveSource(ctx, s.grant, req.ChunkID)
		if ref == nil {
			return nil, denied
		}
		add(ref)
		return items, nil
	}
	topic, seq := currentTopic(rows)
	terms := []string{}
	if pair, ok := topicTerms[topic]; ok {
		terms = append(terms, pair[0])
	}
	for _, r := range rows {
		if r.State == "pinned" {
			ref := a.liveSource(ctx, s.grant, r.ChunkID)
			if r.Seq < seq || ref == nil || articleDigest(ref) != r.Digest {
				// A new hit on a previously invalid pin requires an explicit click.
				seen[r.ChunkID] = true
				continue
			}
			add(ref)
		}
		if term, ok := recallTerms[r.Slot]; ok && r.State != "clear" && needsCheck(r, incoming.ID, seq) {
			terms = append(terms, term[0])
		}
	}
	if len(items) >= 3 {
		return items, nil
	}
	if query := crossLingualQuery(incoming.Content); query != "" {
		terms = append(terms, query)
	}
	if len(terms) == 0 {
		return items, nil
	}
	hits, err := a.knowledge.Search(ctx, s.grant, clip(strings.Join(terms, " "), 290))
	if err != nil {
		return items, nil
	}
	for _, hit := range hits {
		if seen[hit.ChunkID] || !slices.Contains(s.grant.KnowledgeBases, hit.KBID) {
			continue
		}
		ref := a.liveSource(ctx, s.grant, hit.ChunkID)
		if ref == nil || ref.KBID != hit.KBID || ref.DocumentID != hit.DocumentID || hit.Version != "" && articleDigest(ref) != hit.Version {
			continue
		}
		add(ref)
		if len(items) == 3 {
			break
		}
	}
	return items, nil
}
func (a *API) checkEvidence(ctx context.Context, s *session, items []Article) error {
	for _, ev := range items {
		current := a.liveSource(ctx, s.grant, ev.ChunkID)
		if current == nil || articleDigest(current) != ev.Version {
			return fail(409, "SOURCE_CHANGED")
		}
	}
	return nil
}

var exactSize = regexp.MustCompile(`^([SMLX]{1,3})\s*码胸围\s*(\d+(?:\.\d+)?)\s*厘米[，,]\s*衣长\s*(\d+(?:\.\d+)?)\s*厘米$`)
var exchangeRule = regexp.MustCompile(`^(?:换货条件[：:]\s*)?签收后\s*(\d{1,3})\s*天内，仅试穿、未水洗，吊牌和(?:原)?包装完整(?:，不影响二次销售(?:的防风外套)?)?可申请换货$`)
var lampRule = regexp.MustCompile(`^月白台灯未安装、未通电，包装及配件完整，签收后\s*(\d{1,3})\s*天内可申请换货$`)
var dispatchRule = regexp.MustCompile(`^常规现货通常在付款后\s*(\d{1,3})\s*小时内发出$`)

// The offline generator recognizes complete clauses, not a few keywords.
// Never manufacture a product dimension, deadline or fee from a title.
func groundedClauses(inbound string, evidence []Article) ([]string, []string) {
	low := strings.ToLower(inbound)
	mentions := func(words ...string) bool {
		for _, term := range words {
			if strings.Contains(low, term) {
				return true
			}
		}
		return false
	}
	// An exchange policy is not a refund policy, even when both mention postage.
	exchange := mentions("换货", "换码", "更换尺码", "换小", "换大", "换成", "exchange", "swap")
	if mentions("只退", "不换货", "不要换货", "不想换货", "refund only", "not an exchange", "no exchange", "instead of an exchange") {
		exchange = false
	}
	sizing := mentions("胸围", "衣长", "尺码表", "测量", "chest", "measurement", "length", "size chart", "sizing")
	ship := mentions("发货", "配送", "物流", "delivery", "shipping", "shipped", "dispatch", "arrive", "tracking")
	var cn, en []string
	// Policies are never stitched together across product documents. If a
	// matching article carries an unfamiliar clause, let a person read it.
	for _, ev := range evidence {
		lines := strings.FieldsFunc(ev.Content, func(c rune) bool { return c == '。' || c == '\n' || c == '；' })
		for _, raw := range lines {
			line := strings.TrimSpace(raw)
			if line == "" {
				continue
			}
			zh := ""
			english := ""
			if exchange {
				if m := exchangeRule.FindStringSubmatch(line); m != nil {
					zh = line + "。"
					english = "You can request an exchange within " + m[1] + " days of delivery if the item is unwashed, has only been tried on, and still has its tags and packaging."
					if strings.Contains(line, "二次销售") {
						english += " It must be in resellable condition."
					}
				}
				if m := lampRule.FindStringSubmatch(line); m != nil {
					zh = line + "。"
					english = "You can request a lamp exchange within " + m[1] + " days of delivery if it has not been installed or powered on and all packaging and accessories are intact."
				}
				switch line {
				case "寄回运费由买家承担，换出商品的运费由店铺承担", "尺码不合适等个人原因换货，寄回运费由买家承担，换出商品的运费由店铺承担":
					zh = line + "。"
					english = "The buyer pays for return shipping and we cover shipping the replacement."
					if strings.Contains(line, "尺码") {
						english = "For a size exchange, the buyer pays for return shipping and we cover shipping the replacement."
					}
				case "首次换货可预约店铺指定的免费上门取件服务，寄回运费由店铺承担，请保留灯罩与底座的保护包装":
					zh = line + "。"
					english = "For a first exchange, the store covers return shipping through its free pickup service. Please keep the protective packaging for the shade and base."
				}
			}
			if sizing {
				if m := exactSize.FindStringSubmatch(line); m != nil {
					zh = line + "。"
					english = "Size " + m[1] + ": chest " + m[2] + " cm, length " + m[3] + " cm."
				}
			}
			if ship && !exchange && !mentions("退货", "退款", "寄回", "refund", "return", "postage", "pickup") {
				if m := dispatchRule.FindStringSubmatch(line); m != nil {
					zh = line + "。"
					english = "In-stock items usually ship within " + m[1] + " hours of payment."
				}
			}
			if mentions("发票", "开票", "invoice") && line == "需要电子发票时，可在订单完成后进入「我的订单」申请开票" {
				zh = line + "。"
				english = "You can request an electronic invoice under My Orders once your order is complete."
			}
			if zh != "" && !slices.Contains(cn, zh) {
				cn = append(cn, zh)
				en = append(en, english)
			}
		}
		if len(cn) > 0 {
			break
		}
	}
	return cn, en
}
