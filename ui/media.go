package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Only touch image parts, never tool inputs, schemas, signatures or text.
type mediaBudget struct {
	count, size, pixels, total int
	changed                    bool
}

var codecSlots = make(chan struct{}, 2)

func (m *mediaBudget) convert(data, mime string) (string, string, error) {
	m.count++
	if m.count > maxImages {
		return "", "", fmt.Errorf("too many images including history (maximum 16)")
	}
	if strings.HasPrefix(data, "data:") {
		head, body, ok := strings.Cut(data, ",")
		if !ok || !strings.HasSuffix(head, ";base64") {
			return "", "", fmt.Errorf("invalid image data URL")
		}
		data = body
		m.changed = true
	}
	data = strings.TrimSpace(data)
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(data)
	}
	if err != nil || len(raw) == 0 {
		return "", "", fmt.Errorf("invalid base64 image; attach the original PNG again")
	}
	if len(raw) > 10<<20 {
		return "", "", fmt.Errorf("image exceeds 10 MiB")
	}
	kind := http.DetectContentType(raw)
	n := max(1, m.total)
	byteLimit := min(10<<20, (20<<20)/n)
	pixelLimit := (32 << 20) / n
	if kind == "image/jpeg" || kind == "image/webp" || kind == "image/png" {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return "", "", fmt.Errorf("invalid or unsupported JPEG/WebP/PNG header; use a static PNG")
		}
		w, h := cfg.Width, cfg.Height
		if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 16<<20 {
			return "", "", fmt.Errorf("image dimensions exceed vision limits")
		}
		if kind == "image/png" && w*h <= pixelLimit && len(raw) <= byteLimit {
			m.pixels += w * h
		} else {
			im, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil {
				return "", "", fmt.Errorf("JPEG/WebP/PNG data damaged or unsupported; use a static PNG")
			}
			if kind == "image/webp" {
				im = webpColors(im)
			}
			if w*h > pixelLimit {
				scale := math.Sqrt(float64(pixelLimit) / float64(w*h))
				w, h = int(float64(w)*scale), int(float64(h)*scale)
				if w < 28 || h < 28 {
					return "", "", fmt.Errorf("crop the image or send fewer images")
				}
			}
			for {
				frame := image.NewRGBA(image.Rect(0, 0, w, h))
				draw.Draw(frame, frame.Bounds(), image.White, image.Point{}, draw.Src)
				if w == cfg.Width && h == cfg.Height {
					draw.Draw(frame, frame.Bounds(), im, im.Bounds().Min, draw.Over)
				} else {
					xdraw.ApproxBiLinear.Scale(frame, frame.Bounds(), im, im.Bounds(), draw.Over, nil)
				}
				var out bytes.Buffer
				enc := png.Encoder{CompressionLevel: png.BestSpeed}
				if err := enc.Encode(&out, frame); err != nil {
					return "", "", fmt.Errorf("PNG conversion failed")
				}
				if out.Len() <= byteLimit {
					raw = out.Bytes()
					break
				}
				w, h = w*3/4, h*3/4
				if w < 28 || h < 28 {
					return "", "", fmt.Errorf("image aspect ratio unsupported; crop and retry")
				}
			}
			m.pixels += w * h
			kind = "image/png"
			m.changed = true
		}
	} else if kind != "image/png" && kind != "image/gif" && !strings.HasPrefix(mime, "image/bmp") && !strings.HasPrefix(mime, "image/tiff") {
		return "", "", fmt.Errorf("unrecognized image bytes; export as PNG and reattach")
	}
	m.size += len(raw)
	if m.size > 20<<20 {
		return "", "", fmt.Errorf("combined images exceed 20 MiB")
	}
	if kind == "image/png" || kind == "image/gif" {
		if mime != kind {
			m.changed = true
		}
		mime = kind
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	if encoded != data {
		m.changed = true
	}
	return encoded, mime, nil
}

func (m *mediaBudget) parts(content any, nested bool) error {
	parts, _ := content.([]any)
	for _, v := range parts {
		p, _ := v.(map[string]any)
		switch p["type"] {
		case "tool_result":
			if !nested {
				if err := m.parts(p["content"], true); err != nil {
					return err
				}
			}
		case "image":
			src, _ := p["source"].(map[string]any)
			if src["type"] != "base64" {
				continue
			}
			data, _ := src["data"].(string)
			mime, _ := src["media_type"].(string)
			b, t, err := m.convert(data, mime)
			if err != nil {
				return err
			}
			src["data"], src["media_type"] = b, t
		case "image_url":
			src, _ := p["image_url"].(map[string]any)
			url, _ := src["url"].(string)
			if !strings.HasPrefix(url, "data:image/") {
				continue
			}
			b, t, err := m.convert(url, "")
			if err != nil {
				return err
			}
			src["url"] = "data:" + t + ";base64," + b
		}
	}
	return nil
}

func normalizeMedia(r *http.Request, auto bool, headers http.Header) error {
	if r.Body == nil || r.Method != "POST" || (r.Header.Get("Content-Encoding") != "" && r.Header.Get("Content-Encoding") != "identity") {
		return nil
	}
	const maxInput = 128 << 20
	data, err := io.ReadAll(io.LimitReader(r.Body, maxInput+1))
	r.Body.Close()
	if err != nil || len(data) > maxInput {
		return fmt.Errorf("request unreadable or larger than 128 MiB")
	}
	if bytes.Contains(data, []byte(`"image"`)) || bytes.Contains(data, []byte(`"image_url"`)) {
		select {
		case codecSlots <- struct{}{}:
			defer func() { <-codecSlots }()
		case <-r.Context().Done():
			return fmt.Errorf("request cancelled")
		}
		var payload map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if decoder.Decode(&payload) != nil || decoder.Decode(new(any)) != io.EOF {
			return fmt.Errorf("invalid JSON request")
		}
		var budget mediaBudget
		messages, _ := payload["messages"].([]any)
		budget.total, err = manageHistory(messages, auto, headers)
		if err != nil {
			return err
		}
		budget.changed = headers.Get("X-TF-History-Images-Omitted") != ""
		for _, entry := range messages {
			msg, _ := entry.(map[string]any)
			if err := budget.parts(msg["content"], false); err != nil {
				return fmt.Errorf("image %d: %w", budget.count, err)
			}
		}
		if budget.changed {
			data, err = json.Marshal(payload)
			if err != nil || len(data) > 32<<20 {
				return fmt.Errorf("converted request exceeds 32 MiB; use fewer images")
			}
		}
	}
	if len(data) > 32<<20 {
		return fmt.Errorf("native request exceeds 32 MiB after normalization")
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.ContentLength = int64(len(data))
	r.TransferEncoding = nil
	r.Header.Del("Content-Length")
	r.GetBody = nil
	return nil
}

// Lossy WebP uses limited-range BT.601. image.YCbCr's default conversion
// assumes full range (as in JPEG), which would wash out screenshots.
func webpColors(src image.Image) image.Image {
	var planes *image.YCbCr
	var alpha *image.NYCbCrA
	switch im := src.(type) {
	case *image.YCbCr:
		planes = im
	case *image.NYCbCrA:
		planes = &im.YCbCr
		alpha = im
	default:
		return src // lossless VP8L already uses RGB
	}
	rect := planes.Bounds()
	out := image.NewNRGBA(rect)
	clamp := func(v int) byte { return byte(min(255, max(0, (v+128)>>8))) }
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			p := planes.YCbCrAt(x, y)
			l, u, v := 298*(int(p.Y)-16), int(p.Cb)-128, int(p.Cr)-128
			i := out.PixOffset(x, y)
			out.Pix[i] = clamp(l + 409*v)
			out.Pix[i+1] = clamp(l - 100*u - 208*v)
			out.Pix[i+2] = clamp(l + 516*u)
			out.Pix[i+3] = 255
			if alpha != nil {
				out.Pix[i+3] = alpha.A[alpha.AOffset(x, y)]
			}
		}
	}
	return out
}
