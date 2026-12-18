package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Set lists the appearances to print from one layout. The layout is of the
// sentinel stylesheets (Options.Overlay); every appearance, the primary
// included, replaces each sentinel with its own value.
type Set struct {
	Sentinels   []string
	Appearances []Appearance
	// FullResidue also walks the computed color paint of every element and
	// of its ::marker, ::before, ::after and ::first-letter boxes; by
	// default the residue check covers inline values, style rules and, when
	// a sentinel is not a color, computed non-color paint.
	FullResidue bool
}

// Appearance is one appearance's replacements.
type Appearance struct {
	Name string
	// Replace lists sentinel-to-value pairs, applied in order to every
	// inline style value of the laid-out pages.
	Replace [][2]string
	// Images maps an image source as written in the HTML to its
	// replacement URL (a data URL).
	Images map[string]string
	// ImageCount is how many images must be replaced.
	ImageCount int
}

// Derived is one printed appearance and what its checks found.
type Derived struct {
	PDF      []byte       `json:"-"`
	Checks   *Checks      `json:"checks"`
	Geometry *Fingerprint `json:"geometry"`
	Refused  []string     `json:"refused,omitempty"`
	Seconds  float64      `json:"seconds"`
	// Phases times each step of this print in seconds: transform (with
	// its residue check), fingerprint, settle (the viewer body's status),
	// fonts, print (the browser's
	// printToPDF), read (streaming the PDF out), postprocess, restore and
	// restore_fingerprint.
	Phases map[string]float64 `json:"phases"`
}

// Checks is what the in-page transform reports.
type Checks struct {
	Replaced      int      `json:"replaced"`
	ReplacedRules int      `json:"replaced_rules"`
	Images        int      `json:"images"`
	ImageErrors   []string `json:"image_errors"`
	Residue       []string `json:"residue"`
	ResidueCount  int      `json:"residue_count"`
	// NarrowCount is what the narrow checks alone found (equal to
	// ResidueCount in narrow mode).
	NarrowCount int `json:"narrow_count"`
	// Milliseconds times the in-page steps: swap (inline values and style
	// rules), images (swap and decode) and residue.
	Milliseconds map[string]float64 `json:"ms"`
}

// Fingerprint identifies the laid-out geometry.
type Fingerprint struct {
	Pages             int    `json:"pages"`
	Elements          int    `json:"elements"`
	Texts             int    `json:"texts"`
	Images            int    `json:"images"`
	EmptyPages        int    `json:"empty_pages"`
	AllPageContainers int    `json:"all_page_containers"`
	SHA256            string `json:"sha256"`
}

const pageSelector = "#vivliostyle-viewer-viewport > div > div > div[data-vivliostyle-page-container]"

func (p *page) fingerprint() (*Fingerprint, error) {
	if err := p.call("Emulation.setEmulatedMedia", map[string]any{"media": "print"}, nil); err != nil {
		return nil, err
	}
	defer func() { _ = p.call("Emulation.setEmulatedMedia", map[string]any{"media": ""}, nil) }()
	var r struct {
		Fingerprint
		Text string `json:"text"`
	}
	if err := p.evaluate(fingerprintScript+"("+quote(pageSelector)+")", false, &r); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(r.Text))
	f := r.Fingerprint
	f.SHA256 = hex.EncodeToString(sum[:])
	return &f, nil
}

func quote(s string) string {
	b := []byte{'"'}
	for _, c := range []byte(s) {
		if c == '"' || c == '\\' {
			b = append(b, '\\')
		}
		b = append(b, c)
	}
	return string(append(b, '"'))
}

// renderSet prints every appearance of o.Set from the current layout.
func renderSet(p *page, o Options, res *Result, lap func(string)) error {
	base, err := p.fingerprint()
	if err != nil {
		return err
	}
	if base.Pages == 0 || base.EmptyPages > 0 || base.Texts == 0 || base.Pages != base.AllPageContainers {
		return fmt.Errorf("the layout has no usable geometry fingerprint")
	}
	res.Geometry = base
	res.Appearances = map[string]*Derived{}
	lap("fingerprint")
	for i, a := range o.Set.Appearances {
		last := i == len(o.Set.Appearances)-1
		began := time.Now()
		d := &Derived{Checks: &Checks{}, Phases: map[string]float64{}}
		mark := time.Now()
		phase := func(name string) {
			d.Phases[name] += time.Since(mark).Seconds()
			mark = time.Now()
		}
		res.Appearances[a.Name] = d
		arg := map[string]any{"selector": pageSelector, "replace": a.Replace, "images": a.Images,
			"sentinels": o.Set.Sentinels, "full": o.Set.FullResidue}
		if err := p.evaluate(callScript(transformScript, arg), true, d.Checks); err != nil {
			return fmt.Errorf("%s: transform: %w", a.Name, err)
		}
		phase("transform")
		if d.Checks.ResidueCount > 0 {
			sample := d.Checks.Residue
			if len(sample) > 5 {
				sample = sample[:5]
			}
			d.Refused = append(d.Refused, fmt.Sprintf("%d sentinel values remain (%s)", d.Checks.ResidueCount, strings.Join(sample, "; ")))
		}
		if len(d.Checks.ImageErrors) > 0 {
			d.Refused = append(d.Refused, "theme image failed to load")
		}
		if d.Checks.Images != a.ImageCount {
			d.Refused = append(d.Refused, fmt.Sprintf("replaced %d of %d theme images", d.Checks.Images, a.ImageCount))
		}
		if d.Geometry, err = p.fingerprint(); err != nil {
			return err
		}
		phase("fingerprint")
		if d.Geometry.SHA256 != base.SHA256 {
			d.Refused = append(d.Refused, "geometry changed")
		}
		if len(d.Refused) == 0 {
			raw, err := printPDFTimed(p, phase)
			if err != nil {
				return fmt.Errorf("%s: print: %w", a.Name, err)
			}
			if d.PDF, err = PostProcess(raw, res); err != nil {
				return fmt.Errorf("%s: post-process: %w", a.Name, err)
			}
			phase("postprocess")
		}
		// Nothing prints from the layout after the last appearance, so it
		// is not restored.
		if !last {
			if err := p.evaluate(restoreScript, true, nil); err != nil {
				return fmt.Errorf("%s: restore: %w", a.Name, err)
			}
			phase("restore")
			restored, err := p.fingerprint()
			if err != nil {
				return err
			}
			phase("restore_fingerprint")
			if restored.SHA256 != base.SHA256 {
				return fmt.Errorf("%s: restoring the sentinel layout changed its geometry", a.Name)
			}
		}
		if e := p.firstError(); e != "" {
			return fmt.Errorf("%s: %s", a.Name, e)
		}
		d.Seconds = time.Since(began).Seconds()
	}
	lap("appearances")
	return nil
}
