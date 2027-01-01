package support

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIntermittentChannelReadHasOneBoundedRetry(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		always     bool
		retryAfter string
		wantCode   int
		wantCalls  int64
	}{
		{"temporary", 503, false, "", 200, 2},
		{"unavailable", 502, true, "", 503, 2},
		{"explicit delay", 503, true, "60", 503, 1},
		{"rate limit", 429, true, "5", 429, 1},
		{"wrong identity", 401, true, "", 503, 1},
		{"revoked", 403, true, "", 404, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			var requests atomic.Int64
			f.handler = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path != "/api/v1/profile" {
					return false
				}
				if requests.Add(1) > 1 && !tc.always {
					return false
				}
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
				return true
			}
			resp := f.get(conv)
			require.Equal(t, tc.wantCode, resp.Code)
			require.Equal(t, tc.wantCalls, requests.Load())
			require.Zero(t, f.writes.Load())
		})
	}
}
