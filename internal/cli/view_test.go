package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

type parsedKittyStream struct {
	cols, rows int
	chunks     int
	pngBytes   []byte
	img        image.Image
}

func parseKittyOutput(t *testing.T, out string) parsedKittyStream {
	t.Helper()
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("expected trailing newline, got %q", out[max(0, len(out)-20):])
	}
	body := strings.TrimSuffix(out, "\n")
	var res parsedKittyStream
	var b64 strings.Builder

	for len(body) > 0 {
		if !strings.HasPrefix(body, "\x1b_G") {
			t.Fatalf("expected APC start \\x1b_G, got %q", body[:min(20, len(body))])
		}
		body = body[3:]
		end := strings.Index(body, "\x1b\\")
		if end < 0 {
			t.Fatalf("unterminated APC sequence")
		}
		frame := body[:end]
		body = body[end+2:]

		hdr, payload, ok := strings.Cut(frame, ";")
		if !ok {
			t.Fatalf("missing ';' in Kitty frame %q", frame)
		}
		if len(payload) > kittyChunkSize {
			t.Fatalf("chunk payload length %d > %d", len(payload), kittyChunkSize)
		}
		b64.WriteString(payload)

		params := map[string]string{}
		for _, kv := range strings.Split(hdr, ",") {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				t.Fatalf("invalid param %q in %q", kv, hdr)
			}
			params[k] = v
		}

		if res.chunks == 0 {
			if params["a"] != "T" || params["f"] != "100" || params["q"] != "2" {
				t.Fatalf("unexpected first-chunk header %q", hdr)
			}
			if cStr, ok := params["c"]; ok {
				c, err := strconv.Atoi(cStr)
				if err != nil {
					t.Fatalf("bad c=%q: %v", cStr, err)
				}
				res.cols = c
			}
			if rStr, ok := params["r"]; ok {
				r, err := strconv.Atoi(rStr)
				if err != nil {
					t.Fatalf("bad r=%q: %v", rStr, err)
				}
				res.rows = r
			}
		}

		wantMore := "1"
		if len(body) == 0 {
			wantMore = "0"
		}
		if params["m"] != wantMore {
			t.Fatalf("chunk %d m=%q, want %q (remaining=%d)", res.chunks, params["m"], wantMore, len(body))
		}
		res.chunks++
	}

	if res.chunks == 0 {
		t.Fatal("empty Kitty output")
	}

	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	res.pngBytes = raw

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png decode: %v", err)
	}
	res.img = img
	return res
}

func makeCheckerImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: uint8((x * 7) % 256), G: uint8((y * 11) % 256), B: uint8(((x + y) * 5) % 256), A: 255}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestViewImageFormats(t *testing.T) {
	ts := viewTermSize{cols: 80, rows: 24, cellW: 10, cellH: 20, hasPixels: true}

	t.Run("png passthrough small", func(t *testing.T) {
		src := makeCheckerImage(24, 16)
		var raw bytes.Buffer
		if err := png.Encode(&raw, src); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := viewImage(&out, raw.Bytes(), viewOptions{}, ts); err != nil {
			t.Fatal(err)
		}
		parsed := parseKittyOutput(t, out.String())
		if !bytes.Equal(parsed.pngBytes, raw.Bytes()) {
			t.Fatalf("expected small PNG passthrough without re-encoding")
		}
		if parsed.cols != 0 || parsed.rows != 0 {
			t.Fatalf("expected c=0, r=0 for small PNG, got c=%d r=%d", parsed.cols, parsed.rows)
		}
	})

	t.Run("multi-chunk large png", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 200, 120))
		for y := range 120 {
			for x := range 200 {
				h := uint32(x*2654435761) ^ uint32(y*2246822519)
				h ^= h >> 16
				h *= 0x85ebca6b
				src.SetNRGBA(x, y, color.NRGBA{R: uint8(h), G: uint8(h >> 8), B: uint8(h >> 16), A: 255})
			}
		}
		var raw bytes.Buffer
		if err := png.Encode(&raw, src); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := viewImage(&out, raw.Bytes(), viewOptions{}, ts); err != nil {
			t.Fatal(err)
		}
		parsed := parseKittyOutput(t, out.String())
		if parsed.chunks < 2 {
			t.Fatalf("expected multi-chunk transfer, got %d chunks", parsed.chunks)
		}
		if parsed.img.Bounds().Dx() != 200 || parsed.img.Bounds().Dy() != 120 {
			t.Fatalf("got %dx%d, want 200x120", parsed.img.Bounds().Dx(), parsed.img.Bounds().Dy())
		}
	})

	for _, tc := range []struct {
		name   string
		encode func(*bytes.Buffer, image.Image) error
	}{
		{"jpeg", func(b *bytes.Buffer, img image.Image) error { return jpeg.Encode(b, img, &jpeg.Options{Quality: 95}) }},
		{"gif", func(b *bytes.Buffer, img image.Image) error { return gif.Encode(b, img, nil) }},
		{"bmp", func(b *bytes.Buffer, img image.Image) error { return bmp.Encode(b, img) }},
		{"tiff", func(b *bytes.Buffer, img image.Image) error { return tiff.Encode(b, img, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := makeCheckerImage(20, 12)
			var raw bytes.Buffer
			if err := tc.encode(&raw, src); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := viewImage(&out, raw.Bytes(), viewOptions{}, ts); err != nil {
				t.Fatal(err)
			}
			parsed := parseKittyOutput(t, out.String())
			if parsed.img.Bounds().Dx() != 20 || parsed.img.Bounds().Dy() != 12 {
				t.Fatalf("got %dx%d, want 20x12", parsed.img.Bounds().Dx(), parsed.img.Bounds().Dy())
			}
		})
	}
}

func TestViewFitSizing(t *testing.T) {
	tsPixels := viewTermSize{cols: 100, rows: 30, cellW: 10, cellH: 20, hasPixels: true}
	tsNoPixels := viewTermSize{cols: 80, rows: 24}

	cases := []struct {
		name                  string
		srcW, srcH            int
		opt                   viewOptions
		ts                    viewTermSize
		wantW, wantH          int
		wantCols, wantRows    int
	}{
		{
			name:     "small image not upscaled",
			srcW:     120,
			srcH:     80,
			ts:       tsPixels,
			wantW:    120,
			wantH:    80,
			wantCols: 0,
			wantRows: 0,
		},
		{
			name:     "landscape constrained by width",
			srcW:     2000,
			srcH:     500,
			ts:       tsPixels, // fit box 1000 x 560 px
			wantW:    1000,
			wantH:    250,
			wantCols: 100,
			wantRows: 0,
		},
		{
			name:     "portrait constrained by height",
			srcW:     1000,
			srcH:     2000,
			ts:       tsPixels, // fit box 1000 x 560 px -> 280 x 560
			wantW:    280,
			wantH:    560,
			wantCols: 0,
			wantRows: 28,
		},
		{
			name:     "fallback without pixel geometry",
			srcW:     1600,
			srcH:     800,
			ts:       tsNoPixels, // cell 10x20 fit (800x440), pxPerCell 16x32 -> max 1280x704 -> 1280x640, c=80
			wantW:    1280,
			wantH:    640,
			wantCols: 80,
			wantRows: 0,
		},
		{
			name:     "explicit width only",
			srcW:     1000,
			srcH:     500,
			opt:      viewOptions{cols: 40},
			ts:       tsPixels,
			wantW:    400,
			wantH:    200,
			wantCols: 40,
			wantRows: 0,
		},
		{
			name:     "explicit height only",
			srcW:     1000,
			srcH:     500,
			opt:      viewOptions{rows: 10},
			ts:       tsPixels,
			wantW:    400,
			wantH:    200,
			wantCols: 0,
			wantRows: 10,
		},
		{
			name:     "explicit box width constrained",
			srcW:     1200,
			srcH:     300,
			opt:      viewOptions{cols: 60, rows: 20},
			ts:       tsPixels,
			wantW:    600,
			wantH:    150,
			wantCols: 60,
			wantRows: 0,
		},
		{
			name:     "explicit box height constrained",
			srcW:     300,
			srcH:     1200,
			opt:      viewOptions{cols: 60, rows: 20},
			ts:       tsPixels,
			wantW:    100,
			wantH:    400,
			wantCols: 0,
			wantRows: 20,
		},
		{
			name:     "original skips fit scaling",
			srcW:     2400,
			srcH:     1600,
			opt:      viewOptions{original: true},
			ts:       tsPixels,
			wantW:    2400,
			wantH:    1600,
			wantCols: 0,
			wantRows: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, h, cols, rows := fitViewImage(tc.srcW, tc.srcH, tc.opt, tc.ts)
			if w != tc.wantW || h != tc.wantH || cols != tc.wantCols || rows != tc.wantRows {
				t.Fatalf("fitViewImage = (%d, %d, c=%d, r=%d), want (%d, %d, c=%d, r=%d)",
					w, h, cols, rows, tc.wantW, tc.wantH, tc.wantCols, tc.wantRows)
			}
		})
	}
}

func injectJPEGExifOrientation(t *testing.T, jpegData []byte, orient uint16, littleEndian bool) []byte {
	t.Helper()
	if len(jpegData) < 2 || jpegData[0] != 0xff || jpegData[1] != 0xd8 {
		t.Fatal("invalid jpeg")
	}
	var bo binary.ByteOrder = binary.BigEndian
	endianTag := "MM"
	if littleEndian {
		bo = binary.LittleEndian
		endianTag = "II"
	}

	var tiffBuf bytes.Buffer
	tiffBuf.WriteString(endianTag)
	binary.Write(&tiffBuf, bo, uint16(0x002a))
	binary.Write(&tiffBuf, bo, uint32(8)) // IFD0 offset
	binary.Write(&tiffBuf, bo, uint16(1)) // 1 entry
	binary.Write(&tiffBuf, bo, uint16(0x0112))
	binary.Write(&tiffBuf, bo, uint16(3)) // SHORT
	binary.Write(&tiffBuf, bo, uint32(1))
	binary.Write(&tiffBuf, bo, orient)
	binary.Write(&tiffBuf, bo, uint16(0))
	binary.Write(&tiffBuf, bo, uint32(0)) // next IFD

	payload := append([]byte("Exif\x00\x00"), tiffBuf.Bytes()...)
	var out bytes.Buffer
	out.Write(jpegData[:2])
	out.Write([]byte{0xff, 0xe1})
	binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpegData[2:])
	return out.Bytes()
}

func TestViewJPEGExifOrientation(t *testing.T) {
	// 32x16 image with 4 distinct 16x8 quadrants aligned to JPEG 8x8 blocks:
	// TL=Red, TR=Green, BL=Blue, BR=Yellow.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(src, image.Rect(0, 0, 16, 8), image.NewUniform(color.NRGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(16, 0, 32, 8), image.NewUniform(color.NRGBA{G: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 8, 16, 16), image.NewUniform(color.NRGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(16, 8, 32, 16), image.NewUniform(color.NRGBA{R: 255, G: 255, A: 255}), image.Point{}, draw.Src)

	var baseJPG bytes.Buffer
	if err := jpeg.Encode(&baseJPG, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}

	classify := func(c color.Color) string {
		r, g, b, _ := c.RGBA()
		r8, g8, b8 := r>>8, g>>8, b>>8
		switch {
		case r8 > 200 && g8 < 60 && b8 < 60:
			return "red"
		case g8 > 200 && r8 < 60 && b8 < 60:
			return "green"
		case b8 > 200 && r8 < 60 && g8 < 60:
			return "blue"
		case r8 > 200 && g8 > 200 && b8 < 60:
			return "yellow"
		default:
			return "other"
		}
	}

	ts := viewTermSize{cols: 80, rows: 24, cellW: 10, cellH: 20, hasPixels: true}
	cases := []struct {
		orient     uint16
		le         bool
		wantW, wantH int
		wantTL     string
		wantTR     string
	}{
		{1, false, 32, 16, "red", "green"},
		{3, true, 32, 16, "yellow", "blue"},
		{6, false, 16, 32, "blue", "red"},
		{8, true, 16, 32, "green", "yellow"},
	}

	for _, tc := range cases {
		jpg := injectJPEGExifOrientation(t, baseJPG.Bytes(), tc.orient, tc.le)
		var out bytes.Buffer
		if err := viewImage(&out, jpg, viewOptions{}, ts); err != nil {
			t.Fatalf("orient %d: %v", tc.orient, err)
		}
		parsed := parseKittyOutput(t, out.String())
		b := parsed.img.Bounds()
		if b.Dx() != tc.wantW || b.Dy() != tc.wantH {
			t.Fatalf("orient %d: dims %dx%d, want %dx%d", tc.orient, b.Dx(), b.Dy(), tc.wantW, tc.wantH)
		}
		if got := classify(parsed.img.At(2, 2)); got != tc.wantTL {
			t.Fatalf("orient %d: TL = %s, want %s", tc.orient, got, tc.wantTL)
		}
		if got := classify(parsed.img.At(b.Dx()-3, 2)); got != tc.wantTR {
			t.Fatalf("orient %d: TR = %s, want %s", tc.orient, got, tc.wantTR)
		}
	}
}

func TestParseViewSize(t *testing.T) {
	for _, tc := range []struct {
		in         string
		cols, rows int
		wantErr    bool
	}{
		{"60x20", 60, 20, false},
		{"60X20", 60, 20, false},
		{"40", 40, 0, false},
		{"40x", 40, 0, false},
		{"x15", 0, 15, false},
		{"", 0, 0, true},
		{"x", 0, 0, true},
		{"0x10", 0, 0, true},
		{"-5x10", 0, 0, true},
		{"abc", 0, 0, true},
	} {
		cols, rows, err := parseViewSize(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseViewSize(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if err == nil && (cols != tc.cols || rows != tc.rows) {
			t.Errorf("parseViewSize(%q) = (%d, %d), want (%d, %d)", tc.in, cols, rows, tc.cols, tc.rows)
		}
	}
}

func TestViewCmdCLI(t *testing.T) {
	if !IsCommand("view") {
		t.Fatal("IsCommand(\"view\") = false")
	}
	helpOut, err := stdout(t, func() error { return printHelp([]string{"view"}) })
	if err != nil || !strings.Contains(helpOut, "hyla view") {
		t.Fatalf("help view = %q, err=%v", helpOut, err)
	}

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "sample.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeCheckerImage(16, 12)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pngPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// Single file with -s flag.
	out, err := stdout(t, func() error {
		return viewCmd([]string{"-s", "40x20", pngPath})
	})
	if err != nil {
		t.Fatalf("viewCmd file: %v", err)
	}
	parsed := parseKittyOutput(t, out)
	if parsed.cols != 40 || parsed.rows != 0 {
		t.Fatalf("expected c=40, r=0, got c=%d r=%d", parsed.cols, parsed.rows)
	}

	// Stdin via "-" (and implicit pipe when no file arg is passed).
	for _, args := range [][]string{{"-"}, nil} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		w.Close()

		oldStdin := os.Stdin
		os.Stdin = r
		out, runErr := stdout(t, func() error { return viewCmd(args) })
		os.Stdin = oldStdin
		r.Close()
		if runErr != nil {
			t.Fatalf("viewCmd(%v) stdin: %v", args, runErr)
		}
		_ = parseKittyOutput(t, out)
	}

	// Usage & missing file errors.
	if err := viewCmd([]string{"--original", "-w", "40", pngPath}); !errors.Is(err, errUsage) {
		t.Fatalf("expected errUsage for --original + -w, got %v", err)
	}
	if err := viewCmd([]string{"-s", "bad", pngPath}); !errors.Is(err, errUsage) {
		t.Fatalf("expected errUsage for bad size, got %v", err)
	}
	if err := viewCmd([]string{filepath.Join(dir, "missing.png")}); err == nil {
		t.Fatal("expected error for missing file")
	}
}
