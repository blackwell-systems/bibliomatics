package evidence

import (
	"strings"
	"testing"
)

func TestBoundFindings(t *testing.T) {
	r := Result{Status: "stale", ReceiptSHA256: "identity"}
	for i := 0; i < 110; i++ {
		r.Findings = append(r.Findings, "changed")
	}
	r.Findings = append(r.Findings, strings.Repeat("x", 5000))
	b := BoundFindings(r)
	if b.Status != r.Status || b.ReceiptSHA256 != r.ReceiptSHA256 || len(b.Findings) != 100 || b.FindingsOmitted != 11 || len(r.Findings) != 111 {
		t.Fatal(b)
	}
	b = BoundFindings(b)
	if b.FindingsOmitted != 11 {
		t.Fatal("lost prior omission count", b)
	}
}
