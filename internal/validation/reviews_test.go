package validation

import (
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/document"
)

// reviewDoc is a synthetic snapshot: two sections with prose, the second
// showing a figure, and a nested subsection.
func reviewDoc(alphaText string, extraLines int) document.Document {
	line := func(n int) *int { n += extraLines; return &n }
	zero := 0
	one := 1
	return document.Document{SchemaVersion: 1, Format: "asciidoc", Entry: "book/book.adoc", Nodes: []document.Node{
		{Kind: "document", Path: "book/book.adoc", Line: line(1)},
		{Kind: "section", ID: "sec-alpha", Title: "Alpha", Path: "book/book.adoc", Line: line(3), Parent: &zero, Attributes: map[string]any{"level": 1, "title_source": "Alpha"}},
		{Kind: "paragraph", Path: "book/book.adoc", Line: line(5), Parent: &one, Attributes: map[string]any{"prose_source": alphaText}},
		{Kind: "section", ID: "sec-beta", Title: "Beta", Path: "book/book.adoc", Line: line(9), Parent: &zero, Attributes: map[string]any{"level": 1, "title_source": "Beta"}},
		{Kind: "image", Path: "book/book.adoc", Line: line(11), Parent: ptr(3), Attributes: map[string]any{"target": "beta.svg", "imagesdir": "figures"}},
		{Kind: "section", ID: "sec-beta-detail", Title: "Detail", Path: "book/book.adoc", Line: line(13), Parent: ptr(3), Attributes: map[string]any{"level": 2, "title_source": "Detail"}},
		{Kind: "paragraph", Path: "book/book.adoc", Line: line(15), Parent: ptr(5), Attributes: map[string]any{"prose_source": "Detail text."}},
	}, Catalog: []string{"sec-alpha", "sec-beta", "sec-beta-detail"}}
}

func ptr(n int) *int { return &n }

// fakeFS hashes files through a digest function and lists nothing.
type fakeFS struct{ digest func(string) (string, bool) }

func (f fakeFS) Digest(p string) (string, bool) { return f.digest(p) }
func (f fakeFS) Glob(p string) []string {
	if _, ok := f.digest(p); ok {
		return []string{p}
	}
	return nil
}
func (f fakeFS) List(string) []string       { return nil }
func (f fakeFS) Read(string) ([]byte, bool) { return nil, false }
func (f fakeFS) Walk(string) []string       { return nil }

func inputsFor(d document.Document, digest func(string) (string, bool)) SectionInputs {
	if digest == nil {
		return ResolveSectionInputs(d, DependencyInputs{}, nil)
	}
	return ResolveSectionInputs(d, DependencyInputs{}, fakeFS{digest})
}

func digests(d document.Document) map[string]string {
	out := map[string]string{}
	for _, c := range d.SectionContents() {
		out[c.Anchor] = c.Digest
	}
	return out
}

// An edit changes only its own section; moved lines change nothing.
func TestSectionFingerprintIsLocal(t *testing.T) {
	base := digests(reviewDoc("Alpha text.", 0))
	if len(base) != 3 {
		t.Fatal(base)
	}
	if moved := digests(reviewDoc("Alpha text.", 40)); moved["sec-alpha"] != base["sec-alpha"] || moved["sec-beta"] != base["sec-beta"] {
		t.Fatal("line numbers changed a fingerprint")
	}
	edited := digests(reviewDoc("Alpha text, revised.", 0))
	if edited["sec-alpha"] == base["sec-alpha"] || edited["sec-beta"] != base["sec-beta"] || edited["sec-beta-detail"] != base["sec-beta-detail"] {
		t.Fatal("edit was not local to its section")
	}
	for _, c := range reviewDoc("Alpha text.", 0).SectionContents() {
		if c.Anchor == "sec-beta" && (len(c.Assets) != 1 || c.Assets[0].Target != "beta.svg") {
			t.Fatal(c.Assets)
		}
		if c.Version != document.SectionFingerprintVersion {
			t.Fatal(c.Version)
		}
	}
	if p, ok := SectionAssetPath("book/book.adoc", document.SectionAsset{Target: "beta.svg", ImagesDir: "figures"}); !ok || p != "book/figures/beta.svg" {
		t.Fatal(p)
	}
	// The same figure fingerprints alike from a standalone entry elsewhere.
	standalone := reviewDoc("Alpha text.", 0)
	standalone.Entry = "book/sample/review.adoc"
	standalone.Nodes[4].Attributes["imagesdir"] = "../figures"
	if digests(standalone)["sec-beta"] != base["sec-beta"] {
		t.Fatal("figure fingerprint depends on the entry")
	}
	for _, a := range []document.SectionAsset{{Target: "https://example.com/x.png"}, {Target: "/abs.png"}, {Target: "../../x.png"}} {
		if _, ok := SectionAssetPath("book/book.adoc", a); ok {
			t.Fatalf("resolved %+v", a)
		}
	}
}

func record(id string, d document.Document, anchors ...string) ReviewRecord {
	cur := map[string]string{}
	for _, c := range d.SectionContents() {
		cur[c.Anchor] = c.Digest
	}
	r := ReviewRecord{ID: id, Revision: "0123456789abcdef0123456789abcdef01234567", Role: "technical", Method: "ai-assisted", Evidence: "https://example.com/review"}
	for _, a := range anchors {
		r.Sections = append(r.Sections, ReviewSection{a, document.SectionFingerprintVersion, cur[a]})
	}
	return r
}

func TestReviewIssues(t *testing.T) {
	d := reviewDoc("Alpha text.", 0)
	sections := map[string]bool{"sec-alpha": true, "sec-beta": true}
	known := func(a string) bool { return sections[a] }
	anchor := func(a string) bool { return sections[a] || a == "fig-1" }
	finding := func(id string) bool { return id == "f1" }
	good := record("r1", d, "sec-alpha")
	good.Findings = []ReviewObservation{{"f1", "open"}}
	if issues := ReviewIssues([]ReviewRecord{good}, anchor, known, finding); len(issues) != 0 {
		t.Fatal(issues)
	}
	mutate := func(f func(*ReviewRecord)) ReviewRecord { r := record("r1", d, "sec-alpha"); f(&r); return r }
	for want, r := range map[string]ReviewRecord{
		"revision must be":            mutate(func(r *ReviewRecord) { r.Revision = "HEAD" }),
		"method must be":              mutate(func(r *ReviewRecord) { r.Method = "approved" }),
		"role and evidence required":  mutate(func(r *ReviewRecord) { r.Evidence = " " }),
		"at least one reviewed":       mutate(func(r *ReviewRecord) { r.Sections = nil }),
		"not a section anchor: fig-1": mutate(func(r *ReviewRecord) { r.Sections[0].Anchor = "fig-1" }),
		"unsupported section finger":  mutate(func(r *ReviewRecord) { r.Sections[0].Version = "section-content-v0" }),
		"invalid section fingerprint": mutate(func(r *ReviewRecord) { r.Sections[0].SHA256 = "abc" }),
		"section listed twice":        mutate(func(r *ReviewRecord) { r.Sections = append(r.Sections, r.Sections[0]) }),
		"unknown finding f9":          mutate(func(r *ReviewRecord) { r.Findings = []ReviewObservation{{"f9", "open"}} }),
		"observed finding status":     mutate(func(r *ReviewRecord) { r.Findings = []ReviewObservation{{"f1", "fixed"}} }),
		"invalid asset digest":        mutate(func(r *ReviewRecord) { r.Assets = []ReviewAsset{{"a.svg", "x"}} }),
	} {
		issues := ReviewIssues([]ReviewRecord{r}, anchor, known, finding)
		if len(issues) != 1 || !strings.Contains(issues[0].Message, want) {
			t.Fatalf("%s: %+v", want, issues)
		}
	}
	// A section renamed or deleted since the review is history, not an error.
	gone := record("r1", d, "sec-alpha")
	gone.Sections[0].Anchor = "sec-renamed-away"
	if issues := ReviewIssues([]ReviewRecord{gone}, anchor, known, finding); len(issues) != 0 {
		t.Fatal(issues)
	}
	if issues := ReviewIssues([]ReviewRecord{good, good}, anchor, known, finding); len(issues) != 1 || !strings.Contains(issues[0].Message, "duplicate review ID") {
		t.Fatal(issues)
	}
	if issues := ReviewIssues([]ReviewRecord{good}, anchor, known, nil); len(issues) != 1 || !strings.Contains(issues[0].Message, "need the findings registry") {
		t.Fatal(issues)
	}
	for _, bad := range []string{`{"id":"r1"}`, `[{"id":"r1","approved":true}]`, `null`, `[] []`} {
		if _, err := DecodeReviews([]byte(bad)); err == nil {
			t.Fatalf("decoded %s", bad)
		}
	}
}

func TestReviewFreshness(t *testing.T) {
	reviewed := reviewDoc("Alpha text.", 0)
	r1 := record("r1", reviewed, "sec-alpha", "sec-beta")
	r1.Assets = []ReviewAsset{{"book/figures/beta.svg", strings.Repeat("a", 64)}}
	r1.Findings = []ReviewObservation{{"f1", "open"}, {"f2", "open"}, {"f3", "open"}}
	r2 := record("r2", reviewed, "sec-alpha")
	r2.Findings = []ReviewObservation{{"f1", "resolved"}, {"f2", "open"}}
	rows := []ReviewRecord{r1, r2}
	status := map[string]string{"f1": "open", "f2": "open"}
	file := strings.Repeat("a", 64)
	digest := func(p string) (string, bool) { return file, p == "book/figures/beta.svg" }

	state := func(r ReviewReport, anchor string) string {
		for _, s := range r.Sections {
			if s.Anchor == anchor {
				return s.State
			}
		}
		return ""
	}
	// Unchanged content and figure: fresh; the subsection was never reviewed.
	r := ReviewFreshness(reviewed, rows, status, inputsFor(reviewed, digest), []string{"sec-beta-detail", "sec-gone"})
	if state(r, "sec-alpha") != ReviewFresh || state(r, "sec-beta") != ReviewFresh || state(r, "sec-beta-detail") != ReviewNotReviewed || state(r, "sec-gone") != ReviewMissing {
		t.Fatalf("%+v", r.Sections)
	}
	// Editing alpha stales alpha only; beta keeps its state.
	edited12 := reviewDoc("Alpha text, revised.", 12)
	r = ReviewFreshness(edited12, rows, status, inputsFor(edited12, digest), nil)
	if state(r, "sec-alpha") != ReviewStale || state(r, "sec-beta") != ReviewFresh {
		t.Fatalf("%+v", r.Sections)
	}
	// A changed figure stales beta; an unrecorded or unreadable one is unknown.
	file = strings.Repeat("b", 64)
	if r = ReviewFreshness(reviewed, rows, status, inputsFor(reviewed, digest), nil); state(r, "sec-beta") != ReviewStale {
		t.Fatalf("%+v", r.Sections)
	}
	if r = ReviewFreshness(reviewed, rows, status, inputsFor(reviewed, nil), nil); state(r, "sec-beta") != ReviewUnknown {
		t.Fatalf("%+v", r.Sections)
	}
	r1.Assets = nil
	if r = ReviewFreshness(reviewed, []ReviewRecord{r1}, status, inputsFor(reviewed, digest), nil); state(r, "sec-beta") != ReviewUnknown {
		t.Fatalf("%+v", r.Sections)
	}
	// Finding history: f1 resolved then open again in the registry is
	// reopened; f2 observed open twice is carried forward; f3 is gone.
	r = ReviewFreshness(reviewed, rows, status, inputsFor(reviewed, digest), nil)
	h := map[string]FindingHistory{}
	for _, f := range r.Findings {
		h[f.ID] = f
	}
	if !h["f1"].Reopened || h["f1"].CarriedForward || !h["f2"].CarriedForward || h["f2"].Reopened || h["f3"].Current != ReviewMissing || len(h["f1"].Observations) != 2 {
		t.Fatalf("%+v", r.Findings)
	}
	// Reopened by a later review, even while the registry says resolved.
	r3 := record("r3", reviewed, "sec-alpha")
	r3.Findings = []ReviewObservation{{"f1", "open"}}
	r = ReviewFreshness(reviewed, []ReviewRecord{r2, r3}, map[string]string{"f1": "resolved"}, inputsFor(reviewed, nil), nil)
	if !r.Findings[0].Reopened || r.Sections[0].Roles[0].Latest != "r3" {
		t.Fatalf("%+v", r)
	}
	// Roles roll up separately: a fresh layout review does not mask a stale
	// technical one, and the section reports the least current.
	edited := reviewDoc("Alpha text, revised.", 0)
	technical := record("t1", reviewed, "sec-alpha")
	layout := record("l1", edited, "sec-alpha")
	layout.Role = "layout"
	r = ReviewFreshness(edited, []ReviewRecord{technical, layout}, nil, inputsFor(edited, nil), nil)
	if r.Sections[0].State != ReviewStale || len(r.Sections[0].Roles) != 2 || r.Sections[0].Roles[1].State != ReviewFresh {
		t.Fatalf("%+v", r.Sections)
	}
	// A reviewed section that no longer exists is missing, not an error.
	gone := record("g1", reviewed, "sec-alpha")
	gone.Sections[0].Anchor = "sec-removed"
	if r = ReviewFreshness(reviewed, []ReviewRecord{gone}, nil, inputsFor(reviewed, nil), nil); r.Sections[0].State != ReviewMissing || r.Reviews[0].Sections[0].State != ReviewMissing {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Limits, "No review is acceptance or approval") {
		t.Fatal(r.Limits)
	}
}

// check validates a configured review registry; none configured changes
// nothing.
func TestCheckReviews(t *testing.T) {
	c := fixture(t)
	consumeFixture(t, c)
	c.Reviews()
	if len(c.Diagnostics) != 0 {
		t.Fatal(messages(c))
	}
	c.Config.Reviews = "reviews.json"
	write(t, c, "findings.json", `[{"id":"f1","section":"base","description":"d","severity":"note","status":"open"}]`)
	write(t, c, "reviews.json", `[{"id":"r1","revision":"0123abc","role":"technical","method":"human","evidence":"e","sections":[{"anchor":"base","version":"section-content-v1","sha256":"`+strings.Repeat("0", 64)+`"}],"findings":[{"id":"f1","observed":"open"},{"id":"f2","observed":"open"}]}]`)
	c.Reviews()
	if got := messages(c); got != "unknown finding f2" {
		t.Fatal(got)
	}
	// A reviewed section since renamed away is history; an anchor that is not
	// a section is still an error.
	c.Diagnostics = nil
	write(t, c, "reviews.json", `[{"id":"r1","revision":"0123abc","role":"technical","method":"human","evidence":"e","sections":[{"anchor":"renamed-away","version":"section-content-v1","sha256":"`+strings.Repeat("0", 64)+`"}]}]`)
	c.Reviews()
	if len(c.Diagnostics) != 0 {
		t.Fatal(messages(c))
	}
	c.Diagnostics = nil
	write(t, c, "reviews.json", `[{"id":"r1","approved_by":"someone"}]`)
	c.Reviews()
	if got := messages(c); !strings.Contains(got, "invalid review registry") || !strings.Contains(got, "approved_by") {
		t.Fatal(got)
	}
}
