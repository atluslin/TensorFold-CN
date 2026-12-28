package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestPanelAccess(t *testing.T) {
	oldRoot := root
	root = t.TempDir()
	defer func() { root = oldRoot }()
	webKey := "web-" + secret()
	if err := os.WriteFile(root+"/web-key", []byte(webKey+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	call := func(peer, host, path, body string, code int) *httptest.ResponseRecorder {
		t.Helper()
		method := "POST"
		if path == "/" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "http://"+host+":8091"+path, strings.NewReader(body))
		r.RemoteAddr = peer + ":4444"
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		r.Header.Set("X-TF", "1")
		r.Header.Set("Origin", "http://"+r.Host)
		if body == "cross" {
			r.Header.Set("Origin", "http://evil.invalid")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handle(w, r)
		if w.Code != code {
			t.Fatalf("%s: got %d want %d", path, w.Code, code)
		}
		return w
	}
	const peer, host = "192.168.5.6", "192.168.5.1"
	call(peer, "127.0.0.1", "/", "", 403)
	call("203.0.113.1", host, "/", "", 403)
	call(peer, host, "/config", "", 401)
	call(peer, host, "/login", "cross", 403)
	call(peer, host, "/login", "bad", 401)
	if call(peer, host, "/", "", 200).Body.String() != string(loginPage) {
		t.Fatal("login required")
	}
	cookie = call(peer, host, "/login", webKey, 204).Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Value == webKey {
		t.Fatal("session cookie")
	}
	if call(peer, host, "/", "", 200).Body.String() != string(page) {
		t.Fatal("session failed")
	}
	call(peer, host, "/config", "cross", 403)
	call("192.168.5.7", host, "/config", "", 401)
	if err := os.WriteFile(root+"/web-key", []byte("web-"+secret()), 0600); err != nil {
		t.Fatal(err)
	}
	call(peer, host, "/config", "", 401)
	call(peer, host, "/login", webKey, 401)
	next, err := readWebKey()
	if err != nil {
		t.Fatal(err)
	}
	cookie = call(peer, host, "/login", next[4:30]+" "+next[30:], 204).Result().Cookies()[0]
	call(peer, host, "/logout", "", 204)
	call(peer, host, "/config", "", 401)
}

func TestMessages(t *testing.T) {
	const body = `{"model":"glimmer","max_tokens":48,"stream":true,"messages":[{"role":"user","content":"天气"}],"tools":[{"name":"weather","input_schema":{"type":"object"}}]}`
	const events = "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	const count = `{"input_tokens":42}`
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if string(b) != body || r.Header.Get("Anthropic-Version") != "2023-06-01" || r.Header.Get("Anthropic-Beta") != "test" || r.Header.Get("X-Api-Key")+r.Header.Get("Authorization")+r.Header.Get("Cookie") != "" {
			t.Error("headers or request changed")
		}
		switch r.URL.RequestURI() {
		case "/v1/messages?beta=true":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, events)
		case "/v1/messages/count_tokens":
			io.WriteString(w, count)
		default:
			t.Error(r.URL)
		}
	}))
	defer backend.Close()
	dest, _ := url.Parse(backend.URL)
	k := secret()
	api := gateway(dest, k, true)
	for _, tc := range []struct {
		path, header, value, want string
		code                      int
	}{
		{"/v1/messages?beta=true", "x-api-key", k, events, 200},
		{"/v1/messages/count_tokens", "Authorization", "Bearer " + k, count, 200},
		{"/v1/messages", "x-api-key", "bad", "authentication_error", 401},
		{"/metrics", "x-api-key", k, "404", 404},
	} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader(body))
		r.Header.Set(tc.header, tc.value)
		r.Header.Set("Cookie", "tf_web=private")
		r.Header.Set("Anthropic-Version", "2023-06-01")
		r.Header.Set("Anthropic-Beta", "test")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s %d %s", tc.path, w.Code, w.Body)
		}
	}
}
