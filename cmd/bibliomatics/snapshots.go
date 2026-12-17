package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/blackwell-systems/bibliomatics/internal/asciidoc"
	"github.com/blackwell-systems/bibliomatics/internal/policy"
)

// snapshotFlags opt a parsing command into reusing proven parse snapshots.
// Both flags are required together; there is no implicit policy.
type snapshotFlags struct {
	dir    *string
	policy *string
}

func bindSnapshotFlags(f *flag.FlagSet) snapshotFlags {
	return snapshotFlags{
		dir:    f.String("snapshot-cache", "", "opt-in directory of parse snapshots bound to their exact inputs"),
		policy: f.String("snapshot-policy", "", "with --snapshot-cache: parse-on-miss or require"),
	}
}

// requested reports whether either flag was given; open validates the pair.
func (s snapshotFlags) requested() bool { return *s.dir != "" || *s.policy != "" }

// open returns nil when reuse was not requested.
func (s snapshotFlags) open() (*asciidoc.SnapshotCache, error) {
	if *s.dir == "" && *s.policy == "" {
		return nil, nil
	}
	if *s.dir == "" || *s.policy == "" {
		return nil, fmt.Errorf("--snapshot-cache and --snapshot-policy must be given together")
	}
	return asciidoc.NewSnapshotCache(*s.dir, asciidoc.SnapshotPolicy(*s.policy))
}

func reportSnapshotUses(w io.Writer, uses []asciidoc.SnapshotUse) {
	for _, u := range uses {
		line := fmt.Sprintf("snapshot: %s %s", u.Entry, u.Source)
		if u.SnapshotSHA256 != "" {
			line += " sha256=" + u.SnapshotSHA256
		}
		if u.Stored {
			line += " binding=" + u.BindingSHA256
		} else if u.Source == asciidoc.SourceParsed {
			line += " not stored"
		}
		if u.Reason != "" {
			line += " (" + u.Reason + ")"
		}
		fmt.Fprintln(w, line)
	}
}

// checkReport is the diagnostic report plus, only when snapshot reuse was
// requested, the snapshot each parsed document came from. Without reuse the
// report is unchanged.
type checkReport struct {
	policy.Report
	Snapshots []asciidoc.SnapshotUse `json:"snapshots,omitempty"`
}
