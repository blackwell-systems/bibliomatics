package visual

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// ReadPages reads a targeted page selection: a list such as "5-12,40"
// (1-based pages and inclusive ranges) or, when spec names a file, a JSON
// object whose "pages" member lists the pages (as `units pages` writes it).
// The result is sorted and without duplicates; it may be empty.
func ReadPages(spec string) ([]int, error) {
	if spec == "" {
		return nil, fmt.Errorf("empty page selection")
	}
	if b, err := os.ReadFile(spec); err == nil {
		var doc struct {
			Pages *[]int `json:"pages"`
		}
		if err := json.Unmarshal(b, &doc); err != nil || doc.Pages == nil {
			return nil, fmt.Errorf("%s: expected a JSON object with a pages list", spec)
		}
		for _, p := range *doc.Pages {
			if p < 1 {
				return nil, fmt.Errorf("%s: page %d is not a 1-based page", spec, p)
			}
		}
		return slices.Compact(slices.Sorted(slices.Values(*doc.Pages))), nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	var out []int
	for _, part := range strings.Split(spec, ",") {
		a, b, ranged := strings.Cut(strings.TrimSpace(part), "-")
		first, err1 := strconv.Atoi(a)
		last, err2 := first, error(nil)
		if ranged {
			last, err2 = strconv.Atoi(b)
		}
		if err1 != nil || err2 != nil || first < 1 || last < first || last-first > 100000 {
			return nil, fmt.Errorf("invalid page selection %q (pages such as 5-12,40, or a JSON file)", part)
		}
		for p := first; p <= last; p++ {
			out = append(out, p)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(out))), nil
}
