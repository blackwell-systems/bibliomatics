package pdfverify

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPDFComparison(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	ctx := context.Background()
	a, b := fixture(t), fixture(t)
	r, err := Compare(ctx, a, b, "bytes")
	if err != nil || !r.Passed || !r.ByteEqual {
		t.Fatal(r, err)
	}
	if _, err := Compare(ctx, a, a, "bytes"); err == nil {
		t.Fatal("accepted identical input path")
	}
	data, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	write := func(p []byte) {
		t.Helper()
		if err := os.WriteFile(b, p, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(append(append([]byte{}, data...), []byte("% distinct build comment\n")...))
	r, err = Compare(ctx, a, b, "edition")
	if err != nil || !r.Passed || r.ByteEqual {
		t.Fatal(r, err)
	}
	r, err = Compare(ctx, a, b, "bytes")
	if err != nil || r.Passed || r.ByteEqual {
		t.Fatal(r, err)
	}
	write(bytes.Replace(data, []byte("Chapter one"), []byte("Chapter One"), 1))
	r, err = Compare(ctx, a, b, "edition")
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "page-text" || r.Findings[0].Page != 1 {
		t.Fatal(r, err)
	}
	write(bytes.Replace(data, []byte("(chapter-one) [3 0 R"), []byte("(chapter-one) [4 0 R"), 1))
	r, err = Compare(ctx, a, b, "edition")
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "named-destinations" {
		t.Fatal(r, err)
	}
	write(bytes.Replace(data, []byte("0 0 300 400"), []byte("0 0 310 400"), 1))
	r, err = Compare(ctx, a, b, "edition")
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "page-dimensions" {
		t.Fatal(r, err)
	}
	report := filepath.Join(t.TempDir(), "comparison.json")
	data, err = json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(report, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadComparison(report); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(report, bytes.Replace(data, []byte(`"passed":false`), []byte(`"passed":true`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadComparison(report); err == nil {
		t.Fatal("accepted inconsistent comparison report")
	}
}

func TestEmptyEditionEvidence(t *testing.T) {
	a := PDFEvidence{SHA256: strings.Repeat("a", 64), Pages: []PageEvidence{{Width: 300, Height: 400, TextSHA256: strings.Repeat("b", 64)}}, Destinations: map[string]int{}}
	r, err := compareEvidence("edition", a, a)
	if err != nil || r.Passed || len(r.Findings) != 1 || r.Findings[0].Rule != "text-unavailable" {
		t.Fatal(r, err)
	}
}

// Comparing against a reused reference snapshot gives exactly Compare's
// result, and a reference that changed after its snapshot is refused.
func TestCompareWithSnapshotMatchesCompare(t *testing.T) {
	for _, name := range []string{"pdfinfo", "pdftotext"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	ctx := context.Background()
	a, b := fixture(t), fixture(t)
	want, err := Compare(ctx, a, b, "edition")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := Snapshot(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		got, err := CompareWithSnapshot(ctx, a, ref, b, "edition")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v %v\nwant %+v", got, err, want)
		}
	}
	if _, err := CompareWithSnapshot(ctx, a, ref, a, "edition"); err == nil {
		t.Fatal("accepted identical input path")
	}
	data, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CompareWithSnapshot(ctx, a, ref, b, "edition"); err == nil {
		t.Fatal("a reference changed after its snapshot was accepted")
	}
}
