package document

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// DestinationPlan declares local anchors that may be absent during drafting.
// Entry namespaces are explicit; a plan never creates an actual anchor.
type DestinationPlan struct {
	SchemaVersion int                 `json:"schema_version"`
	Entries       map[string][]string `json:"entries"`
	// Owners (schema 2 only) labels declared targets with a publication-defined
	// owner, such as a destination chapter. Labels are opaque: they are never
	// resolved against the manuscript.
	Owners map[string]map[string]PlannedOwner `json:"owners,omitempty"`
}

// PlannedOwner is an opaque publication label for the intended home of a
// planned target. It is not a section anchor and implies no review.
type PlannedOwner struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

func validLabel(s string, limit int) bool {
	return len(s) <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}

func (o PlannedOwner) validate() error {
	if strings.TrimSpace(o.ID) == "" || !validLabel(o.ID, 256) || !validLabel(o.Title, 1024) {
		return fmt.Errorf("invalid planned owner %q", o.ID)
	}
	return nil
}

// validateOwners checks that every owner labels a declared target.
func validateOwners(owners map[string]PlannedOwner, declared []string) error {
	set := make(map[string]bool, len(declared))
	for _, id := range declared {
		set[id] = true
	}
	for target, owner := range owners {
		if !set[target] {
			return fmt.Errorf("owner for undeclared planned destination %q", target)
		}
		if err := owner.validate(); err != nil {
			return err
		}
	}
	return nil
}

const MaxPlanBytes = 1 << 20
const maxPlannedDestinations = 10000
const maxPlanEntries = 256

var plannedID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:-]{0,255}$`)

func validatePlanned(ids []string) error {
	if len(ids) > maxPlannedDestinations {
		return fmt.Errorf("%d planned destinations exceed the per-entry limit of %d", len(ids), maxPlannedDestinations)
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !plannedID.MatchString(id) || seen[id] {
			return fmt.Errorf("invalid or duplicate planned destination %q", id)
		}
		seen[id] = true
	}
	return nil
}

func DecodeDestinationPlan(data []byte) (DestinationPlan, error) {
	var plan DestinationPlan
	if len(data) > MaxPlanBytes {
		return plan, fmt.Errorf("destination plan is %d bytes, exceeding the %d-byte limit", len(data), MaxPlanBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return plan, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return plan, fmt.Errorf("unexpected trailing destination plan data")
	}
	if (plan.SchemaVersion != 1 && plan.SchemaVersion != 2) || plan.Entries == nil {
		return plan, fmt.Errorf("invalid destination plan")
	}
	if len(plan.Entries) > maxPlanEntries {
		return plan, fmt.Errorf("destination plan has %d entries, exceeding the limit of %d", len(plan.Entries), maxPlanEntries)
	}
	if plan.SchemaVersion == 1 && plan.Owners != nil {
		return plan, fmt.Errorf("destination plan owners require schema_version 2")
	}
	for entry, owners := range plan.Owners {
		ids, ok := plan.Entries[entry]
		if !ok || owners == nil {
			return plan, fmt.Errorf("owners for undeclared planned entry %q", entry)
		}
		if err := validateOwners(owners, ids); err != nil {
			return plan, err
		}
	}
	// Each snapshot applies only its own entry, so the destination count is
	// limited per entry; the byte and entry caps bound the whole file.
	for entry, ids := range plan.Entries {
		if !localPath(entry) || len(entry) > 4096 || ids == nil {
			return plan, fmt.Errorf("invalid planned entry %q", entry)
		}
		if err := validatePlanned(ids); err != nil {
			return plan, fmt.Errorf("planned entry %q: %w", entry, err)
		}
	}
	return plan, nil
}

func ReadDestinationPlan(path string) (DestinationPlan, error) {
	f, err := os.Open(path)
	if err != nil {
		return DestinationPlan{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxPlanBytes+1))
	if err != nil {
		return DestinationPlan{}, err
	}
	return DecodeDestinationPlan(data)
}

// Apply copies declared IDs into a snapshot without altering its observed
// anchors or parser events. The caller must supply trusted plan inputs.
func (p DestinationPlan) Apply(d *Document) {
	d.PlannedDestinations = append([]string(nil), p.Entries[d.Entry]...)
	sort.Strings(d.PlannedDestinations)
	d.PlannedOwners = nil
	if owners := p.Owners[d.Entry]; len(owners) > 0 {
		d.PlannedOwners = make(map[string]PlannedOwner, len(owners))
		for target, owner := range owners {
			d.PlannedOwners[target] = owner
		}
	}
}

type PlannedReference struct {
	Target string `json:"target"`
	Owner  int    `json:"owner"`
	Path   string `json:"path"`
	Line   *int   `json:"line,omitempty"`
}

// PendingReferences returns observed local reference events whose declared
// destination is not yet present. Events are not exact occurrence counts.
func (d Document) PendingReferences() []PlannedReference {
	actual := make(map[string]bool)
	for _, id := range d.Anchors() {
		actual[id] = true
	}
	planned := make(map[string]bool)
	for _, id := range d.PlannedDestinations {
		planned[id] = true
	}
	out := []PlannedReference{}
	for _, event := range d.Inline {
		ref, _ := event.Attributes["refid"].(string)
		external, _ := event.Attributes["path"].(string)
		if event.Kind != "xref" || external != "" || actual[ref] || !planned[ref] {
			continue
		}
		owner := d.Nodes[event.Owner]
		where := owner.Path
		if where == "" {
			where = d.Entry
		}
		out = append(out, PlannedReference{Target: ref, Owner: event.Owner, Path: where, Line: owner.Line})
	}
	return out
}
