package main

import (
	"strings"
	"testing"
)

func TestVisionDiscovery(t *testing.T) {
	for raw, want := range map[string]int{"4": 4, "null": 0, "-2": -1, "true": -1} {
		body := `{"data":[{"id":"x","capabilities":{"limits":{"max_images_per_request":` + raw + `}}}]}`
		if got := imageLimit(strings.NewReader(body), "x"); got != want {
			t.Errorf("got %d want %d", got, want)
		}
	}
	if imageLimit(strings.NewReader(`{"data":[{}]}`), "x") != -1 {
		t.Fatal("unknown capabilities")
	}
}
