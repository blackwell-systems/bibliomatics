package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*Binding, Request, map[string][]byte) {
	t.Helper()
	b, err := NewBinding(strings.Repeat("a", 64), "light", []string{"chapters/a.adoc", "chapters/b.adoc"})
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string][]byte{"chapters/a.adoc": []byte("before a"), "chapters/b.adoc": []byte("before b")}
	req := Request{SchemaVersion: 1, BaseReceipt: strings.Repeat("b", 64), Edits: []Edit{
		{Path: "chapters/b.adoc", BeforeSHA256: hash(sources["chapters/b.adoc"]), Replacement: "after b"},
		{Path: "chapters/a.adoc", BeforeSHA256: hash(sources["chapters/a.adoc"]), Replacement: "after a"},
	}}
	return b, req, sources
}

func TestProposalDeterministicAndImmutable(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	p, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil {
		t.Fatal(err)
	}
	req.Edits[0], req.Edits[1] = req.Edits[1], req.Edits[0]
	q, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil || q.Digest() != p.Digest() || string(p.CanonicalJSON()) != string(q.CanonicalJSON()) {
		t.Fatal("unstable proposal", err)
	}
	m := p.Manifest()
	m.Changes[0].After = "tampered"
	raw := p.CanonicalJSON()
	raw[0] = 0
	candidate, err := p.Candidate(ctx, b, p.Digest(), req.BaseReceipt, sources)
	if err != nil || string(candidate["chapters/a.adoc"]) != "after a" || string(sources["chapters/a.adoc"]) != "before a" {
		t.Fatal(candidate, err)
	}
	candidate["chapters/a.adoc"][0] = 'X'
	candidate, err = p.Candidate(ctx, b, p.Digest(), req.BaseReceipt, sources)
	if err != nil || string(candidate["chapters/a.adoc"]) != "after a" {
		t.Fatal("mutable proposal", err)
	}
	sources["chapters/b.adoc"][0] = 'X'
	if got, err := p.Candidate(ctx, b, p.Digest(), req.BaseReceipt, sources); !errors.Is(err, ErrStale) || got != nil {
		t.Fatal("partial candidate escaped", got, err)
	}
}

func TestProposalAuthorityAndBounds(t *testing.T) {
	ctx := context.Background()
	b, req, sources := fixture(t)
	p, err := Prepare(ctx, b, req.BaseReceipt, req, sources)
	if err != nil {
		t.Fatal(err)
	}
	limited, err := NewBinding(b.publication, b.edition, []string{"chapters/a.adoc"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, limited, req.BaseReceipt, req, sources); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	if got, err := p.Candidate(ctx, limited, p.Digest(), req.BaseReceipt, sources); !errors.Is(err, ErrDenied) || got != nil {
		t.Fatal(got, err)
	}
	if _, err := p.Candidate(ctx, b, strings.Repeat("0", 64), req.BaseReceipt, sources); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, b, strings.Repeat("0", 64), req, sources); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	for _, name := range []string{"../book.adoc", "chapters/../book.adoc", "chapters/.git/config.adoc", "chapters/CON.adoc", "chapters/a\\b.adoc", "chapters/a.adoc:stream", "claims.json", "examples/main.go", "chapters//a.adoc"} {
		if _, err := NewBinding(b.publication, b.edition, []string{name}); !errors.Is(err, ErrInvalid) {
			t.Fatal(name, err)
		}
	}
	req.Edits[0].Replacement = strings.Repeat("x", MaxFileBytes+1)
	if _, err := Prepare(ctx, b, req.BaseReceipt, req, sources); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := p.Candidate(canceled, b, p.Digest(), req.BaseReceipt, sources); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestProposalDecode(t *testing.T) {
	_, req, _ := fixture(t)
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeRequest(raw); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		string(raw) + "{}",
		strings.Replace(string(raw), `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1),
		strings.Replace(string(raw), `"schema_version":1`, `"Schema_Version":1`, 1),
		strings.Replace(string(raw), `"replacement":"after b"`, `"replacement":null`, 1),
		strings.Replace(string(raw), `"replacement":"after b"`, `"replacement":"after b","replacement":"changed"`, 1),
		strings.Replace(string(raw), `"replacement":"after b"`, `"replacement":"after b","command":"shell"`, 1),
		strings.Replace(string(raw), `"chapters/b.adoc"`, `"chapters/A.adoc"`, 1),
	} {
		if _, err := DecodeRequest([]byte(text)); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid request accepted", err)
		}
	}
	if _, err := DecodeRequest([]byte(strings.Repeat(" ", MaxRequestBytes+1))); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}
