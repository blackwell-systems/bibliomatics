package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/pdfverify"
)

// setNonZero gives v (addressable) a non-zero value of its kind.
func setNonZero(v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(7)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(0.25)
	case reflect.String:
		v.SetString("x")
	case reflect.Slice:
		s := reflect.MakeSlice(v.Type(), 1, 1)
		setNonZero(s.Index(0))
		v.Set(s)
	case reflect.Map:
		m := reflect.MakeMap(v.Type())
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		setNonZero(k)
		setNonZero(e)
		m.SetMapIndex(k, e)
		v.Set(m)
	case reflect.Pointer:
		p := reflect.New(v.Type().Elem())
		setNonZero(p.Elem())
		v.Set(p)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				setNonZero(v.Field(i))
			}
		}
	}
}

// requireEveryFieldKeyed changes each exported field of a parameter struct
// in turn (recursing into nested structs) and requires the receipt
// parameters to change, so no parameter can be left out of a key.
func requireEveryFieldKeyed(t *testing.T, zero any) {
	t.Helper()
	base, _ := json.Marshal(zero)
	var walk func(typ reflect.Type, path []int, name string)
	walk = func(typ reflect.Type, path []int, name string) {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			p := append(append([]int{}, path...), i)
			if f.Type.Kind() == reflect.Struct {
				walk(f.Type, p, name+"."+f.Name)
				continue
			}
			v := reflect.New(reflect.TypeOf(zero)).Elem()
			setNonZero(v.FieldByIndex(p))
			got, _ := json.Marshal(v.Interface())
			if bytes.Equal(got, base) {
				t.Errorf("%s%s.%s does not reach the receipt key", reflect.TypeOf(zero), name, f.Name)
			}
		}
	}
	walk(reflect.TypeOf(zero), nil, "")
}

func TestReceiptKeysCoverEveryParameter(t *testing.T) {
	requireEveryFieldKeyed(t, visualParams{})
	requireEveryFieldKeyed(t, pdfCompareParams{})
	requireEveryFieldKeyed(t, pdfverify.Manifest{})
}

func receiptTestPDF(t *testing.T, gray string) string {
	t.Helper()
	content := gray + " g 10 10 40 30 re f"
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 80] /Resources << >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	p := filepath.Join(t.TempDir(), "p.pdf")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVisualReceipts(t *testing.T) {
	for _, tool := range []string{"pdftoppm", "pdfinfo"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip("Poppler unavailable")
		}
	}
	ref, cand := receiptTestPDF(t, "0.2"), receiptTestPDF(t, "0.3")
	dir := t.TempDir()
	run := func(extra ...string) (string, string, int) {
		var out, errs bytes.Buffer
		code := compareVisual(append([]string{"--reference", ref, "--candidate", cand, "--receipts", dir}, extra...), &out, &errs)
		return out.String(), errs.String(), code
	}
	var plainOut, plainErr bytes.Buffer
	plainCode := compareVisual([]string{"--reference", ref, "--candidate", cand}, &plainOut, &plainErr)
	first, e1, c1 := run()
	second, e2, c2 := run()
	if !strings.Contains(e1, "stored receipt") || !strings.Contains(e2, "reused receipt") {
		t.Fatalf("first %q, second %q", e1, e2)
	}
	if first != plainOut.String() || second != first || c1 != plainCode || c2 != plainCode || plainCode != 1 {
		t.Fatalf("reports differ:\nplain %s\nfirst %s\nsecond %s", plainOut.String(), first, second)
	}
	if _, e, _ := run("--fresh"); !strings.Contains(e, "stored receipt") {
		t.Fatalf("--fresh reused: %q", e)
	}
	if _, e, _ := run("--dpi", "72"); !strings.Contains(e, "stored receipt") {
		t.Fatalf("a changed parameter reused: %q", e)
	}
	if _, e, _ := run("--method", "legacy"); !strings.Contains(e, "stored receipt") {
		t.Fatalf("a changed method reused: %q", e)
	}
	// A changed input is a new key.
	if err := os.WriteFile(cand, []byte(strings.Replace(mustRead(t, cand), "0.3 g", "0.4 g", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, _ := run(); !strings.Contains(e, "stored receipt") {
		t.Fatalf("a changed input reused: %q", e)
	}
	// A receipt that fails verification is reported and the check runs.
	entries, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, p := range entries {
		if err := os.WriteFile(p, []byte(`{"key":{},"result":{},"result_sha256":"0"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, e, _ := run(); !strings.Contains(e, "failed verification") || !strings.Contains(e, "stored receipt") {
		t.Fatalf("a corrupt receipt: %q", e)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The reference caches give the uncached outputs, also when an entry is
// corrupt.
func TestReferenceCaches(t *testing.T) {
	for _, tool := range []string{"pdftoppm", "pdfinfo", "pdftotext", "qpdf"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("BOOKTOOL_REQUIRE_POPPLER") == "1" {
				t.Fatal(err)
			}
			t.Skip(tool + " unavailable")
		}
	}
	ref := receiptTestPDF(t, "0.2")
	for _, cand := range []string{receiptTestPDF(t, "0.2"), receiptTestPDF(t, "0.35")} {
		dir := t.TempDir()
		for _, cmd := range []struct {
			name string
			run  func([]string, io.Writer, io.Writer) int
			args []string
		}{
			{"visual", compareVisual, nil},
			{"pdf-compare", comparePDF, []string{"--mode", "edition"}},
		} {
			args := append([]string{"--reference", ref, "--candidate", cand}, cmd.args...)
			var plain, plainErr bytes.Buffer
			want := cmd.run(args, &plain, &plainErr)
			if want == 2 {
				t.Fatalf("%s failed: %s", cmd.name, plainErr.String())
			}
			for round := 0; round < 3; round++ {
				if round == 2 {
					entries, _ := filepath.Glob(filepath.Join(dir, "*.json"))
					for _, p := range entries {
						if err := os.WriteFile(p, []byte(`{"key":{},"result":{},"result_sha256":"0"}`), 0o644); err != nil {
							t.Fatal(err)
						}
					}
				}
				var out, errs bytes.Buffer
				code := cmd.run(append(args, "--reference-cache", dir), &out, &errs)
				if code != want || out.String() != plain.String() {
					t.Fatalf("%s round %d: exit %d against %d\n%s\nagainst\n%s\n%s", cmd.name, round, code, want, out.String(), plain.String(), errs.String())
				}
				if round == 2 && !strings.Contains(errs.String(), "failed verification") {
					t.Fatalf("%s: a corrupt cache entry was not reported: %q", cmd.name, errs.String())
				}
			}
		}
	}
}
