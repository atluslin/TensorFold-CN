package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMetrics(t *testing.T) {
	for _, v := range []struct {
		data string
		ok   bool
	}{
		{"# comment\ntensorfold:mtp_drafted_total 10\ntensorfold:mtp_accepted_total 7\n", true},
		{"tensorfold:mtp_drafted_total 0\ntensorfold:mtp_accepted_total 0", true},
		{"tensorfold:mtp_drafted_total 3\ntensorfold:mtp_accepted_total 4", false},
		{"tensorfold:mtp_drafted_total 9", false}, {"", false}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, v.data) }))
		m := readMetrics(s.URL)
		s.Close()
		if (m != nil) != v.ok {
			t.Errorf("unexpected counters %v", m)
		}
	}
}
func TestHashAndCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.safetensors")
	if e := os.WriteFile(path, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	original := refs
	defer func() { refs = original }()
	refs = map[string]fileSpec{"main/sample.safetensors": {Hash: fmt.Sprintf("%x", sha256.Sum256([]byte("test")))}}
	c := Config{Model: dir}
	if e := verify(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	a := cachePath(c)
	c.Flash = true
	c.Draft = dir
	if cachePath(c) == a {
		t.Fatal("undifferentiated cache")
	}
	os.WriteFile(path, []byte("tEst"), 0600)
	if verify(context.Background(), c) == nil {
		t.Fatal("bad checksum allowed")
	}
}
