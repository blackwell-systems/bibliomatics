package operations

import (
	"context"
	"encoding/json"
)

// ParserReceipt describes only a completed controlled parser attempt. This
// is not the general publication evidence.Receipt and cannot satisfy full
// publication, renderer, PDF, coverage or release gates.
type ParserReceipt struct {
	SchemaVersion   int    `json:"schema_version"`
	Scope           string `json:"scope"`
	JobID           string `json:"job_id"`
	Operation       string `json:"operation"`
	BindingSHA256   string `json:"binding_sha256"`
	PlanSHA256      string `json:"plan_sha256"`
	ToolchainSHA256 string `json:"toolchain_sha256"`
	InputSHA256     string `json:"input_sha256"`
	ContainerID     string `json:"container_id"`
	ResultSHA256    string `json:"result_sha256"`
	DocumentSHA256  string `json:"document_sha256"`
	CommitRevision  uint64 `json:"commit_revision"`
}

type ParserInspection struct {
	SchemaVersion int             `json:"schema_version"`
	Status        string          `json:"status"`
	JobID         string          `json:"job_id"`
	ReceiptSHA256 string          `json:"receipt_sha256,omitempty"`
	Receipt       *ParserReceipt  `json:"receipt,omitempty"`
	Document      json.RawMessage `json:"document,omitempty"`
}

// inspectResult is the receipt-bound read projection for the fixed managed
// parser. It performs no execution, publication approval or source writes.
// Only fresh, committed, verified bytes are exposed. The receipt identity
// remains stable across exact request replay and manager restart.
func (m *managedParser) inspectResult(ctx context.Context, id string) (ParserInspection, error) {
	out := ParserInspection{SchemaVersion: 1, JobID: id, Status: "unavailable"}
	if err := ctx.Err(); err != nil {
		return ParserInspection{}, err
	}
	j, err := m.store.Status(id)
	if err != nil {
		return ParserInspection{}, err
	}
	if j.Operation != m.operation || j.State != Succeeded {
		return out, nil
	}
	if !digestPattern.MatchString(j.ContainerID) || j.ExecutionName != "booktool-job-"+j.ID ||
		len(j.History) == 0 || j.History[len(j.History)-1].Kind != "succeeded" {
		return out, nil
	}
	first, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		if ctx.Err() != nil {
			return ParserInspection{}, ctx.Err()
		}
		return out, nil
	}
	if first.Digest() != j.InputSHA256 {
		out.Status = "stale"
		return out, nil
	}
	a, err := m.store.readResult(id)
	if err != nil {
		return ParserInspection{}, err
	}
	if err := validateParserDocument(a.Document, m.profile.entry, m.names); err != nil {
		return ParserInspection{}, err
	}
	last, err := CaptureInputs(ctx, m.root, m.names, m.limits)
	if err != nil {
		if ctx.Err() != nil {
			return ParserInspection{}, ctx.Err()
		}
		return out, nil
	}
	if last.Digest() != j.InputSHA256 {
		out.Status = "stale"
		return out, nil
	}
	receipt := ParserReceipt{
		SchemaVersion: 1, Scope: "controlled-parser-only", JobID: j.ID,
		Operation: j.Operation, BindingSHA256: j.BindingSHA256, PlanSHA256: j.PlanSHA256,
		ToolchainSHA256: j.ToolchainSHA256, InputSHA256: j.InputSHA256, ContainerID: j.ContainerID,
		ResultSHA256: j.EvidenceSHA256, DocumentSHA256: a.DocumentSHA256,
		CommitRevision: j.History[len(j.History)-1].Revision,
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return ParserInspection{}, err
	}
	if err := ctx.Err(); err != nil {
		return ParserInspection{}, err
	}
	out.Status, out.ReceiptSHA256, out.Receipt, out.Document = "current", bytesDigest(raw), &receipt, append(json.RawMessage(nil), a.Document...)
	return out, nil
}
