package units

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
)

const manuscript = `= Field notes
:doctype: book
:toc:
:toclevels: 1

= Part one

[#unit-0]
== Instrument 0

Record ((Sensor 0)). See <<unit-1,next>>.

= Part two

[#unit-1]
== Instrument 1

Record ((Sensor 1)). See <<unit-0,previous>>.
`

// The whole edition through the bundled extension and the contract, with
// Asciidoctor (skipped without it unless the environment requires it).
func TestContractOnConvertedEdition(t *testing.T) {
	if _, err := exec.LookPath("asciidoctor"); err != nil {
		if os.Getenv("BOOKTOOL_REQUIRE_ASCIIDOCTOR") == "1" {
			t.Fatal("asciidoctor is required")
		}
		t.Skip("asciidoctor is not installed")
	}
	for _, mode := range []string{"section", "sequence"} {
		dir := t.TempDir()
		assets := filepath.Join(dir, "assets")
		if err := asciidoc.ExtractAssets(assets); err != nil {
			t.Fatal(err)
		}
		index, err := os.ReadFile(filepath.Join(assets, "print_index.css"))
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]string{"book.adoc": manuscript, "layout.css": string(index) + layout,
			"units.json": strings.Replace(config, "%s", "", 1)}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("asciidoctor", "--failure-level", "WARN", "-r", filepath.Join(assets, "print_index.rb"),
			"-a", "stylesheet=layout.css", "-a", "linkcss", "-a", "tbk-index-anchors="+mode, "book.adoc")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		c, err := ReadConfig(filepath.Join(dir, "units.json"))
		if err != nil {
			t.Fatal(err)
		}
		r, err := Check(c)
		if err != nil {
			t.Fatal(err)
		}
		if mode == "section" && (!r.Passed || len(r.Units) != 4) {
			t.Fatal(r)
		}
		if mode == "sequence" && (r.Passed || r.Refusals[0].Rule != "index-anchors") {
			t.Fatal(r)
		}
	}
}
