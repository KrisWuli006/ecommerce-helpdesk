package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Exercise the HTTP adapter with the two different upstream page sizes.
// The mock deliberately ignores filter_internal_messages: the projection must
// still hide private, deleted and activity rows without stalling a cursor.
func TestHistoryInBothDirectionsWithHiddenRows(t *testing.T) {
	f := setup(t)
	var source []map[string]any
	var want []int64
	for id := int64(101); id <= 224; id++ {
		row := map[string]any{
			"id": id, "conversation_id": 7, "inbox_id": 22, "message_type": 0,
			"private": false, "content_type": "text", "content": "hidden",
		}
		switch id {
		case 105:
			row["private"] = true
		case 185:
			row["content_attributes"] = map[string]any{"deleted": true}
		case 200:
			row["message_type"] = 2
		default:
			row["content"] = "public"
			want = append(want, id)
		}
		source = append(source, row)
	}
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasSuffix(r.URL.Path, "/messages") {
			return false
		}
		q := r.URL.Query()
		if q.Get("filter_internal_messages") != "true" {
			http.Error(w, "missing upstream projection", 400)
			return true
		}
		before, _ := strconv.Atoi(q.Get("before"))
		after, _ := strconv.Atoi(q.Get("after"))
		left, right := 0, len(source)
		if after > 0 {
			left = after - 100
			right = min(right, left+100)
		} else {
			if before > 0 {
				right = before - 101
			}
			left = max(0, right-20)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": source[left:right]})
		return true
	}
	for _, forward := range []bool{true, false} {
		var got []int64
		params := ""
		if forward {
			params = "?after=100"
		}
		for page := 0; page < 8; page++ {
			w := f.get(conv + "/messages" + params)
			require.Equal(t, http.StatusOK, w.Code)
			require.NotContains(t, w.Body.String(), "hidden")
			var result struct{ Data chatPage }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			var batch []int64
			for _, m := range result.Data.Messages {
				batch = append(batch, m.ID)
			}
			if forward {
				got = append(got, batch...)
				params = fmt.Sprintf("?after=%d", result.Data.After)
			} else {
				got = append(batch, got...)
				params = fmt.Sprintf("?before=%d", result.Data.Before)
			}
			if !result.Data.More {
				break
			}
		}
		require.Len(t, got, 121)
		require.Equal(t, want, got)
	}
	require.Zero(t, f.writes.Load())
}

func TestChangedDuringReservationDoesNotSend(t *testing.T) {
	for name, replacement := range map[string][2]string{
		"transfer":       {`"assignee":{"id":5`, `"assignee":{"id":8`},
		"resolved":       {`"status":"open"`, `"status":"resolved"`},
		"closed_channel": {`"can_reply":true`, `"can_reply":false`},
		"new_message":    {`"messages":[`, `"messages":[{"id":12,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content_type":"text","content":"more"},`},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			body := command{Revision: f.rev(t), Text: "demo"}
			var checks atomic.Int32
			f.handler = func(w http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/7") && checks.Add(1) > 1 {
					fmt.Fprint(w, strings.Replace(exampleChat, replacement[0], replacement[1], 1))
					return true
				}
				return false
			}
			w := f.do("POST", conv+"/replies", uuid.NewString(), body)
			require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
			require.Equal(t, int32(2), checks.Load())
			require.Zero(t, f.writes.Load())
			var count int64
			require.NoError(t, f.db.Model(&operation{}).Where("lock_slot IS NOT NULL").Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func TestDisablingBindingRejectsPreviouslyVerifiedSession(t *testing.T) {
	f := setup(t)
	body := command{Revision: f.rev(t), Text: "demo"}
	reads := f.reads.Load()
	f.document.Bindings[0].Disabled = true
	f.save(t)
	require.JSONEq(t, `{"success":true,"data":[]}`, f.get("/api/v1/support/bindings").Body.String())
	require.Equal(t, http.StatusNotFound, f.get(conv+"/messages").Code)
	require.Equal(t, http.StatusNotFound, f.do("POST", conv+"/replies", uuid.NewString(), body).Code)
	require.Equal(t, reads, f.reads.Load())
	require.Zero(t, f.writes.Load())
}
