package appearance

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg" // Registers the JPEG decoder for DecodeConfig.
	_ "image/png"  // Registers the PNG decoder for DecodeConfig.
	"os"
	"regexp"
	"strconv"
	"strings"
)

var svgRoot = regexp.MustCompile(`(?s)<svg\b[^>]*>`)
var svgSize = regexp.MustCompile(`\s(width|height|viewBox)\s*=\s*"([^"]*)"`)

// intrinsic describes everything about an image file that can affect its
// intrinsic size in layout.
func intrinsic(name string, data []byte) (string, error) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".svg"):
		root := svgRoot.Find(data)
		if root == nil {
			return "", refuse("%s is not an SVG document", name)
		}
		attrs := map[string]string{}
		for _, m := range svgSize.FindAllSubmatch(root, -1) {
			attrs[string(m[1])] = string(m[2])
		}
		if len(attrs) != 3 {
			return "", refuse("%s lacks an explicit width, height and viewBox", name)
		}
		return "svg " + attrs["width"] + " " + attrs["height"] + " " + attrs["viewBox"], nil
	case strings.HasSuffix(lower, ".png"):
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != "png" {
			return "", refuse("%s is not a PNG file", name)
		}
		phys, exif, err := pngChunks(data)
		if err != nil {
			return "", refuse("%s: %v", name, err)
		}
		if exif {
			return "", refuse("%s has EXIF data, which can change its intrinsic size", name)
		}
		return "png " + strconv.Itoa(cfg.Width) + "x" + strconv.Itoa(cfg.Height) + " " + string(phys), nil
	case strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg"):
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != "jpeg" {
			return "", refuse("%s is not a JPEG file", name)
		}
		if jpegHasEXIF(data) {
			return "", refuse("%s has EXIF data, which can change its intrinsic size", name)
		}
		return "jpeg " + strconv.Itoa(cfg.Width) + "x" + strconv.Itoa(cfg.Height), nil
	}
	return "", refuse("unsupported theme image format: %s", name)
}

// pngChunks returns the pHYs chunk body (pixel density) and whether an
// eXIf chunk is present.
func pngChunks(data []byte) ([]byte, bool, error) {
	var phys []byte
	exif := false
	for i := 8; i+8 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[i : i+4]))
		kind := string(data[i+4 : i+8])
		if length < 0 || i+12+length > len(data) {
			return nil, false, errTruncated
		}
		switch kind {
		case "pHYs":
			phys = data[i+8 : i+8+length]
		case "eXIf":
			exif = true
		}
		i += 12 + length
	}
	return phys, exif, nil
}

var errTruncated = &Refusal{Reason: "truncated PNG chunk"}

func jpegHasEXIF(data []byte) bool {
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker := data[i+1]
		if marker == 0xDA || marker == 0xD9 {
			return false
		}
		length := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if marker == 0xE1 && i+10 <= len(data) && string(data[i+4:i+8]) == "Exif" {
			return true
		}
		i += 2 + length
	}
	return false
}

func sameSize(dirA, refA, dirB, refB string) error {
	pa, err := localPath(dirA, refA)
	if err != nil {
		return err
	}
	pb, err := localPath(dirB, refB)
	if err != nil {
		return err
	}
	a, err := os.ReadFile(pa)
	if err != nil {
		return refuse("theme image %s: %v", refA, err)
	}
	b, err := os.ReadFile(pb)
	if err != nil {
		return refuse("theme image %s: %v", refB, err)
	}
	sa, err := intrinsic(refA, a)
	if err != nil {
		return err
	}
	sb, err := intrinsic(refB, b)
	if err != nil {
		return err
	}
	if sa != sb {
		return refuse("theme images %s and %s differ in intrinsic size (%s against %s)", refA, refB, sa, sb)
	}
	return nil
}
