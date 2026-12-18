package driver

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"
)

// buildPDF writes a classic cross-reference PDF from object bodies
// (numbered from 1); a body starting with "stream:" becomes a stream with
// that dictionary and data.
func buildPDF(t *testing.T, objects []string, streams map[int][2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, body := range objects {
		n := i + 1
		offsets[n] = b.Len()
		if s, ok := streams[n]; ok {
			fmt.Fprintf(&b, "%d 0 obj\n<<%s /Length %d>>\nstream\n%s\nendstream\nendobj\n", n, s[0], len(s[1]), s[1])
			continue
		}
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for n := 1; n <= len(objects); n++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[n])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func flate(s string) string {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.String()
}

func TestFindColors(t *testing.T) {
	sentinel := [3]float64{17.0 / 255, 29.0 / 255, 43.0 / 255}
	other := [3]float64{1, 1, 1}
	content := "q 0.066667 0.113725 0.168627 rg 0 0 10 10 re f Q\n" +
		"BT (a) Tj [(x) 0.066 (y)] TJ ET\n" +
		"/P0 scn 0.5 g\n" +
		"BI /W 1 /H 1 /BPC 8 /CS /G ID \x11\x1d\x2b EI\n"
	pdf := buildPDF(t, []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /XObject << /X1 5 0 R >> >> >>",
		"", "",
		"<< /ShadingType 2 /Function << /FunctionType 2 /Domain [0 1] /C0 [0.066667 0.113725 0.168627] /C1 [1 1 1] /N 1 >> >>",
		"",
		"",
	}, map[int][2]string{
		4: {"", content},
		5: {" /Type /XObject /Subtype /Form /Filter /FlateDecode", flate("0.0667 0.1137 0.1686 RG 1 w 0 0 m 5 5 l S")},
		7: {" /Subtype /Image /Width 1 /Height 1", "\x11\x1d\x2b 0.066667 0.113725 0.168627 rg"},
		8: {" /Length1 9", "0.066667 0.113725 0.168627 rg"},
	})
	hits, err := FindColors(pdf, [][3]float64{other, sentinel})
	if err != nil {
		t.Fatal(err)
	}
	var where []string
	for _, h := range hits {
		where = append(where, fmt.Sprintf("%d%s:%d", h.Object, h.Where, h.Target))
	}
	// The page's rg, the form's RG, the shading's /C0 (sentinel) and /C1
	// (white); not the TJ adjustment, the pattern, the 0.5 gray, the inline
	// image data, the image or the font program.
	if got := strings.Join(where, ","); got != "4rg:1,5RG:1,6/C0:1,6/C1:0" {
		t.Fatalf("hits %s", got)
	}
	// Off by more than half an 8-bit step: no hit.
	if hits, _ := FindColors(pdf, [][3]float64{{18.0 / 255, 29.0 / 255, 43.0 / 255}}); len(hits) != 0 {
		t.Fatalf("near miss reported: %+v", hits)
	}
	// A stream the scan cannot read fails closed.
	bad := buildPDF(t, []string{"<< /Type /Catalog >>", ""}, map[int][2]string{2: {" /Filter /LZWDecode", "xx"}})
	if _, err := FindColors(bad, nil); err == nil {
		t.Fatal("an unreadable content stream was accepted")
	}
}
