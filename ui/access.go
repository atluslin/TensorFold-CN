package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed login.html
var loginPage []byte

type session struct {
	revision [32]byte
	peer     string
	until    time.Time
}

var sessions = map[string]session{}
var sessionMu sync.Mutex

func secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func initWebKey() error {
	_, err := readWebKey()
	if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(root+"/web-key", []byte("web-"+secret()), 0600)
}

func readWebKey() (string, error) {
	b, err := os.ReadFile(root + "/web-key")
	if err != nil {
		return "", err
	}
	k := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	if len(k) < 24 || len(k) > 256 || strings.HasPrefix(k, "tf-") {
		return "", os.ErrInvalid
	}
	return k, nil
}

// Only normalize copy artifacts for generated hex keys. Preserve custom keys.
func matchesWebKey(raw, k string) bool {
	raw = strings.TrimSpace(raw)
	if len(k) == 68 && strings.HasPrefix(k, "web-") {
		if _, err := hex.DecodeString(k[4:]); err == nil {
			raw = strings.Join(strings.Fields(raw), "")
			if len(raw) == 64 {
				raw = "web-" + raw
			}
		}
	}
	return same(raw, k)
}
func same(a, b string) bool   { return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func privateIP(s string) bool { ip := net.ParseIP(s); return ip.To4() != nil && ip.IsPrivate() }
func access(w http.ResponseWriter, r *http.Request) bool {
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	host, port, _ := net.SplitHostPort(r.Host)
	local := net.ParseIP(peer).IsLoopback() && (host == "localhost" || host == "127.0.0.1")
	if port != "8091" || (!local && (!privateIP(host) || (!privateIP(peer) && !net.ParseIP(peer).IsLoopback()))) {
		http.Error(w, "仅允许本机或私有 IPv4 地址访问", 403)
		return false
	}
	homePage := r.URL.Path == "/" && r.Method == "GET"
	if !homePage && (r.Method != "POST" || r.Header.Get("X-TF") != "1" || r.Header.Get("Origin") != "http://"+r.Host) {
		http.Error(w, "禁止跨站访问", 403)
		return false
	}
	if local && r.URL.Path != "/login" {
		return true
	}
	webKey, err := readWebKey()
	if err != nil {
		http.Error(w, "管理密钥文件异常，请在设备端执行 tf-gx10 reset-web-key", 503)
		return false
	}
	revision := sha256.Sum256([]byte(webKey))
	c := &http.Cookie{Name: "tf_web", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 28800}
	old, _ := r.Cookie(c.Name)
	if r.URL.Path == "/login" {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		if err != nil || !matchesWebKey(string(b), webKey) {
			http.Error(w, "管理密钥错误", 401)
			return false
		}
		c.Value = secret()
		sessionMu.Lock()
		for id, s := range sessions {
			if time.Now().After(s.until) {
				delete(sessions, id)
			}
		}
		if old != nil {
			delete(sessions, old.Value)
		}
		sessions[c.Value] = session{revision, peer, time.Now().Add(8 * time.Hour)}
		sessionMu.Unlock()
		http.SetCookie(w, c)
		w.WriteHeader(204)
		return false
	}
	if old != nil {
		sessionMu.Lock()
		s := sessions[old.Value]
		if r.URL.Path == "/logout" {
			delete(sessions, old.Value)
			sessionMu.Unlock()
			c.MaxAge = -1
			http.SetCookie(w, c)
			w.WriteHeader(204)
			return false
		}
		sessionMu.Unlock()
		if s.revision == revision && s.peer == peer && time.Now().Before(s.until) {
			return true
		}
	}
	if homePage {
		w.Header().Set("Content-Type", "text/html;charset=utf-8")
		w.Write(loginPage)
	} else {
		http.Error(w, "请重新登录", 401)
	}
	return false
}

func gateway(dest *url.URL, apiKey string, autoHistory bool) http.Handler {
	rp := httputil.NewSingleHostReverseProxy(dest)
	rp.FlushInterval = -1
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		messages := path == "/v1/messages" || path == "/v1/messages/count_tokens"
		fail := func(status int, kind, message string) {
			if messages {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				io.WriteString(w, `{"type":"error","error":{"type":"`+kind+`","message":"`+message+`"}}`)
			} else {
				http.Error(w, message, status)
			}
		}
		if !same(r.Header.Get("Authorization"), "Bearer "+apiKey) && !same(r.Header.Get("X-Api-Key"), apiKey) {
			fail(401, "authentication_error", "API key required")
			return
		}
		switch path {
		case "/v1/messages", "/v1/messages/count_tokens":
			if r.Method != "POST" {
				fail(405, "invalid_request_error", "POST required")
				return
			}
		case "/v1/models", "/v1/chat/completions", "/v1/completions", "/v1/responses", "/v1/embeddings", "/health":
		default:
			http.NotFound(w, r)
			return
		}
		if (messages || path == "/v1/chat/completions") && r.Method == "POST" {
			err := normalizeMedia(r, messages && autoHistory, w.Header())
			if err != nil {
				fail(400, "invalid_request_error", err.Error())
				return
			}
		}
		for _, h := range []string{"Authorization", "X-Api-Key", "Cookie", "Proxy-Authorization"} {
			r.Header.Del(h)
		}
		r.URL.RawPath = ""
		r.Host = dest.Host
		rp.ServeHTTP(w, r)
	})
}
