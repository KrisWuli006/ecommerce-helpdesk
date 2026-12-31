package support

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// Chatwoot records an asynchronous assignment event after the assignee
// changes. It must not invalidate a draft that already shows the new owner.
func TestActivityOnlyChangeKeepsDraftButNewVisitorMessageInvalidatesIt(t *testing.T) {
	s := &session{grant: Grant{Binding: Binding{AccountID: 11, InboxID: 22}, Member: Member{AgentID: 5, Reply: true}}}
	parse := func(raw string) Chat {
		var row upstreamChat
		require.NoError(t, json.Unmarshal([]byte(raw), &row))
		got, err := s.project(row)
		require.NoError(t, err)
		return got
	}
	const prefix = `{"account_id":11,"inbox_id":22,"id":7,"meta":{"assignee":{"id":5},"assignee_type":"User"},"can_reply":true,"status":"open",`
	const template = `{"id":10,"conversation_id":7,"inbox_id":22,"private":false,"message_type":3,"content_type":"input_email","content":"not a customer reply"}`
	const activity = `{"id":11,"conversation_id":7,"inbox_id":22,"private":false,"message_type":2,"content_type":"text","content":"not for display"}`
	before := parse(prefix + `"last_activity_at":12,"messages":[` + template + `],"last_non_activity_message":` + template + `}`)
	after := parse(prefix + `"last_activity_at":14,"messages":[` + activity + `],"last_non_activity_message":` + template + `}`)
	require.Empty(t, after.Preview)
	require.Equal(t, before.Revision, after.Revision)
	const visible = `{"id":12,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content_type":"text","content":"customer question"}`
	newer := parse(prefix + `"last_activity_at":14,"messages":[` + activity + `],"last_non_activity_message":` + visible + `}`)
	require.Equal(t, "customer question", newer.Preview)
	require.NotEqual(t, after.Revision, newer.Revision)
	const note = `{"id":13,"conversation_id":7,"inbox_id":22,"private":true,"message_type":1,"content_type":"text","content":"never expose this"}`
	private := parse(prefix + `"last_activity_at":15,"messages":[` + activity + `],"last_non_activity_message":` + note + `}`)
	require.Empty(t, private.Preview)
}
