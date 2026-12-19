package units

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

// The unit graph cache (#54 incremental assembly, phase 1): assembly reads
// every unit render's object graph with qpdf --json on every build, though
// most units are unchanged. The qpdf JSON of a unit render is kept beside it
// (graphPath), keyed by the PDF's SHA-256, the qpdf version, this record's
// schema and the bibliomatics executable's SHA-256; any mismatch, or any
// damage, reads the PDF with qpdf again and replaces the record.

const graphCacheSchema = 1

func graphPath(pdf string) string { return pdf + ".graph.json" }

type graphKey struct {
	SchemaVersion int    `json:"schema_version"`
	PDFSHA256     string `json:"pdf_sha256"`
	QPDF          string `json:"qpdf"`
	Tool          string `json:"tool_sha256"`
}

var toolSHA = sync.OnceValues(func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return fileSHA(exe)
})

var cachedQPDF = sync.OnceValues(qpdfVersion)

// unitGraph is loadGraph for a unit render, through the graph cache; hit
// reports whether the record answered.
func unitGraph(pdf string) (g *graph, hit bool, err error) {
	key, err := graphKeyOf(pdf)
	if err != nil {
		return nil, false, err
	}
	if b, err := os.ReadFile(graphPath(pdf)); err == nil {
		if head, body, ok := bytes.Cut(b, []byte("\n")); ok {
			var k graphKey
			if json.Unmarshal(head, &k) == nil && k == key {
				if g, err := parseGraph(body); err == nil {
					return g, true, nil
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	body, err := qpdfJSON(pdf, "--json-stream-data=none")
	if err != nil {
		return nil, false, err
	}
	g, err = parseGraph(body)
	if err != nil {
		return nil, false, err
	}
	head, err := json.Marshal(key)
	if err != nil {
		return nil, false, err
	}
	tmp := graphPath(pdf) + ".partial"
	if err := os.WriteFile(tmp, append(append(head, '\n'), body...), 0o644); err != nil {
		return nil, false, err
	}
	if err := os.Rename(tmp, graphPath(pdf)); err != nil {
		return nil, false, err
	}
	return g, false, nil
}

func graphKeyOf(pdf string) (graphKey, error) {
	sum, err := fileSHA(pdf)
	if err != nil {
		return graphKey{}, err
	}
	qpdf, err := cachedQPDF()
	if err != nil {
		return graphKey{}, err
	}
	tool, err := toolSHA()
	if err != nil {
		return graphKey{}, fmt.Errorf("bibliomatics executable: %w", err)
	}
	return graphKey{SchemaVersion: graphCacheSchema, PDFSHA256: sum, QPDF: qpdf, Tool: tool}, nil
}
