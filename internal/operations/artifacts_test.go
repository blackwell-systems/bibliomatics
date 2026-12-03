//go:build linux

package operations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func fixtureParserResult() parserResult {
	return parserResult{Document: []byte(`{"schema_version":1,"format":"asciidoc","entry":"book.adoc","parser":{"name":"asciidoctor","version":"2.0.23"},"nodes":[{"kind":"document","path":"book.adoc"}],"anchors":[],"inline":[],"includes":[]}`)}
}

func runningFixture(t *testing.T) (*durableStore, Job) {
	t.Helper()
	s, err := createStore(filepath.Join(t.TempDir(), "jobs"), config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	req := request("0123456789abcdef")
	j, _, err := s.Admit(req, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	j, err = s.begin(j.ID, req.InputSHA256)
	if err != nil {
		t.Fatal(err)
	}
	return s, j
}

func TestDurableParserArtifact(t *testing.T) {
	s, j := runningFixture(t)
	if _, err := s.finish(j.ID, completion{exitCode: 0, cleanupProven: true, inputSHA256: j.InputSHA256, evidenceSHA256: digest("e")}); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted digest without artifact", err)
	}
	if _, err := s.finishDocument(j.ID, j.InputSHA256, "book.adoc", []string{"book.adoc"}, parserResult{Document: []byte("{}")}); !errors.Is(err, ErrParserOutput) {
		t.Fatal(err)
	}
	want := fixtureParserResult()
	done, err := s.finishDocument(j.ID, j.InputSHA256, "book.adoc", []string{"book.adoc"}, want)
	if err != nil || done.State != Succeeded || !digestPattern.MatchString(done.EvidenceSHA256) {
		t.Fatal(done, err)
	}
	if _, err := s.finishDocument(j.ID, j.InputSHA256, "book.adoc", []string{"book.adoc"}, want); !errors.Is(err, ErrTransition) {
		t.Fatal("rewrote completed artifact", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := openStore(s.dir, config(Parse))
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	a, err := s2.readResult(j.ID)
	if err != nil || a.JobID != j.ID || string(a.Document) != string(want.Document) || a.DocumentSHA256 != bytesDigest(want.Document) {
		t.Fatal(a, err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, resultFilename(j.ID)), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.readResult(j.ID); !errors.Is(err, ErrQuarantined) {
		t.Fatal("tampered artifact exposed", err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := openStore(s.dir, config(Parse)); err == nil {
		other.Close()
		t.Fatal("reopened corrupt committed result")
	}
}

func TestArtifactCommitInterruption(t *testing.T) {
	for _, point := range []string{"artifact-before-rename", "artifact-after-sync", "before-rename", "after-rename"} {
		t.Run(point, func(t *testing.T) {
			s, j := runningFixture(t)
			s.testHook = func(stage string) error {
				if stage == point {
					return errors.New("injected failure")
				}
				return nil
			}
			if job, err := s.finishDocument(j.ID, j.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); !errors.Is(err, ErrQuarantined) || job.ID != "" {
				t.Fatal(job, err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s2, err := openStore(s.dir, config(Parse))
			if err != nil {
				t.Fatal(err)
			}
			defer s2.Close()
			job, err := s2.Status(j.ID)
			if err != nil {
				t.Fatal(err)
			}
			if point == "after-rename" {
				if job.State != Succeeded {
					t.Fatal(job)
				}
				if _, err := s2.readResult(j.ID); err != nil {
					t.Fatal(err)
				}
			} else {
				if job.State != Interrupted {
					t.Fatal(job)
				}
				if _, err := s2.readResult(j.ID); !errors.Is(err, ErrTransition) {
					t.Fatal("uncommitted result exposed", err)
				}
			}
		})
	}
}

func TestCanceledJobCannotPublish(t *testing.T) {
	s, j := runningFixture(t)
	if _, err := s.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.finishDocument(j.ID, j.InputSHA256, "book.adoc", []string{"book.adoc"}, fixtureParserResult()); !errors.Is(err, ErrTransition) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, resultFilename(j.ID))); !os.IsNotExist(err) {
		t.Fatal("canceled job published artifact", err)
	}
}
