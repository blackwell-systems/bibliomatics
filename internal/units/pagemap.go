package units

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// pageMap is the record kept beside a cached unit render: which of its pages
// print the folio box.
type pageMap struct {
	SchemaVersion int    `json:"schema_version"`
	Folios        []bool `json:"folios"`
}

func pageMapPath(render string) string { return render + ".pages.json" }

// writePageMap stores the folio map a render's inspection returned.
func writePageMap(render string, inspected json.RawMessage) error {
	var folios []bool
	if err := json.Unmarshal(inspected, &folios); err != nil || len(folios) == 0 {
		return fmt.Errorf("page map: unexpected inspection result %.80s", inspected)
	}
	b, err := json.Marshal(pageMap{SchemaVersion: 1, Folios: folios})
	if err != nil {
		return err
	}
	tmp := pageMapPath(render) + ".partial"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, pageMapPath(render))
}

// readPageMap reads the folio map of a cached render.
func readPageMap(render string) ([]bool, error) {
	b, err := os.ReadFile(pageMapPath(render))
	if err != nil {
		return nil, err
	}
	var m pageMap
	if err := json.Unmarshal(b, &m); err != nil || m.SchemaVersion != 1 || len(m.Folios) == 0 {
		return nil, fmt.Errorf("unreadable page map %s", pageMapPath(render))
	}
	return m.Folios, nil
}

// pageRanges formats sorted 1-based page numbers as a qpdf page range.
func pageRanges(pages []int) string {
	sorted := append([]int(nil), pages...)
	sort.Ints(sorted)
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}
