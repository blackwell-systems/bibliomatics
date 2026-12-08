package document

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"sort"
	"strings"
)

// SectionFingerprintVersion names the content fields a section fingerprint
// covers. A change to the covered fields gets a new version, so recorded
// fingerprints are never compared across definitions.
const SectionFingerprintVersion = "section-content-v1"

// Attributes covered by section-content-v1. Everything else, including line
// numbers, node and parent indices, source file paths and parser-derived
// numbering, is excluded, so an edit in one section never changes another's
// digest. An image is covered by its resolved file path, not by its raw
// target and imagesdir, so it fingerprints alike from any entry.
var fingerprintNodeAttributes = []string{"prose_source", "source", "title_source", "style", "language", "level", "alt", "role", "booktool-defines", "booktool-requires"}
var fingerprintInlineAttributes = []string{"refid", "fragment", "path", "terms", "visible"}

// SectionAsset is a file a section shows but whose bytes are not in the
// snapshot, such as an image. Callers hash it themselves or report it as
// unknown; a fingerprint alone never vouches for it.
type SectionAsset struct {
	Target    string `json:"target"`
	ImagesDir string `json:"imagesdir,omitempty"`
	// Path is the root-relative file, resolved the way Asciidoctor does from
	// the entry's directory, or empty for a remote or unresolvable target.
	Path string `json:"path,omitempty"`
}

// AssetPath resolves an image target against the entry's directory and
// imagesdir. Remote, absolute and escaping targets have no local path.
func AssetPath(entry, imagesDir, target string) (string, bool) {
	if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "data:") {
		return "", false
	}
	if strings.Contains(imagesDir, "://") || strings.HasPrefix(imagesDir, "/") {
		return "", false
	}
	p := path.Join(path.Dir(entry), imagesDir, target)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}

// SectionContent is one section's own content: its heading and the blocks
// whose nearest enclosing section it is, excluding nested sections.
type SectionContent struct {
	Anchor  string         `json:"anchor"`
	Version string         `json:"version"`
	Digest  string         `json:"sha256"`
	Assets  []SectionAsset `json:"assets"`
}

type fingerprintRecord struct {
	Kind       string              `json:"k"`
	ID         string              `json:"id,omitempty"`
	Title      string              `json:"t,omitempty"`
	Attributes map[string]any      `json:"a,omitempty"`
	Inline     []fingerprintRecord `json:"i,omitempty"`
}

func selected(attrs map[string]any, keys []string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := attrs[k]; ok {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SectionContents fingerprints every anchored section in the snapshot.
func (d Document) SectionContents() []SectionContent {
	x := d.NewSectionIndex()
	inline := map[int][]fingerprintRecord{}
	for _, e := range d.Inline {
		inline[e.Owner] = append(inline[e.Owner], fingerprintRecord{Kind: e.Kind, ID: e.ID, Attributes: selected(e.Attributes, fingerprintInlineAttributes)})
	}
	records := map[int][]fingerprintRecord{}
	assets := map[int][]SectionAsset{}
	for i, n := range d.Nodes {
		s := x.SectionOfNode(i)
		if s < 0 {
			continue
		}
		title := n.Title
		if t, ok := n.Attributes["title_source"].(string); ok {
			title = t
		}
		attrs := selected(n.Attributes, fingerprintNodeAttributes)
		if n.Kind == "image" {
			// The resolved file, not the raw target and imagesdir, so the
			// same figure fingerprints alike from any entry that includes it.
			target, _ := n.Attributes["target"].(string)
			dir, _ := n.Attributes["imagesdir"].(string)
			p, ok := AssetPath(d.Entry, dir, target)
			if attrs == nil {
				attrs = map[string]any{}
			}
			if ok {
				attrs["asset"] = p
			} else {
				attrs["target"] = target
			}
			assets[s] = append(assets[s], SectionAsset{target, dir, p})
		}
		records[s] = append(records[s], fingerprintRecord{Kind: n.Kind, ID: n.ID, Title: title, Attributes: attrs, Inline: inline[i]})
	}
	out := []SectionContent{}
	for i, n := range d.Nodes {
		if n.Kind != "section" || n.ID == "" {
			continue
		}
		b, _ := json.Marshal(struct {
			Version string              `json:"v"`
			Records []fingerprintRecord `json:"r"`
		}{SectionFingerprintVersion, records[i]})
		sum := sha256.Sum256(b)
		list := assets[i]
		if list == nil {
			list = []SectionAsset{}
		}
		out = append(out, SectionContent{Anchor: n.ID, Version: SectionFingerprintVersion, Digest: hex.EncodeToString(sum[:]), Assets: list})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Anchor < out[b].Anchor })
	return out
}
