// Command structprobe renders the same HTML entries many times with the
// renderer driver (internal/driver) and reports the top of each render's
// structure tree: the chain of single-kid elements from the Document down.
// It measures how often a render carries an extra top-level grouping, under
// four modes: one render at a time, two at a time in one browser, and the
// same two with a browser context of its own per render. Research only;
// run it on a hosted runner (pagination-baseline units-driver).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/blackwell-systems/bibliomatics/internal/driver"
)

// The markup units add to a unit document (internal/units split.go and
// render.go): the style element, the appended stylesheet link, and the end
// sentinel, lead and hidden target link elements.
var (
	unitStyle  = regexp.MustCompile(`<style>\.tbk-unit-target[^<]*</style>`)
	unitSheet  = regexp.MustCompile(`<link rel="stylesheet" href="\./\.bibliomatics-[^"]*">\n?`)
	unitMarkup = regexp.MustCompile(`<div class="tbk-unit-(end|end-page|lead)"></div>\n?|<a class="tbk-unit-target"[^>]*></a>`)
)

// dumpScript describes the viewer's containers after layout: the chain from
// the first page container up to the body (attributes, roles and screen
// styles), each page container's attributes and roles, and the body's kids.
const dumpScript = `(() => {
  const desc = (e) => { const cs = getComputedStyle(e); return {tag: e.tagName, role: e.getAttribute("role"),
    attrs: [...e.attributes].map((a) => a.name + "=" + a.value.slice(0, 100)), overflow: cs.overflow, display: cs.display,
    position: cs.position, visibility: cs.visibility, w: e.clientWidth, h: e.clientHeight, sw: e.scrollWidth, sh: e.scrollHeight,
    kids: e.children.length}; };
  const pages = [...document.querySelectorAll("[data-vivliostyle-page-container]")];
  const chain = [];
  for (let e = pages[0]; e && e !== document.documentElement; e = e.parentElement) chain.push(desc(e));
  const inside = (p) => { const out = []; for (let e = p.firstElementChild, d = 0; e && d < 8; e = e.firstElementChild, d++) out.push(desc(e)); return out; };
  return {chain, pages: pages.map((p) => ({attrs: [...p.attributes].map((a) => a.name + "=" + a.value.slice(0, 100)),
    elements: p.querySelectorAll("*").length, roles: [...new Set([...p.querySelectorAll("[role]")].map((x) => x.getAttribute("role")))],
    first: inside(p)})),
    body: [...document.body.children].map((e) => e.tagName + "#" + e.id + (e.hidden ? "[hidden]" : "") + " " + getComputedStyle(e).display)};
})()`

func main() {
	browser := flag.String("browser", "", "Chrome for Testing executable")
	viewerLib := flag.String("viewer-lib", "", "installed @vivliostyle/viewer/lib directory")
	dir := flag.String("dir", "", "directory served to the viewer, holding the entries")
	entries := flag.String("entries", "", "comma-separated entry file names in --dir")
	repeat := flag.Int("repeat", 5, "renders of each entry per mode")
	modes := flag.String("modes", "sequential,pair,isolated-sequential,isolated-pair",
		"comma-separated modes: tokens joined by '-' from isolated (a browser context per render), pair (two renders "+
			"at a time), book (the viewer's book mode instead of a single document), nostyle (without the injected unit "+
			"style element), nosheet (without the appended unit stylesheet link), bare (nostyle, nosheet, and without the "+
			"end sentinel, lead and hidden target links); sequential is none of them")
	inspect := flag.String("inspect", "", "optional: file with a JavaScript expression evaluated after layout")
	dump := flag.Bool("dump", false, "evaluate a dump of the viewer's containers after layout (instead of --inspect) and keep it beside each kept PDF")
	port := flag.Int("port", 14571, "port; destination names embed it")
	keep := flag.String("keep", "", "optional: directory for every rendered PDF")
	report := flag.String("report", "", "JSON report")
	flag.Parse()
	if *browser == "" || *viewerLib == "" || *dir == "" || *entries == "" || *report == "" {
		fmt.Fprintln(os.Stderr, "structprobe: --browser, --viewer-lib, --dir, --entries and --report are required")
		os.Exit(2)
	}
	var script string
	if *inspect != "" {
		b, err := os.ReadFile(*inspect)
		if err != nil {
			fail(err)
		}
		script = string(b)
	}
	if *dump {
		script = dumpScript
	}
	ctx := context.Background()
	b, err := driver.Launch(ctx, *browser)
	if err != nil {
		fail(err)
	}
	defer b.Close()
	root, err := filepath.Abs(*dir)
	if err != nil {
		fail(err)
	}
	srv, err := driver.StartServer(*port, root, *viewerLib)
	if err != nil {
		fail(err)
	}
	defer srv.Close()
	work, err := os.MkdirTemp("", "structprobe")
	if err != nil {
		fail(err)
	}
	defer os.RemoveAll(work)
	names := strings.Split(*entries, ",")
	count := 0
	var mu sync.Mutex
	render := func(mode, name string, isolated bool) (string, error) {
		has := func(token string) bool { return strings.Contains("-"+mode+"-", "-"+token+"-") }
		entry := name
		if has("nostyle") || has("nosheet") || has("bare") {
			b, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				return "", err
			}
			text := string(b)
			if has("nostyle") || has("bare") {
				text = unitStyle.ReplaceAllString(text, "")
			}
			if has("nosheet") || has("bare") {
				text = unitSheet.ReplaceAllString(text, "")
			}
			if has("bare") {
				text = unitMarkup.ReplaceAllString(text, "")
			}
			entry = ".probe-" + mode + name
			if err := os.WriteFile(filepath.Join(root, entry), []byte(text), 0o644); err != nil {
				return "", err
			}
		}
		res, err := driver.Render(ctx, b, driver.Options{Entry: filepath.Join(root, entry), Server: srv, SingleDocument: !has("book"),
			Inspect: script, IsolatedContext: isolated})
		if err != nil {
			return "", err
		}
		mu.Lock()
		count++
		n := count
		mu.Unlock()
		pdf := filepath.Join(work, fmt.Sprintf("%s-%s-%d.pdf", mode, name, n))
		if *keep != "" {
			if err := os.MkdirAll(*keep, 0o755); err != nil {
				return "", err
			}
			pdf = filepath.Join(*keep, filepath.Base(pdf))
		}
		if err := os.WriteFile(pdf, res.PDF, 0o644); err != nil {
			return "", err
		}
		if len(res.Inspect) > 0 {
			if err := os.WriteFile(pdf+".inspect.json", res.Inspect, 0o644); err != nil {
				return "", err
			}
		}
		return topChain(pdf)
	}
	type tally map[string]int // chain -> renders
	out := map[string]map[string]tally{}
	add := func(mode, name, chain string) {
		mu.Lock()
		defer mu.Unlock()
		if out[mode] == nil {
			out[mode] = map[string]tally{}
		}
		if out[mode][name] == nil {
			out[mode][name] = tally{}
		}
		out[mode][name][chain]++
	}
	began := time.Now()
	for _, mode := range strings.Split(*modes, ",") {
		isolated := strings.Contains("-"+mode+"-", "-isolated-")
		pair := strings.Contains("-"+mode+"-", "-pair-")
		for i := 0; i < *repeat; i++ {
			for k, name := range names {
				if !pair {
					chain, err := render(mode, name, isolated)
					if err != nil {
						fail(fmt.Errorf("%s %s: %w", mode, name, err))
					}
					add(mode, name, chain)
					continue
				}
				// Two at a time: this entry and the next one, as a units
				// build renders neighbouring units concurrently.
				other := names[(k+1)%len(names)]
				var wg sync.WaitGroup
				errs := make([]error, 2)
				for j, n := range []string{name, other} {
					wg.Add(1)
					go func(j int, n string) {
						defer wg.Done()
						chain, err := render(mode, n, isolated)
						if err != nil {
							errs[j] = fmt.Errorf("%s %s: %w", mode, n, err)
							return
						}
						add(mode, n, chain)
					}(j, n)
				}
				wg.Wait()
				for _, err := range errs {
					if err != nil {
						fail(err)
					}
				}
			}
		}
	}
	rec := map[string]any{"schema_version": 1, "entries": names, "repeat": *repeat, "renders": count,
		"seconds": time.Since(began).Seconds(), "chains": out}
	data, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(*report, append(data, '\n'), 0o644); err != nil {
		fail(err)
	}
	modesSorted := make([]string, 0, len(out))
	for m := range out {
		modesSorted = append(modesSorted, m)
	}
	sort.Strings(modesSorted)
	for _, m := range modesSorted {
		for _, n := range names {
			fmt.Printf("%-20s %-32s %v\n", m, n, out[m][n])
		}
	}
}

// topChain reads a PDF's structure tree with qpdf and describes the Document
// and, while an element has exactly one element kid, that kid: role and
// number of kids at each level.
func topChain(pdf string) (string, error) {
	b, err := exec.Command("qpdf", "--json=2", "--json-key=qpdf", "--json-key=pages", "--json-stream-data=none", pdf).Output()
	if err != nil {
		return "", fmt.Errorf("qpdf %s: %w", pdf, err)
	}
	var data struct {
		Qpdf  []json.RawMessage `json:"qpdf"`
		Pages []any             `json:"pages"`
	}
	if err := json.Unmarshal(b, &data); err != nil || len(data.Qpdf) != 2 {
		return "", fmt.Errorf("unexpected qpdf JSON for %s", pdf)
	}
	var objects map[string]struct {
		Value any `json:"value"`
	}
	if err := json.Unmarshal(data.Qpdf[1], &objects); err != nil {
		return "", err
	}
	get := func(v any) map[string]any {
		if s, ok := v.(string); ok {
			d, _ := objects["obj:"+s].Value.(map[string]any)
			return d
		}
		d, _ := v.(map[string]any)
		return d
	}
	trailer, _ := objects["trailer"].Value.(map[string]any)
	tree := get(get(get(trailer["/Root"])["/StructTreeRoot"]))
	if tree == nil {
		return "untagged", nil
	}
	el := get(tree["/K"])
	var parts []string
	for depth := 0; el != nil && depth < 8; depth++ {
		var kids []any
		switch k := el["/K"].(type) {
		case []any:
			kids = k
		case nil:
		default:
			kids = []any{k}
		}
		parts = append(parts, fmt.Sprintf("%v(%d)", el["/S"], len(kids)))
		if len(kids) != 1 {
			break
		}
		next := get(kids[0])
		if next == nil || next["/S"] == nil {
			break
		}
		el = next
	}
	return fmt.Sprintf("%s [%d pages]", strings.Join(parts, " > "), len(data.Pages)), nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "structprobe:", err)
	os.Exit(1)
}
