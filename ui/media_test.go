package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestClaudeImages(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 160, 80)), nil); err != nil {
		t.Fatal(err)
	}
	jpegData := base64.StdEncoding.EncodeToString(buf.Bytes())
	block := `{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"` + jpegData + `"}}`
	tool := `{"type":"tool_result","tool_use_id":"id","content":[` + block + `]}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if int64(len(body)) != r.ContentLength || !bytes.Contains(body, []byte("9007199254740993")) || bytes.Contains(body, []byte("image/jpeg")) {
			t.Error("request altered incorrectly")
		}
		var payload map[string]any
		if json.Unmarshal(body, &payload) != nil {
			t.Error("invalid json")
			return
		}
		p := payload["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)
		if p["type"] == "tool_result" {
			p = p["content"].([]any)[0].(map[string]any)
		}
		var b64 string
		if p["type"] == "image_url" {
			b64 = strings.TrimPrefix(p["image_url"].(map[string]any)["url"].(string), "data:image/png;base64,")
		} else {
			src := p["source"].(map[string]any)
			if src["media_type"] != "image/png" {
				t.Error("expected PNG")
			}
			b64 = src["data"].(string)
		}
		im, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(b64)))
		if err != nil || im.Bounds().Dx() != 160 {
			t.Error("bad pixels")
		}
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	proxy := gateway(u, "test", true)
	for _, c := range []struct {
		path, part string
		code       int
	}{
		{"/v1/messages", block, 200}, {"/v1/messages?beta=true", tool, 200}, {"/v1/messages/count_tokens", tool, 200},
		{"/v1/chat/completions", `{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,` + jpegData + `"}}`, 200},
		{"/v1/messages", strings.Replace(block, jpegData, "broken!", 1), 400},
		{"/v1/messages", strings.Repeat(block+",", 16) + block, 400},
	} {
		req := httptest.NewRequest("POST", c.path, strings.NewReader(`{"seed":9007199254740993,"messages":[{"role":"user","content":[`+c.part+`]}]}`))
		req.Header.Set("X-Api-Key", "test")
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, req)
		if w.Code != c.code || c.code == 400 && !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s %d", c.path, w.Code)
		}
	}
}

func TestLossyWebPColors(t *testing.T) {
	planes := image.NewYCbCr(image.Rect(0, 0, 1, 1), image.YCbCrSubsampleRatio420)
	planes.Y[0], planes.Cb[0], planes.Cr[0] = 41, 240, 110
	im := webpColors(planes)
	r, g, b, _ := im.At(0, 0).RGBA()
	if r > 512 || g > 512 || b < 65000 {
		t.Fatal("unexpected WebP blue", r, g, b)
	}
}
