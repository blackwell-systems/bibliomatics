package driver

import (
	"slices"
	"strings"
	"testing"
)

// puppeteer-core 25.10.0 adds about:blank only when every switch after its
// defaults starts with "-". On darwin the observed command line has
// "-AppleLanguages" "(en)", so a second initial target there makes headless
// Chrome exit.
func TestArgumentsMirrorPuppeteerAboutBlank(t *testing.T) {
	linux := argumentsFor("linux", "/p")
	darwin := argumentsFor("darwin", "/p")
	if !slices.Contains(linux, "about:blank") || slices.Contains(linux, "(en)") {
		t.Fatalf("linux: %v", linux)
	}
	if slices.Contains(darwin, "about:blank") {
		t.Fatalf("darwin has about:blank: %v", darwin)
	}
	positional := 0
	for _, a := range darwin {
		if !strings.HasPrefix(a, "-") {
			positional++
		}
	}
	i := slices.Index(darwin, "-AppleLanguages")
	if positional != 1 || i < 0 || darwin[i+1] != "(en)" || !slices.Contains(darwin, "--enable-unsafe-swiftshader") {
		t.Fatalf("darwin: %v", darwin)
	}
	// Linux keeps the order observed in the reference's /proc command line.
	j := slices.Index(linux, "about:blank")
	if linux[j-1] != "--disable-extensions" || linux[j+1] != "--disable-field-trial-config" ||
		linux[len(linux)-2] != "--remote-debugging-pipe" || linux[len(linux)-1] != "--user-data-dir=/p" {
		t.Fatalf("linux order: %v", linux)
	}
}
