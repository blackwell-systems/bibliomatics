package validation

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/execution"
)

func TestTestLinks(t *testing.T) {
	fs := mapFS{"examples/widget/main.go": "package main", "examples/widget/main_test.go": "package main\n\nfunc TestZeroWidget(t *testing.T) {}\n", "examples/empty/main.go": "package main"}
	for link, want := range map[string]string{
		"examples/widget:TestZeroWidget":     "",
		"examples/widget:TestZeroWidget/sub": "",
		"examples/widget:TestRenamedWidget":  "test TestRenamedWidget not found in examples/widget",
		"examples/empty:TestX":               "no Go test files in examples/empty",
		"../escape:TestX":                    "root-relative",
		"examples/widget":                    "dir:TestName",
		"examples/widget:Test Bad":           "invalid test name",
		"examples/widget:notATest":           "must be a Go Test, Benchmark, Fuzz or Example function",
		"examples/widget:Testify":            "must be a Go Test",
		"examples/widget:BenchmarkRender":    "test BenchmarkRender not found",
		"examples/widget:Example_render":     "test Example_render not found",
	} {
		err := ResolveTestLink(link, fs)
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s: %v", link, err)
		}
	}
}

func TestClaimBindingAndFreshness(t *testing.T) {
	d := depDoc()
	fs := mapFS{
		"examples/widget/main.go": "a", "examples/widget/stdout.txt": "c", "examples/widget/main_test.go": "package main\nfunc TestZeroWidget(t *testing.T) {}\n",
		"examples/loose.go": "d", "book/diagrams/flow.svg.tmpl": "e", "book/style/light.css": "f", "tools/gen.go": "h", "book/img/photo.png": "i",
	}
	in := DependencyInputs{
		DerivedAssets: dependencyRules(),
		Examples:      []execution.Example{{ID: "widget", Sources: []string{"examples/widget/main.go"}, Stdout: "examples/widget/stdout.txt"}},
	}
	claims := []EditorialEntry{
		{ID: "code-claim", Section: "sec-code", Claim: "c", Evidence: "e", Status: "verified", VerifiedAgainst: "v", Tests: []string{"examples/widget:TestZeroWidget"}},
		{ID: "figure-claim", Section: "sec-figure", Claim: "c", Evidence: "e", Status: "verified", VerifiedAgainst: "v"},
		{ID: "legacy", Section: "sec-code", Claim: "c", Evidence: "e", Status: "verified", VerifiedAgainst: "v"},
		{ID: "open", Section: "sec-code", Claim: "c", Evidence: "e", Status: "pending"},
	}
	bind := func(i int) {
		b, err := BindClaim(d, claims[i], ResolveSectionInputs(d, in, fs), fs, "abcdef0")
		if err != nil {
			t.Fatal(err)
		}
		claims[i].VerifiedBinding = &b
	}
	bind(0)
	bind(1)
	states := func() string {
		r := ClaimFreshness(d, claims, ResolveSectionInputs(d, in, fs), fs)
		out := []string{}
		for _, c := range r.Claims {
			out = append(out, c.ID+"="+c.State)
		}
		return strings.Join(out, ",")
	}
	if got := states(); got != "code-claim=fresh,figure-claim=fresh,legacy=unbound,open=pending" {
		t.Fatal(got)
	}
	// A linked test's package is a dependency: editing it stales only the
	// claim that links it.
	fs["examples/widget/main_test.go"] += "// edit\n"
	if got := states(); got != "code-claim=stale,figure-claim=fresh,legacy=unbound,open=pending" {
		t.Fatal(got)
	}
	fs["examples/widget/main_test.go"] = "package main\nfunc TestZeroWidget(t *testing.T) {}\n"
	// A changed figure input stales only the figure claim.
	fs["book/style/light.css"] = "changed"
	if got := states(); got != "code-claim=fresh,figure-claim=stale,legacy=unbound,open=pending" {
		t.Fatal(got)
	}
	fs["book/style/light.css"] = "f"
	// Editing the section text stales its claims; a renamed test is reported.
	d.Nodes[3].Attributes["source"] = "changed listing"
	fs["examples/widget/main_test.go"] = "package main\nfunc TestRenamed(t *testing.T) {}\n"
	r := ClaimFreshness(d, claims, ResolveSectionInputs(d, in, fs), fs)
	if r.Claims[0].State != ClaimStale || r.Claims[0].Reason != "section content changed since verification" || r.MissingTests != 1 || r.Claims[0].Tests[0].Found {
		t.Fatalf("%+v", r.Claims[0])
	}
	// Binding refuses unresolvable dependencies and missing tests.
	delete(fs, "book/diagrams/flow.svg.tmpl")
	if _, err := BindClaim(d, claims[1], ResolveSectionInputs(d, in, fs), fs, ""); err == nil || !strings.Contains(err.Error(), "cannot be resolved") {
		t.Fatal(err)
	}
	if _, err := BindClaim(d, claims[0], ResolveSectionInputs(d, in, fs), fs, ""); err == nil || !strings.Contains(err.Error(), "TestZeroWidget not found") {
		t.Fatal(err)
	}
}

func TestBindingAndTestLinkValidation(t *testing.T) {
	hex := strings.Repeat("a", 64)
	good := &ClaimBinding{Version: ClaimBindingVersion, Revision: "abcdef0", Section: hex, Dependencies: hex}
	known := func(string) bool { return true }
	cases := map[string]EditorialEntry{
		"": {ID: "a", Section: "s", Claim: "c", Evidence: "e", Status: "verified", VerifiedAgainst: "v", VerifiedBinding: good, Tests: []string{"examples/w:TestA"}},
		"content binding on a claim that is not verified": {ID: "a", Section: "s", Claim: "c", Evidence: "e", Status: "pending", VerifiedBinding: good},
		"invalid content binding":                         {ID: "a", Section: "s", Claim: "c", Evidence: "e", Status: "verified", VerifiedAgainst: "v", VerifiedBinding: &ClaimBinding{Version: "v0", Section: hex, Dependencies: hex}},
		"invalid or repeated test link":                   {ID: "a", Section: "s", Claim: "c", Evidence: "e", Status: "pending", Tests: []string{"examples/w:TestA", "examples/w:TestA"}},
	}
	for want, row := range cases {
		issues := EditorialIssues("claims", []EditorialEntry{row}, known)
		if (want == "") != (len(issues) == 0) || (want != "" && (len(issues) != 1 || !strings.Contains(issues[0].Message, want))) {
			t.Fatalf("%q: %+v", want, issues)
		}
	}
	// Rows without the new fields gain no keys in editorial.json.
	b, _ := json.Marshal(EditorialEntry{ID: "a", Status: "pending"})
	if strings.Contains(string(b), "verified_binding") || strings.Contains(string(b), "tests") {
		t.Fatal(string(b))
	}
}

// check reports a linked test that no longer exists under the claims rule.
func TestCheckReportsMissingLinkedTest(t *testing.T) {
	c := fixture(t)
	c.Config.Claims = "claims.json"
	write(t, c, "findings.json", "[]")
	write(t, c, "examples/widget/main_test.go", "package main\nfunc TestZeroWidget(t *testing.T) {}\n")
	write(t, c, "claims.json", `[{"id":"widget-zero","section":"base","claim":"c","evidence":"e","status":"pending","tests":["examples/widget:TestZeroWidget"]}]`)
	consumeFixture(t, c)
	c.Editorial(false)
	if len(c.Diagnostics) != 0 {
		t.Fatal(messages(c))
	}
	write(t, c, "examples/widget/main_test.go", "package main\nfunc TestRenamedWidget(t *testing.T) {}\n")
	c.Diagnostics = nil
	c.Editorial(false)
	if len(c.Diagnostics) != 1 || c.Diagnostics[0].Rule != "claims" || c.Diagnostics[0].Where != "widget-zero" || !strings.Contains(c.Diagnostics[0].Message, "linked test not found: examples/widget:TestZeroWidget") {
		t.Fatalf("%+v", c.Diagnostics)
	}
}
