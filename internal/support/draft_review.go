package support

import "github.com/gin-gonic/gin"

// Revalidate the conditions of a preview immediately before the agent copies it
// into the composer. This check has no authority to send and receives no draft,
// email address, order number, or original document text.
type sourceStamp struct {
	Chunk   string `json:"chunk"`
	Version string `json:"version"`
}
type draftReview struct {
	Revision        string        `json:"revision"`
	Version         *int64        `json:"version"`
	Incoming        int64         `json:"incoming"`
	IncomingVersion string        `json:"incoming_version"`
	OrderChecked    bool          `json:"order_checked"`
	Sources         []sourceStamp `json:"sources"`
}

// Upstream list responses may only contain the latest outgoing message.
// Detect an edit to the incoming message even when its ID stays the same.
func incomingVersion(page chatPage) string {
	m := latestInboundMessage(page)
	return fingerprint("inbound/v1", page.Chat.Revision, m.ID, m.Content, m.Attachment)
}

func reviewFor(page chatPage, version int64, order bool, refs []Article) draftReview {
	review := draftReview{
		Revision: page.Chat.Revision, Version: &version,
		Incoming: latestInbound(page), IncomingVersion: incomingVersion(page),
		OrderChecked: order, Sources: make([]sourceStamp, 0, len(refs)),
	}
	for _, ref := range refs {
		review.Sources = append(review.Sources, sourceStamp{Chunk: ref.ChunkID, Version: ref.Version})
	}
	return review
}

func (a *API) reviewDraft(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var review draftReview
	if !parse(c, &review) {
		return nil
	}
	if len(review.Revision) != 64 || review.Version == nil || *review.Version < 0 || review.Incoming < 0 || len(review.IncomingVersion) != 64 ||
		review.Sources == nil || len(review.Sources) > 3 {
		return invalid
	}
	refs := make([]Article, 0, len(review.Sources))
	seen := map[string]bool{}
	for _, item := range review.Sources {
		if !slug.MatchString(item.Chunk) || len(item.Version) != 64 || seen[item.Chunk] {
			return invalid
		}
		seen[item.Chunk] = true
		refs = append(refs, Article{ChunkID: item.Chunk, Version: item.Version})
	}
	ctx := c.Request.Context()
	page, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	if !page.Chat.CanDraft && !page.Chat.CanReply {
		return forbidden
	}
	if review.Revision != page.Chat.Revision || review.Incoming != latestInbound(page) || review.IncomingVersion != incomingVersion(page) {
		return changed
	}
	if err = a.checkEvidence(ctx, s, refs); err != nil {
		return err
	}
	if err = a.recheck(ctx, s, page.Chat); err != nil {
		return err
	}
	db := a.db.WithContext(ctx)
	rows, v, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	if *review.Version != v {
		return memoryConflict
	}
	if review.OrderChecked && verifiedOrderSuffix(s, page, rows) == "" {
		return fail(409, "ORDER_RECHECK_REQUIRED")
	}
	if lock, err := s.locked(db, id); err != nil {
		return err
	} else if lock != nil {
		return busy
	}
	respond(c, gin.H{"current": true})
	return nil
}
