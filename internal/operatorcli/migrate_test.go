package operatorcli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blackwell-systems/bibliomatics/internal/operations"
)

func TestRemoteMigrationExplicitAuthorization(t *testing.T) {
	for _, provider := range []string{"postgres", "aws"} {
		t.Run(provider, func(t *testing.T) {
			parent := t.TempDir()
			source, stage := filepath.Join(parent, "source"), filepath.Join(parent, "stage")
			dest := stage + "." + provider
			common := []string{"--root", parent, "--store", source, "--image-id", "sha256:" + strings.Repeat("a", 64), "--entry", "book.adoc", "--input", "book.adoc", "--allow", "parse", "--stage", stage, "--destination", dest}
			calls := 0
			wantResume := false
			migrate := func(_ context.Context, from, to operations.OperatorConfig, gotStage string, resume bool) error {
				calls++
				if from.Store != source || to.Store != dest || gotStage != stage || resume != wantResume || !from.AllowParse || !to.AllowParse {
					t.Fatal("incorrect migration binding")
				}
				return errors.New("private-provider-fixture")
			}
			for _, tc := range []struct {
				route string
				extra []string
			}{
				{"filesystem-to-" + provider, nil},
				{"filesystem-to-" + provider, []string{"--confirm", "wrong"}},
				{"resume-filesystem-to-" + provider, []string{"--confirm", "retire-filesystem-source"}},
				{"filesystem-to-" + provider, []string{"--confirm", "retire-filesystem-source", "--backend", "podman"}},
				{"filesystem-to-sqlite", []string{"--confirm", "retire-filesystem-source"}},
			} {
				args := append(append([]string{tc.route}, common...), tc.extra...)
				var out, errs bytes.Buffer
				if code := RunRemoteMigration(args, &out, &errs, provider, migrate); code != 2 || calls != 0 || out.Len() != 0 {
					t.Fatal(code, calls, out.String(), errs.String())
				}
			}
			for _, resume := range []bool{false, true} {
				wantResume = resume
				route, confirmation := "filesystem-to-"+provider, "retire-filesystem-source"
				if resume {
					route, confirmation = "resume-filesystem-to-"+provider, "activate-retired-"+provider+"-destination"
				}
				var out, errs bytes.Buffer
				args := append(append([]string{route}, common...), "--confirm", confirmation)
				if code := RunRemoteMigration(args, &out, &errs, provider, migrate); code != 1 || out.Len() != 0 || strings.Contains(errs.String(), "private-provider-fixture") {
					t.Fatal(code, out.String(), errs.String())
				}
			}
			if calls != 2 {
				t.Fatal(calls)
			}
		})
	}
}
