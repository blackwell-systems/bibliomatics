//go:build linux || darwin

package driver

import "testing"

func TestProcessTypes(t *testing.T) {
	table := `  100 /opt/chrome/chrome --headless=new --remote-debugging-pipe
  100 /opt/chrome/chrome --type=zygote --no-sandbox
  100 /opt/chrome/chrome --type=renderer --lang=en
  100 /opt/chrome/chrome --type=renderer --lang=en
  100 /opt/chrome/chrome --type=gpu-process
  200 /opt/chrome/chrome --type=renderer
  100
`
	got := processTypes(table, 100)
	if got["browser"] != 1 || got["renderer"] != 2 || got["zygote"] != 1 || got["gpu-process"] != 1 || len(got) != 4 {
		t.Fatal(got)
	}
}
