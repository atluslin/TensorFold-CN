package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"io"
)

//go:embed vision.js
var visionScript []byte

func init() { page = bytes.Replace(page, []byte("/* vision.js */"), visionScript, 1) }

// null explicitly means no image input. A missing field means unknown.
func imageLimit(reader io.Reader, name string) int {
	var list struct {
		Data []struct {
			ID           string
			Capabilities struct{ Limits map[string]json.RawMessage }
		}
	}
	if json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&list) != nil {
		return -1
	}
	for _, m := range list.Data {
		if m.ID != name && len(list.Data) != 1 {
			continue
		}
		raw := m.Capabilities.Limits["max_images_per_request"]
		var n int
		if json.Unmarshal(raw, &n) == nil && n >= 0 {
			return n
		}
	}
	return -1
}
