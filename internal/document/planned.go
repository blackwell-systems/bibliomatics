package document

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
)

// DestinationPlan declares local anchors that may be absent during drafting.
// Entry namespaces are explicit; a plan never creates an actual anchor.
type DestinationPlan struct {
	SchemaVersion int                 `json:"schema_version"`
	Entries       map[string][]string `json:"entries"`
}

const MaxPlanBytes = 1 << 20
const maxPlannedDestinations = 10000

var plannedID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:-]{0,255}$`)

func validatePlanned(ids []string) error {
	if len(ids) > maxPlannedDestinations {
		return fmt.Errorf("planned destination limit exceeded")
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
		return plan, fmt.Errorf("destination plan exceeds byte limit")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return plan, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return plan, fmt.Errorf("unexpected trailing destination plan data")
	}
	if plan.SchemaVersion != 1 || plan.Entries == nil || len(plan.Entries) > 256 {
		return plan, fmt.Errorf("invalid destination plan")
	}
	total := 0
	for entry, ids := range plan.Entries {
		total += len(ids)
		if !localPath(entry) || len(entry) > 4096 || ids == nil || total > maxPlannedDestinations {
			return plan, fmt.Errorf("invalid planned entry or destination limit exceeded")
		}
		if err := validatePlanned(ids); err != nil {
			return plan, err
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
