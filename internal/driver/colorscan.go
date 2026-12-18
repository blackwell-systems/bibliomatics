package driver

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
)

// ColorHit is a paint color in a PDF that matches one of the colors looked
// for.
type ColorHit struct {
	Object int        `json:"object"`
	Where  string     `json:"where"`
	Color  [3]float64 `json:"color"`
	Target int        `json:"target"` // index into the colors looked for
}

// colorTolerance is half an 8-bit step: a color within it of a target
// prints as the same 8-bit color.
const colorTolerance = 0.5 / 255

// FindColors scans a PDF the driver wrote for paint colors equal (within
// half an 8-bit step per channel) to any target, each an sRGB color with
// components in [0, 1]. It reads every content-bearing stream (page
// contents, form XObjects, Type 3 glyph procedures, annotation appearances
// and any other stream that is not an image, font program, ICC profile,
// metadata or embedded file) for the rg, RG, sc, SC, scn and SCN operators
// (three components) and g and G (gray), and every dictionary for shading
// /C0 and /C1 arrays. A stream it cannot decode is an error, so nothing is
// skipped silently.
func FindColors(pdf []byte, targets [][3]float64) ([]ColorHit, error) {
	d, err := parseDocument(pdf)
	if err != nil {
		return nil, err
	}
	var nums []int
	for n, off := range d.offsets {
		if off >= 0 {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	var hits []ColorHit
	check := func(obj int, where string, c [3]float64) {
		for i, t := range targets {
			if math.Abs(c[0]-t[0]) < colorTolerance && math.Abs(c[1]-t[1]) < colorTolerance && math.Abs(c[2]-t[2]) < colorTolerance {
				hits = append(hits, ColorHit{Object: obj, Where: where, Color: c, Target: i})
			}
		}
	}
	var dictColors func(obj int, v any)
	dictColors = func(obj int, v any) {
		switch o := v.(type) {
		case *pdfDict:
			for _, k := range []string{"C0", "C1"} {
				if a, ok := o.vals[k].(pdfArray); ok && len(a) == 3 {
					var c [3]float64
					okAll := true
					for i := range c {
						c[i], ok = number(a[i])
						okAll = okAll && ok
					}
					if okAll {
						check(obj, "/"+k, c)
					}
				}
			}
			for _, k := range o.keys {
				dictColors(obj, o.vals[k])
			}
		case pdfArray:
			for _, x := range o {
				dictColors(obj, x)
			}
		}
	}
	for _, n := range nums {
		o, err := d.resolve(pdfRef{num: n})
		if err != nil {
			return nil, err
		}
		switch v := o.(type) {
		case *pdfDict:
			dictColors(n, v)
		case pdfStream:
			dictColors(n, v.dict)
			if !paintStream(v.dict) {
				continue
			}
			data, err := decodeStream(v)
			if err != nil {
				return nil, fmt.Errorf("object %d: %w", n, err)
			}
			if err := contentColors(data, func(op string, c [3]float64) { check(n, op, c) }); err != nil {
				return nil, fmt.Errorf("object %d: %w", n, err)
			}
		}
	}
	return hits, nil
}

// paintStream reports whether a stream can hold paint operators.
func paintStream(d *pdfDict) bool {
	if t, _ := d.vals["Type"].(pdfName); t == "Metadata" || t == "XRef" || t == "ObjStm" || t == "EmbeddedFile" {
		return false
	}
	if s, _ := d.vals["Subtype"].(pdfName); s == "Image" || s == "Type1C" || s == "CIDFontType0C" || s == "OpenType" || s == "XML" {
		return false
	}
	for _, k := range []string{"Length1", "Length2", "Length3", "N"} {
		if _, ok := d.vals[k]; ok {
			return false // a font program or an ICC profile
		}
	}
	return true
}

func decodeStream(s pdfStream) ([]byte, error) {
	f := s.dict.vals["Filter"]
	if a, ok := f.(pdfArray); ok {
		if len(a) != 1 {
			return nil, fmt.Errorf("unsupported filter chain %v", a)
		}
		f = a[0]
	}
	if _, ok := s.dict.vals["DecodeParms"]; ok {
		return nil, fmt.Errorf("unsupported decode parameters on a content stream")
	}
	switch f {
	case nil:
		return s.raw, nil
	case pdfName("FlateDecode"):
		r, err := zlib.NewReader(bytes.NewReader(s.raw))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	return nil, fmt.Errorf("unsupported filter %v on a content stream", f)
}

// contentColors calls found for every color set by a color operator in a
// content stream.
func contentColors(b []byte, found func(op string, c [3]float64)) error {
	var operands []float64
	numeric := true // whether every operand since the last operator is a number
	i := 0
	for i < len(b) {
		c := b[i]
		switch {
		case isWhite(c):
			i++
		case c == '%':
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
		case c == '(':
			depth := 0
			for ; i < len(b); i++ {
				if b[i] == '\\' {
					i++
					continue
				}
				if b[i] == '(' {
					depth++
				} else if b[i] == ')' {
					if depth--; depth == 0 {
						i++
						break
					}
				}
			}
			numeric = false
		case c == '<' && i+1 < len(b) && b[i+1] == '<', c == '>' && i+1 < len(b) && b[i+1] == '>':
			i += 2
			numeric = false
		case c == '<':
			for i < len(b) && b[i] != '>' {
				i++
			}
			i++
			numeric = false
		case c == '[' || c == ']' || c == '{' || c == '}' || c == '>':
			i++
			numeric = false
		case c == '/':
			i++
			for i < len(b) && !isWhite(b[i]) && !isDelim(b[i]) {
				i++
			}
			numeric = false
		default:
			j := i
			for j < len(b) && !isWhite(b[j]) && !isDelim(b[j]) {
				j++
			}
			if j == i {
				j++
			}
			tok := string(b[i:j])
			i = j
			if f, err := strconv.ParseFloat(tok, 64); err == nil {
				operands = append(operands, f)
				continue
			}
			switch tok {
			case "rg", "RG", "sc", "SC", "scn", "SCN":
				if numeric && len(operands) >= 3 {
					n := len(operands)
					found(tok, [3]float64{operands[n-3], operands[n-2], operands[n-1]})
				}
			case "g", "G":
				if numeric && len(operands) >= 1 {
					v := operands[len(operands)-1]
					found(tok, [3]float64{v, v, v})
				}
			case "ID":
				// Inline image data runs to the EI operator.
				end := bytes.Index(b[i:], []byte("EI"))
				for end >= 0 {
					at := i + end
					before := at == 0 || isWhite(b[at-1])
					after := at+2 >= len(b) || isWhite(b[at+2])
					if before && after {
						break
					}
					next := bytes.Index(b[at+2:], []byte("EI"))
					if next < 0 {
						end = -1
						break
					}
					end = at + 2 + next - i
				}
				if end < 0 {
					return fmt.Errorf("inline image without EI")
				}
				i += end + 2
			}
			operands, numeric = operands[:0], true
		}
	}
	return nil
}
