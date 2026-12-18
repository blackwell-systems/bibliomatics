package units

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// UnitAppearances declares the appearances (for example reading themes) a
// units build prints from one layout per unit, by the PL4 roles contract.
type UnitAppearances struct {
	Derive      string           `json:"derive"`
	Primary     string           `json:"primary"`
	Appearances []UnitAppearance `json:"appearances"`
}

// UnitAppearance is one appearance: its whole converted edition and output.
type UnitAppearance struct {
	Name   string `json:"name"`
	Entry  string `json:"entry"`
	Output string `json:"output"`
}

func (a *UnitAppearances) validate(c *Config) error {
	if a.Derive != "roles" {
		return fmt.Errorf("appearances.derive must be \"roles\"")
	}
	if len(a.Appearances) < 1 {
		return fmt.Errorf("appearances needs at least one appearance")
	}
	names, outputs := map[string]bool{}, map[string]bool{}
	primary := false
	for _, x := range a.Appearances {
		if !identifier.MatchString(x.Name) || names[x.Name] {
			return fmt.Errorf("appearance name %q is not a unique plain name", x.Name)
		}
		if x.Entry == "" || x.Output == "" || outputs[x.Output] {
			return fmt.Errorf("appearance %s needs an entry and its own output", x.Name)
		}
		names[x.Name], outputs[x.Output] = true, true
		if x.Name == a.Primary {
			primary = true
			if filepath.Clean(x.Entry) != filepath.Clean(c.Entry) {
				return fmt.Errorf("the primary appearance's entry must be the configuration's entry")
			}
		}
	}
	if !primary {
		return fmt.Errorf("appearances.primary %q is not an appearance", a.Primary)
	}
	if c.Render != nil && c.Render.Output != "" {
		return fmt.Errorf("render.output is not used with appearances (each appearance names its output)")
	}
	return nil
}

// appearanceSet is the role contract's result for one edition, prepared
// for driver Set renders of its units by appearance.NewDriverSet (the same
// preparation the appearances command uses).
type appearanceSet struct {
	names   []string // primary first
	outputs []string // absolute
	overlay map[string][]byte
	ds      *appearance.DriverSet
	digest  string
	roles   *appearance.RoleSet
}

// loadAppearances runs the role contract once on the whole editions,
// primary first.
func loadAppearances(c *Config) (*appearanceSet, error) {
	a := c.Appearances
	order := []UnitAppearance{}
	for _, x := range a.Appearances {
		if x.Name == a.Primary {
			order = append([]UnitAppearance{x}, order...)
		} else {
			order = append(order, x)
		}
	}
	var docs []*appearance.Document
	set := &appearanceSet{}
	for _, x := range order {
		d, err := appearance.Load(c.Path(x.Entry))
		if err != nil {
			return nil, err
		}
		docs = append(docs, d)
		set.names = append(set.names, x.Name)
		set.outputs = append(set.outputs, c.Path(x.Output))
	}
	rs, err := appearance.CheckRoles(docs, set.names)
	if err != nil {
		return nil, fmt.Errorf("role contract: %w", err)
	}
	if set.ds, err = appearance.NewDriverSet(rs, docs); err != nil {
		return nil, err
	}
	set.roles, set.overlay = rs, set.ds.Overlay
	// The appearance set digest: sentinel sheets, sentinels, and every
	// appearance's replacements and inlined theme images.
	h := sha256.New()
	hrefs := make([]string, 0, len(set.overlay))
	for href := range set.overlay {
		hrefs = append(hrefs, href)
	}
	sort.Strings(hrefs)
	for _, href := range hrefs {
		fmt.Fprintf(h, "sheet %s %s\n", href, textSHA(string(set.overlay[href])))
	}
	all := set.ds.For("")
	fmt.Fprintf(h, "sentinels %q\n", all.Sentinels)
	for _, x := range all.Appearances {
		fmt.Fprintf(h, "appearance %s %q\n", x.Name, x.Replace)
		froms := make([]string, 0, len(x.Images))
		for from := range x.Images {
			froms = append(froms, from)
		}
		sort.Strings(froms)
		for _, from := range froms {
			fmt.Fprintf(h, "image %s %s %s\n", x.Name, from, textSHA(x.Images[from]))
		}
	}
	set.digest = hex.EncodeToString(h.Sum(nil))
	return set, nil
}

// driverSet is the Set that prints every appearance of one document (a
// unit, probe or folio chunk) from its sentinel layout.
func (a *appearanceSet) driverSet(html string) *driver.Set {
	s := a.ds.For(html)
	if os.Getenv("BIBLIOMATICS_UNITS_SETTLE_PRINT") == "1" && len(s.Appearances) > 0 {
		// Research only: print the primary once more before the real prints
		// and discard it, to test whether the first print of a layout
		// differs in structure because of one-time steps before it.
		settle := s.Appearances[0]
		settle.Name = "settle-print"
		s.Appearances = append([]driver.Appearance{settle}, s.Appearances...)
	}
	return s
}

// setRecord is the render-cache output of a Set render: one PDF per
// appearance, written beside the record, with its digest.
type setRecord struct {
	SchemaVersion int               `json:"schema_version"`
	Digest        string            `json:"appearance_set_sha256"`
	PDFs          map[string]string `json:"pdfs"` // appearance -> SHA-256 of <record base>.<appearance>.pdf
}

func setPDFPath(record, name string) string {
	return strings.TrimSuffix(record, ".set.json") + "." + name + ".pdf"
}

// writeSet writes each appearance's PDF beside the final record path and
// the record to the staged output.
func (a *appearanceSet) writeSet(staged, final string, res *driver.Result) error {
	rec := setRecord{SchemaVersion: 1, Digest: a.digest, PDFs: map[string]string{}}
	for _, name := range a.names {
		d := res.Appearances[name]
		if d == nil || len(d.Refused) > 0 || len(d.PDF) == 0 {
			reason := "not printed"
			if d != nil && len(d.Refused) > 0 {
				reason = strings.Join(d.Refused, "; ")
			}
			return fmt.Errorf("appearance %s refused: %s", name, reason)
		}
		p := setPDFPath(final, name)
		if err := os.WriteFile(p+".partial", d.PDF, 0o644); err != nil {
			return err
		}
		if err := os.Rename(p+".partial", p); err != nil {
			return err
		}
		sum := sha256.Sum256(d.PDF)
		rec.PDFs[name] = hex.EncodeToString(sum[:])
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return os.WriteFile(staged, append(b, '\n'), 0o644)
}

// readSet returns each appearance's PDF of a cached Set render, requiring
// the record's appearance set and every PDF's digest.
func (a *appearanceSet) readSet(record string) (map[string]string, error) {
	b, err := os.ReadFile(record)
	if err != nil {
		return nil, err
	}
	var rec setRecord
	if err := json.Unmarshal(b, &rec); err != nil || rec.SchemaVersion != 1 || rec.Digest != a.digest {
		return nil, fmt.Errorf("set record %s is not for this appearance set", record)
	}
	out := map[string]string{}
	for _, name := range a.names {
		p := setPDFPath(record, name)
		sum, err := fileSHA(p)
		if err != nil || sum != rec.PDFs[name] {
			return nil, fmt.Errorf("set record %s: %s print missing or changed", record, name)
		}
		out[name] = p
	}
	return out, nil
}

// AppearanceRecord is one appearance's assembled output in the manifest.
type AppearanceRecord struct {
	Name             string            `json:"name"`
	Output           string            `json:"output"`
	OutputSHA256     string            `json:"output_sha256"`
	Pages            int               `json:"pages"`
	FolioSheetSHA256 string            `json:"folio_sheet_sha256"`
	Gates            map[string]string `json:"gates"`
	// Assembly is primary, "reused <appearance>" (that appearance's full
	// assembly rewrite applied to this appearance's concatenated prints) or
	// full with the first difference that refused the reuse.
	Assembly string `json:"assembly"`
	// Seconds are cumulative step times of this appearance's assembly.
	Seconds map[string]float64 `json:"seconds,omitempty"`
}

// artifactsPath is where the artifact version of a folio sheet is cached.
func artifactsPath(sheet string) string { return strings.TrimSuffix(sheet, ".pdf") + ".artifacts.pdf" }

// cachedArtifacts returns the folio sheet with its folios marked as
// artifacts, converting it once per sheet (sheets are cached across builds).
func cachedArtifacts(sheet, work string) (string, error) {
	cached := artifactsPath(sheet)
	if sum, err := os.ReadFile(cached + ".sha256"); err == nil {
		if want, err := fileSHA(sheet); err == nil && string(sum) == want {
			return cached, nil
		}
	}
	out := filepath.Join(work, "folios.pdf")
	if _, err := Artifacts(sheet, out, work); err != nil {
		return "", err
	}
	want, err := fileSHA(sheet)
	if err != nil {
		return "", err
	}
	if err := os.Rename(out, cached); err != nil {
		return "", err
	}
	return cached, os.WriteFile(cached+".sha256", []byte(want), 0o644)
}

// pageCount is a PDF's page count, from qpdf.
func pageCount(pdf string) (int, error) {
	out, err := exec.Command("qpdf", "--show-npages", pdf).Output()
	if err != nil {
		return 0, fmt.Errorf("qpdf --show-npages %s: %w", pdf, err)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

// sentinelLeak scans a printed PDF for the role set's sentinel colours with
// the driver's colour scanner, the same scan the appearances command runs;
// it describes the first hit ("" when none).
func sentinelLeak(pdf string, targets [][3]float64) (string, error) {
	b, err := os.ReadFile(pdf)
	if err != nil {
		return "", err
	}
	hits, err := driver.FindColors(b, targets)
	if err != nil {
		return "", fmt.Errorf("sentinel scan could not read %s: %w", pdf, err)
	}
	if len(hits) == 0 {
		return "", nil
	}
	h := hits[0]
	return fmt.Sprintf("%d sentinel colours printed (first in object %d, %s %.4f %.4f %.4f)", len(hits), h.Object, h.Where,
		h.Color[0], h.Color[1], h.Color[2]), nil
}
