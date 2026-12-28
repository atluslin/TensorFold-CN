package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHistoryMessagesAndTokenCount(t *testing.T) {
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFAAH/hnBMkgAAAABJRU5ErkJggg=="
	const img = `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + png + `"}}`
	// Expired blocks are replaced before decoding, even when stale data is malformed.
	const old = `{"type":"image","source":{"type":"base64","data":"expired"}}`
	body := `{"messages":[{"role":"user","content":[` + old + `,{"type":"tool_result","tool_use_id":"call-1","content":[` + old + `,{"type":"text","text":"keep me"}]}]},{"role":"assistant","content":"ok"},{"role":"user","content":[` + strings.Repeat(img+",", 15) + img + `]}]}`
	for _, path := range []string{"/v1/messages", "/v1/messages/count_tokens"} {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		h := http.Header{}
		if err := normalizeMedia(r, true, h); err != nil {
			t.Fatal(err)
		}
		if h.Get("X-TF-History-Images-Omitted") != "2" {
			t.Fatal(h)
		}
		var out struct{ Messages []map[string]any }
		if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		parts := out.Messages[0]["content"].([]any)
		tool := parts[1].(map[string]any)
		nested := tool["content"].([]any)
		if tool["tool_use_id"] != "call-1" || nested[1].(map[string]any)["text"] != "keep me" || nested[0].(map[string]any)["type"] != "text" || parts[0].(map[string]any)["type"] != "text" {
			t.Fatal("history structure changed")
		}
		if len(out.Messages[2]["content"].([]any)) != 16 {
			t.Fatal("current turn changed")
		}
		r = httptest.NewRequest("POST", path, strings.NewReader(body))
		if normalizeMedia(r, false, http.Header{}) == nil {
			t.Fatal("overflow accepted in strict mode")
		}
	}
}
func TestHistoryKeepsNewestImages(t *testing.T) {
	var messages []any
	for i := 0; i < 22; i++ {
		messages = append(messages, map[string]any{"role": "user", "content": []any{map[string]any{"type": "image", "sequence": i}}})
	}
	n, err := manageHistory(messages, true, http.Header{})
	if err != nil || n != 16 {
		t.Fatal(n, err)
	}
	for i, entry := range messages {
		p := entry.(map[string]any)["content"].([]any)[0].(map[string]any)
		if (i < 6 && p["type"] != "text") || (i >= 6 && p["sequence"] != i) {
			t.Fatal(i, p)
		}
	}
}
func TestBudgetMigrationAndBounds(t *testing.T) {
	c := cfg
	if err := json.Unmarshal([]byte(`{"Vision":true,"Flash":true}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.VisionTokens != 4096 || !c.AutoHistory {
		t.Fatal("upgrade defaults lost")
	}
	for _, n := range []int{255, 4097, 16384} {
		c.VisionTokens = n
		if err := check(c); err == nil || !strings.Contains(err.Error(), "Token") {
			t.Fatal(n, err)
		}
	}
}
