package units

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/blackwell-systems/bibliomatics/internal/appearance"
	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

var imgSrc = regexp.MustCompile(`<img\b[^>]*\ssrc="([^"]*)"`)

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

// appearanceSet is the role contract's result for one edition, ready for
// driver Set renders of its units.
type appearanceSet struct {
	names     []string // primary first
	outputs   []string // absolute
	overlay   map[string][]byte
	sentinels []string
	replace   [][][2]string
	images    []map[string]string // theme image source -> data URL
	digest    string
	roles     *appearance.RoleSet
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
	set := &appearanceSet{overlay: map[string][]byte{}}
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
	set.roles, set.sentinels = rs, rs.Sentinels()
	h := sha256.New()
	hrefs := make([]string, 0, len(rs.Sheets))
	for href := range rs.Sheets {
		hrefs = append(hrefs, href)
	}
	sort.Strings(hrefs)
	for _, href := range hrefs {
		set.overlay[path.Clean(href)] = []byte(rs.Sheets[href])
		fmt.Fprintf(h, "sheet %s %s\n", path.Clean(href), textSHA(rs.Sheets[href]))
	}
	for i, name := range set.names {
		set.replace = append(set.replace, rs.Replacements(i))
		inline := map[string]string{}
		var froms []string
		for from := range rs.Images[name] {
			froms = append(froms, from)
		}
		sort.Strings(froms)
		for _, from := range froms {
			du, err := imageDataURL(filepath.Join(docs[i].Dir, filepath.FromSlash(rs.Images[name][from])))
			if err != nil {
				return nil, err
			}
			inline[from] = du
			fmt.Fprintf(h, "image %s %s %s\n", name, from, textSHA(du))
		}
		set.images = append(set.images, inline)
		fmt.Fprintf(h, "appearance %s %q\n", name, set.replace[i])
	}
	fmt.Fprintf(h, "sentinels %q\n", set.sentinels)
	set.digest = hex.EncodeToString(h.Sum(nil))
	return set, nil
}

// imageDataURL inlines a theme image, as the appearances command does.
func imageDataURL(name string) (string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	var mime string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg":
		mime = "image/svg+xml"
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	default:
		return "", fmt.Errorf("unsupported theme image format: %s", name)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

// driverSet is the Set that prints every appearance of one document (a
// unit, probe or folio chunk) from its sentinel layout.
func (a *appearanceSet) driverSet(html string) *driver.Set {
	s := &driver.Set{Sentinels: a.sentinels}
	for i, name := range a.names {
		s.Appearances = append(s.Appearances, driver.Appearance{Name: name, Replace: a.replace[i], Images: a.images[i],
			ImageCount: themedCount(html, a.images[i])})
	}
	return s
}

// themedCount counts the theme images a document shows: img sources that
// the appearance replaces (compared without a leading "./").
func themedCount(html string, images map[string]string) int {
	if len(images) == 0 {
		return 0
	}
	keys := map[string]bool{}
	for k := range images {
		keys[strings.TrimPrefix(k, "./")] = true
	}
	n := 0
	for _, m := range imgSrc.FindAllStringSubmatch(html, -1) {
		if keys[strings.TrimPrefix(m[1], "./")] {
			n++
		}
	}
	return n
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
}

// pageCount is a PDF's page count, from qpdf.
func pageCount(pdf string) (int, error) {
	out, err := exec.Command("qpdf", "--show-npages", pdf).Output()
	if err != nil {
		return 0, fmt.Errorf("qpdf --show-npages %s: %w", pdf, err)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}
