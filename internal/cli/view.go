package cli

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"golang.org/x/term"
)

const (
	kittyChunkSize    = 4096
	kittyMaxImageSide = 10000
)

type viewOptions struct {
	cols     int
	rows     int
	original bool
}

type viewTermSize struct {
	cols, rows   int
	cellW, cellH float64
	hasPixels    bool
}

func defaultTermSize() viewTermSize {
	return viewTermSize{cols: 80, rows: 24}
}

func viewCmd(args []string) error {
	f, err := parse(args,
		map[string]string{
			"w":      "width",
			"width":  "width",
			"cols":   "width",
			"height": "height",
			"rows":   "height",
			"s":      "size",
			"size":   "size",
		},
		map[string]string{
			"original": "original",
		},
	)
	if err != nil {
		return err
	}

	var opt viewOptions
	opt.original = f.set["original"]

	if v, ok := f.vals["size"]; ok {
		cols, rows, err := parseViewSize(v)
		if err != nil {
			return err
		}
		opt.cols, opt.rows = cols, rows
	}
	if v, ok := f.vals["width"]; ok {
		n, err := parsePositiveInt("width", v)
		if err != nil {
			return err
		}
		opt.cols = n
	}
	if v, ok := f.vals["height"]; ok {
		n, err := parsePositiveInt("height", v)
		if err != nil {
			return err
		}
		opt.rows = n
	}
	if opt.original && (opt.cols > 0 || opt.rows > 0) {
		return usageErr("--original cannot be combined with --width, --height, or --size")
	}

	targets := make([]string, 0, len(f.pos)+len(f.rest))
	targets = append(targets, f.pos...)
	targets = append(targets, f.rest...)
	if len(targets) == 0 {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			targets = []string{"-"}
		} else {
			return usageErr("hyla view [options] <image… | ->")
		}
	}

	ts := termGeometry(os.Stdout)
	for _, target := range targets {
		var raw []byte
		if target == "-" {
			raw, err = io.ReadAll(os.Stdin)
		} else {
			raw, err = os.ReadFile(target)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
		if err := viewImage(os.Stdout, raw, opt, ts); err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
	}
	return nil
}

func parsePositiveInt(name, s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, usageErr("invalid %s %q: must be a positive integer", name, s)
	}
	return n, nil
}

// parseViewSize parses WxH, W, Wx, or xH column/row bounds.
func parseViewSize(s string) (cols, rows int, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, 0, usageErr("empty --size")
	}
	wStr, hStr, hasX := strings.Cut(s, "x")
	if !hasX {
		cols, err = parsePositiveInt("size width", wStr)
		return cols, 0, err
	}
	if wStr == "" && hStr == "" {
		return 0, 0, usageErr("invalid size %q", s)
	}
	if wStr != "" {
		cols, err = parsePositiveInt("size width", wStr)
		if err != nil {
			return 0, 0, err
		}
	}
	if hStr != "" {
		rows, err = parsePositiveInt("size height", hStr)
		if err != nil {
			return 0, 0, err
		}
	}
	return cols, rows, nil
}

func downscaleToFit(w, h, maxW, maxH int) (int, int) {
	maxW = min(max(maxW, 1), kittyMaxImageSide)
	maxH = min(max(maxH, 1), kittyMaxImageSide)
	if w <= maxW && h <= maxH {
		return w, h
	}
	scale := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	nw := min(max(1, int(math.Round(float64(w)*scale))), maxW)
	nh := min(max(1, int(math.Round(float64(h)*scale))), maxH)
	return nw, nh
}

// fitViewImage computes target pixel dimensions and the single constraining
// Kitty placement axis (cols or rows; 0 means omit to preserve aspect ratio).
func fitViewImage(srcW, srcH int, opt viewOptions, ts viewTermSize) (dstW, dstH, placeCols, placeRows int) {
	if ts.cols <= 0 {
		ts.cols = 80
	}
	if ts.rows <= 0 {
		ts.rows = 24
	}
	cellW, cellH := ts.cellW, ts.cellH
	pxPerCol, pxPerRow := ts.cellW, ts.cellH
	if !ts.hasPixels || cellW <= 0 || cellH <= 0 {
		cellW, cellH = 10, 20
		pxPerCol, pxPerRow = 16, 32
	}

	switch {
	case opt.original:
		dstW, dstH = downscaleToFit(srcW, srcH, kittyMaxImageSide, kittyMaxImageSide)
		return dstW, dstH, 0, 0

	case opt.cols > 0 && opt.rows == 0:
		maxPxW := int(math.Round(float64(opt.cols) * pxPerCol))
		dstW, dstH = downscaleToFit(srcW, srcH, maxPxW, kittyMaxImageSide)
		return dstW, dstH, opt.cols, 0

	case opt.rows > 0 && opt.cols == 0:
		maxPxH := int(math.Round(float64(opt.rows) * pxPerRow))
		dstW, dstH = downscaleToFit(srcW, srcH, kittyMaxImageSide, maxPxH)
		return dstW, dstH, 0, opt.rows

	case opt.cols > 0 && opt.rows > 0:
		maxPxW := int(math.Round(float64(opt.cols) * pxPerCol))
		maxPxH := int(math.Round(float64(opt.rows) * pxPerRow))
		dstW, dstH = downscaleToFit(srcW, srcH, maxPxW, maxPxH)
		boxW := float64(opt.cols) * cellW
		boxH := float64(opt.rows) * cellH
		if float64(srcW)/boxW >= float64(srcH)/boxH {
			return dstW, dstH, opt.cols, 0
		}
		return dstW, dstH, 0, opt.rows

	default:
		availCols := ts.cols
		availRows := max(1, ts.rows-2)
		fitW := float64(availCols) * cellW
		fitH := float64(availRows) * cellH
		if float64(srcW) <= fitW && float64(srcH) <= fitH {
			dstW, dstH = downscaleToFit(srcW, srcH, kittyMaxImageSide, kittyMaxImageSide)
			return dstW, dstH, 0, 0
		}
		maxPxW := int(math.Round(float64(availCols) * pxPerCol))
		maxPxH := int(math.Round(float64(availRows) * pxPerRow))
		dstW, dstH = downscaleToFit(srcW, srcH, maxPxW, maxPxH)
		if float64(srcW)/fitW >= float64(srcH)/fitH {
			return dstW, dstH, availCols, 0
		}
		return dstW, dstH, 0, availRows
	}
}

// viewImage decodes raw image bytes, applies EXIF orientation and sizing,
// and writes the Kitty Graphics Protocol APC sequence to w.
func viewImage(w io.Writer, raw []byte, opt viewOptions, ts viewTermSize) error {
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if format == "jpeg" {
		if orient := jpegOrientation(raw); orient != 1 {
			img = orientImage(img, orient)
		}
	}
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return fmt.Errorf("empty image (%dx%d)", srcW, srcH)
	}

	dstW, dstH, placeCols, placeRows := fitViewImage(srcW, srcH, opt, ts)

	var pngData []byte
	if format == "png" && dstW == srcW && dstH == srcH {
		pngData = raw
	} else {
		if dstW != srcW || dstH != srcH {
			dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
			xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
			img = dst
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, img); err != nil {
			return err
		}
		pngData = buf.Bytes()
	}

	return writeKittyPNG(w, pngData, placeCols, placeRows)
}

func writeKittyPNG(w io.Writer, pngData []byte, cols, rows int) error {
	encoded := base64.StdEncoding.EncodeToString(pngData)
	bw := bufio.NewWriter(w)

	for i := 0; i == 0 || i < len(encoded); i += kittyChunkSize {
		end := min(i+kittyChunkSize, len(encoded))
		more := 0
		if end < len(encoded) {
			more = 1
		}
		part := encoded[i:end]
		if i == 0 {
			if _, err := bw.WriteString("\x1b_Ga=T,f=100"); err != nil {
				return err
			}
			if cols > 0 {
				if _, err := fmt.Fprintf(bw, ",c=%d", cols); err != nil {
					return err
				}
			}
			if rows > 0 {
				if _, err := fmt.Fprintf(bw, ",r=%d", rows); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(bw, ",q=2,m=%d;%s\x1b\\", more, part); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(bw, "\x1b_Gm=%d;%s\x1b\\", more, part); err != nil {
				return err
			}
		}
	}
	if err := bw.WriteByte('\n'); err != nil {
		return err
	}
	return bw.Flush()
}

// jpegOrientation parses the EXIF IFD0 Orientation tag (0x0112) from a JPEG.
// Returns 1 if absent or malformed.
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(raw) {
		if raw[pos] != 0xff {
			return 1
		}
		for pos < len(raw) && raw[pos] == 0xff {
			pos++
		}
		if pos >= len(raw) {
			return 1
		}
		marker := raw[pos]
		pos++
		if marker == 0xd9 || marker == 0xda { // EOI or SOS
			return 1
		}
		if marker == 0xd8 || (marker >= 0xd0 && marker <= 0xd7) || marker == 0x01 {
			continue
		}
		if pos+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return 1
		}
		seg := raw[pos+2 : pos+segLen]
		pos += segLen

		if marker != 0xe1 || len(seg) < 14 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		var bo binary.ByteOrder
		switch string(tiff[:2]) {
		case "II":
			bo = binary.LittleEndian
		case "MM":
			bo = binary.BigEndian
		default:
			return 1
		}
		if bo.Uint16(tiff[2:4]) != 0x002a {
			return 1
		}
		ifdOff := int(bo.Uint32(tiff[4:8]))
		if ifdOff < 8 || ifdOff+2 > len(tiff) {
			return 1
		}
		entries := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
		for i := range entries {
			off := ifdOff + 2 + i*12
			if off+12 > len(tiff) {
				break
			}
			tag := bo.Uint16(tiff[off : off+2])
			if tag != 0x0112 {
				continue
			}
			typ := bo.Uint16(tiff[off+2 : off+4])
			count := bo.Uint32(tiff[off+4 : off+8])
			if typ == 3 && count >= 1 {
				val := int(bo.Uint16(tiff[off+8 : off+10]))
				if val >= 1 && val <= 8 {
					return val
				}
			}
			return 1
		}
		return 1
	}
	return 1
}

// orientImage transforms img according to EXIF orientation (1..8).
func orientImage(img image.Image, orient int) image.Image {
	if orient <= 1 || orient > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	src, ok := img.(*image.NRGBA)
	if !ok || b.Min != (image.Point{}) {
		src = image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	}

	dstW, dstH := w, h
	if orient >= 5 {
		dstW, dstH = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch orient {
			case 2: // flip horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // flip vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW (90 CCW)
				dx, dy = y, w-1-x
			}
			sOff := y*src.Stride + x*4
			dOff := dy*dst.Stride + dx*4
			copy(dst.Pix[dOff:dOff+4], src.Pix[sOff:sOff+4])
		}
	}
	return dst
}
