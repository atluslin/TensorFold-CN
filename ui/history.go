package main

import (
	"fmt"
	"net/http"
)

const maxImages = 16

type imageRef struct {
	parts []any
	index int
	turn  int
}

// Locate only actual media blocks, never tool inputs or JSON in text.
func collectImages(content any, turn int, nested bool, refs *[]imageRef) {
	parts, _ := content.([]any)
	for i, v := range parts {
		p, _ := v.(map[string]any)
		switch p["type"] {
		case "image", "image_url":
			*refs = append(*refs, imageRef{parts, i, turn})
		case "tool_result":
			if !nested {
				collectImages(p["content"], turn, true, refs)
			}
		}
	}
}

// Keep the whole current user turn. Replace expired history in place so
// tool_result IDs and text, message order and assistant signatures survive.
func manageHistory(messages []any, auto bool, headers http.Header) (int, error) {
	var refs []imageRef
	lastUser := -1
	for i, entry := range messages {
		msg, _ := entry.(map[string]any)
		if msg["role"] == "user" {
			lastUser = i
		}
		collectImages(msg["content"], i, false, &refs)
	}
	n := len(refs)
	if n <= maxImages {
		return n, nil
	}
	if !auto || lastUser < 0 || refs[n-maxImages-1].turn >= lastUser {
		return 0, fmt.Errorf("too many images: maximum 16; split the current request or clear history")
	}
	for _, r := range refs[:n-maxImages] {
		part := map[string]any{"type": "text", "text": "[Earlier image omitted to fit the 16-image limit.]"}
		old, _ := r.parts[r.index].(map[string]any)
		if cache, ok := old["cache_control"]; ok {
			part["cache_control"] = cache
		}
		r.parts[r.index] = part
	}
	headers.Set("X-TF-History-Images-Omitted", fmt.Sprint(n-maxImages))
	return maxImages, nil
}
