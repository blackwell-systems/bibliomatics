package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/service"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestPublicQuickstart exercises every registered tool on the actual sealed
// public example, comparing each response with the CLI's shared envelope.
// The fixture is prepared by CI before this test; no renderer is required.
func TestPublicQuickstart(t *testing.T) {
	root := os.Getenv("BOOKTOOL_MCP_FIXTURE_ROOT")
	if root == "" {
		t.Skip("set BOOKTOOL_MCP_FIXTURE_ROOT to the prepared quickstart checkout")
	}
	exe := binary(t)
	const plan = "examples/quickstart/verification.json"
	const run = "build/inspection-demo"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--root", root, "--plan", plan, "--run-dir", run, "--edition", "quickstart", "--allow", "all-read")
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "booktool-public-fixture-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd, MaxLineLength: 8 << 20}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != len(operations) {
		t.Fatal(list, err)
	}
	section := struct {
		receipt string
		node    int
	}{}
	var graphDigest, graphReceipt string
	for _, op := range operations {
		t.Run(op.query, func(t *testing.T) {
			args := map[string]any{}
			cli := []string{"inspect", "--root", root, "--plan", plan, "--run-dir", run, "--edition", "quickstart", "--operation", op.query, "--envelope"}
			wantStatus := "current"
			switch op.query {
			case "knowledge-nodes", "knowledge-neighborhood", "knowledge-impact":
				if graphDigest == "" || graphReceipt == "" {
					t.Fatal("graph overview prerequisite missing")
				}
				args["snapshot"], args["graph_digest"] = graphReceipt, graphDigest
				cli = append(cli, "--snapshot", graphReceipt, "--graph-digest", graphDigest)
				if op.query == "knowledge-neighborhood" {
					args["start_kind"], args["start_key"], args["direction"] = "entry", "book.adoc", "outgoing"
					cli = append(cli, "--start-kind", "entry", "--start-key", "book.adoc", "--direction", "outgoing")
				}
				if op.query == "knowledge-impact" {
					args["filter"] = "hello.go"
					cli = append(cli, "--filter", "hello.go")
				}
			case "section":
				if section.receipt == "" {
					t.Fatal("section metadata prerequisite missing")
				}
				args["snapshot"], args["node_index"] = section.receipt, section.node
				cli = append(cli, "--snapshot", section.receipt, "--node-index", jsonNumber(section.node))
			case "section-reference":
				args["snapshot"], args["filter"] = section.receipt, "hello"
				cli = append(cli, "--snapshot", section.receipt, "--filter", "hello")
			case "search":
				args["query"] = "greeting"
				cli = append(cli, "--query", "greeting")
			case "dependency-impact":
				args["filter"] = "hello.go"
				cli = append(cli, "--filter", "hello.go")
			case "pdf-index", "pdf-destinations":
				args["filter"] = "light"
				cli = append(cli, "--filter", "light")
				wantStatus = "unavailable"
			case "pdf-comparison":
				wantStatus = "unavailable"
			case "coverage-search":
				args["filter"] = "greeting"
				cli = append(cli, "--filter", "greeting")
				wantStatus = "unavailable"
			case "coverage":
				// This small example intentionally does not generate API coverage.
				wantStatus = "unavailable"
			}
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: op.name, Arguments: args})
			if err != nil || result.IsError {
				t.Fatal(op.name, result, err)
			}
			raw, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			var envelope service.QueryResult
			if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Status != wantStatus {
				t.Fatal(envelope, err)
			}
			if op.query == "knowledge-overview" {
				var overview service.DocumentResult[service.GraphOverview]
				if err := json.Unmarshal(envelope.Payload, &overview); err != nil || overview.Data == nil || overview.Data.Nodes == 0 {
					t.Fatal(overview, err)
				}
				graphDigest, graphReceipt = overview.Data.GraphDigest, envelope.Evidence.ReceiptSHA256
			}
			if op.query == "concepts" {
				var page struct {
					Rows []struct {
						ID string `json:"id"`
					} `json:"rows"`
				}
				if err := json.Unmarshal(envelope.Payload, &page); err != nil || len(page.Rows) == 0 {
					t.Fatal(page, err)
				}
				id := page.Rows[0].ID
				uri := "booktool://workspace/receipts/" + envelope.Evidence.ReceiptSHA256 + "/concepts/" + base64.RawURLEncoding.EncodeToString([]byte(id))
				resource, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
				if err != nil || len(resource.Contents) != 1 {
					t.Fatal(resource, err)
				}
				var r service.QueryResult
				if err := json.Unmarshal([]byte(resource.Contents[0].Text), &r); err != nil || r.Status != "current" || r.Evidence.ReceiptSHA256 != envelope.Evidence.ReceiptSHA256 {
					t.Fatal(r, err)
				}
			}
			if op.query == "sections" {
				var p service.SectionPage
				if err := json.Unmarshal(envelope.Payload, &p); err != nil {
					t.Fatal(err)
				}
				for _, row := range p.Sections {
					if row.Anchor == "hello" {
						section.receipt, section.node = envelope.Evidence.ReceiptSHA256, row.NodeIndex
					}
				}
				if section.receipt == "" {
					t.Fatal("Greeting anchor missing")
				}
			}
			actual, err := exec.CommandContext(ctx, filepath.Join(root, "build", "bibliomatics"), cli...).Output()
			if wantStatus != "current" {
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 {
					t.Fatal("expected non-current CLI exit", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			var left, right any
			if err := json.Unmarshal(raw, &left); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(actual, &right); err != nil {
				t.Fatal(err)
			}
			if op.query == "overview" {
				// The local CLI also has raster-preview permission. This is
				// deliberately not a registered MCP tool or capability.
				cliData := right.(map[string]any)["payload"].(map[string]any)["data"].(map[string]any)
				mcpData := left.(map[string]any)["payload"].(map[string]any)["data"].(map[string]any)
				withoutPreview := []any{}
				found := false
				for _, cap := range cliData["capabilities"].([]any) {
					if cap == "read_raster_preview" {
						found = true
					} else {
						withoutPreview = append(withoutPreview, cap)
					}
				}
				if !found || !reflect.DeepEqual(withoutPreview, mcpData["capabilities"]) {
					t.Fatal("incorrect adapter-specific capability reporting")
				}
				cliData["capabilities"] = withoutPreview
			}
			if !reflect.DeepEqual(left, right) {
				t.Fatal("MCP and CLI envelopes differ", op.query)
			}
		})
	}
}

func jsonNumber(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}
