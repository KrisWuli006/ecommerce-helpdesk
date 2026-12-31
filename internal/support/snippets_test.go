package support

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCannedResponseNeedsAgentInboxAndExplicitAllowlist(t *testing.T) {
	f := setup(t)
	endpoint := conv + "/snippets"
	w := f.get(endpoint)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `{"success":true,"data":[]}`, w.Body.String())
	f.document.Bindings[0].SnippetCodes = []string{"hello", "shipping", "size", "bad", "html", "personal"}
	f.save(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/canned_responses") {
			fmt.Fprint(w, `[
                {"short_code":"shipping","content":"Package","account_id":11,"visibility":"shared","files":[{"signed_id":"never"}]},
                {"short_code":"other_store","content":"never","account_id":11,"visibility":"shared"},
                {"short_code":"size","content":"never","account_id":12,"visibility":"shared"},
                {"short_code":"hello","content":" Welcome! ","account_id":11,"visibility":"shared","files":[]},
                {"short_code":"bad","content":"{{contact.name}}","account_id":11,"visibility":"shared"},
                {"short_code":"html","content":"<b>HTML</b>","account_id":11,"visibility":"shared"},
                {"short_code":"personal","content":"Bye!","account_id":11,"visibility":"personal"}
            ]`)
			return true
		}
		return false
	}
	w = f.get(endpoint)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `{"success":true,"data":[{"code":"hello","text":"Welcome!"},{"code":"personal","text":"Bye!"}]}`, w.Body.String())
	f.actor.Writer = false
	require.Equal(t, 403, f.get(endpoint).Code)
	f.actor.Tenant = 9
	require.Equal(t, 404, f.get(endpoint).Code)
	require.Zero(t, f.writes.Load())
}
func TestCannedResponseRejectsInvalidConfig(t *testing.T) {
	f := setup(t)
	for _, codes := range [][]string{{"abc", "abc"}, {"*"}, {"wrong/1"}, {" "}, make([]string, 101)} {
		f.document.Bindings[0].SnippetCodes = codes
		f.save(t)
		_, err := loadConfig(f.config)
		require.Error(t, err)
	}
}
