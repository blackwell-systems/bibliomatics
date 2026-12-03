package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// This client intentionally does not use the MCP SDK. It tests actual JSON-RPC
// frames on the distributed stdio interface, including stdout discipline.
func TestIndependentStdioWire(t *testing.T) {
	root := makeFixture(t)
	exe := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--root", root, "--plan", "plan.json", "--run-dir", "run", "--edition", "light", "--allow", "list_sections")
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	send := func(raw string) {
		t.Helper()
		if _, err := io.WriteString(in, raw+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(id int) map[string]json.RawMessage {
		t.Helper()
		for scanner.Scan() {
			var msg struct {
				JSONRPC string                     `json:"jsonrpc"`
				ID      *int                       `json:"id"`
				Method  string                     `json:"method"`
				Result  map[string]json.RawMessage `json:"result"`
				Error   json.RawMessage            `json:"error"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil || msg.JSONRPC != "2.0" {
				t.Fatal("non-protocol stdout", scanner.Text(), err)
			}
			if msg.ID == nil && strings.HasPrefix(msg.Method, "notifications/") {
				continue
			}
			if msg.ID == nil || *msg.ID != id {
				t.Fatal("unexpected response", scanner.Text())
			}
			if len(msg.Error) != 0 {
				return map[string]json.RawMessage{"rpc_error": msg.Error}
			}
			if msg.Result == nil {
				t.Fatal("missing result")
			}
			return msg.Result
		}
		t.Fatal("response stream ended", scanner.Err())
		return nil
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"independent-wire-test","version":"1"}}}`)
	init := receive(1)
	if string(init["protocolVersion"]) != `"2025-11-25"` {
		t.Fatal(init)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	list := receive(2)
	var tools []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(list["tools"], &tools); err != nil || len(tools) != 1 || tools[0].Name != "list_sections" {
		t.Fatal(tools, err)
	}
	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_sections","arguments":{"limit":1}}}`)
	result := receive(3)
	if !bytes.Contains(result["structuredContent"], []byte(`"anchor":"first"`)) || !bytes.Contains(result["structuredContent"], []byte(`"status":"current"`)) {
		t.Fatal(result)
	}
	send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_sections","arguments":{"root":"/outside"}}}`)
	invalid := receive(4)
	if string(invalid["isError"]) != "true" && len(invalid["rpc_error"]) == 0 {
		t.Fatal("unexpected invalid call result", invalid)
	}
	send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"list_sections","arguments":{"limit":1,"limit":2}}}`)
	duplicate := receive(5)
	if string(duplicate["isError"]) != "true" && len(duplicate["rpc_error"]) == 0 {
		t.Fatal("duplicate argument accepted", duplicate)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	for scanner.Scan() {
		var msg map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil || msg["jsonrpc"] != "2.0" {
			t.Fatal("non-protocol stdout on shutdown", scanner.Text())
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()
	waited = true
	if err != nil {
		t.Fatal("stdio shutdown", err)
	}
}

func TestOversizedStdioFrame(t *testing.T) {
	root := makeFixture(t)
	exe := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--root", root, "--plan", "plan.json", "--run-dir", "run", "--edition", "light", "--allow", "list_sections")
	cmd.Stdin = strings.NewReader(strings.Repeat(" ", MaxFrameBytes+1) + "\n")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = os.Stderr
	// EOF or protocol rejection are both acceptable; success of the oversized
	// request is not. The frame must not hang the process or emit tool data.
	_ = cmd.Run()
	if ctx.Err() != nil || bytes.Contains(stdout.Bytes(), []byte("structuredContent")) {
		t.Fatal("oversized frame was not safely rejected", ctx.Err(), stdout.String())
	}
}
