package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// The render scheduling flags are checked before the configuration is read.
func TestAppearancesRenderGateFlags(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--gate-workers", "0"}, "--gate-workers must be between 1 and 16"},
		{[]string{"--gate-workers", "17"}, "--gate-workers must be between 1 and 16"},
		{[]string{"--compare-workers", "0"}, "--gate-workers must be between 1 and 16"},
		// --gate-workers wins over its former name.
		{[]string{"--compare-workers", "0", "--gate-workers", "2", "--memory-admit-at", "critical"}, "--memory-admit-at must be normal or warning"},
		{[]string{"--memory-admit-at", "warning"}, "missing.json"},
		{[]string{"--compare-workers", "3"}, "missing.json"},
	} {
		var out, errOut bytes.Buffer
		args := append([]string{"render", "--config", missing, "--manifest", "m.json"}, c.args...)
		if code := appearancesCommand(args, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), c.want) {
			t.Fatalf("%v: exit %d, %q; want %q", c.args, code, errOut.String(), c.want)
		}
	}
}
