package web_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nbyoung/tableaud/internal/source"
	"github.com/nbyoung/tableaud/internal/web"
)

// plainLinker spells a link as its view alone, which is enough for the frame;
// the daemon's own Linker is tested in package serve and, against Page, in
// links_test.go.
type plainLinker struct{}

func (plainLinker) Page(l web.Link) string              { return "/" + l.View }
func (plainLinker) Static(name string) string           { return "/static/" + name }
func (plainLinker) Reference(ref string) (string, bool) { return web.AbsoluteReference(ref) }

func page(view web.View) *web.Page {
	return &web.Page{
		View:    view,
		Params:  web.NewParams(),
		Project: &source.Project{Title: "Weather station", Root: "a1c0", Ref: "main", Commit: "edb30d2baa5e", Date: "2026-09-17", Worktree: true},
		Viewer:  source.Viewer{Email: "ben@example.org", Roles: []string{"contributor"}},
		Data:    map[string]any{"rows": []any{"a"}},
		Link:    plainLinker{},
		Live:    &web.Live{URL: "/" + view.Name, Every: "2s", Headers: `{"If-None-Match":"\"x\""}`},
		Scripts: true,
		Version: "dev",
	}
}

// TestFrame covers T21: every placeholder page parses and holds the skip
// link, ten nav entries with one aria-current, the context line, the main
// element with the view's class and the footer's link.
func TestFrame(t *testing.T) {
	if len(web.Views) != 10 {
		t.Fatalf("%d views, VIEWS.md has ten", len(web.Views))
	}
	for _, v := range web.Views {
		var doc, frag bytes.Buffer
		if err := web.Render(&doc, web.Document, page(v)); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		if err := web.Render(&frag, web.Fragment, page(v)); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		body := doc.String()
		for _, want := range []string{
			"<!doctype html>",
			`<a class="skip" href="#main">`,
			`<p class="context">Weather station · the working tree on <code>main</code> at <code>edb30d2</code>, 2026-09-17 · viewer ben@example.org, contributor</p>`,
			`<main id="main" class="v-` + v.Name + `">`,
			`<footer class="site">`,
			`the link to this page</a>`,
			`<h1>` + v.Title + `</h1>`,
			`<title>` + v.Title + ` · Weather station</title>`,
			`/static/htmx/htmx.min.js`,
			`/static/tableaud.js`,
			`/static/tableaud.css`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: the document lacks %q", v.Name, want)
			}
		}
		if n := strings.Count(body, `<li><a href=`); n != 10 {
			t.Errorf("%s: %d nav entries, want 10", v.Name, n)
		}
		if n := strings.Count(body, `aria-current="page"`); n != 1 {
			t.Errorf("%s: %d aria-current, want 1", v.Name, n)
		}
		if !strings.Contains(body, frag.String()) {
			t.Errorf("%s: the document does not hold the fragment byte for byte", v.Name)
		}
		if strings.Contains(frag.String(), "<html") {
			t.Errorf("%s: the fragment holds a document", v.Name)
		}
	}
}

// TestFrameWithoutScripts checks the export's shape for every view: no script,
// no poll and no hx- attribute, and with scripts the frame's own target and swap.
func TestFrameWithoutScripts(t *testing.T) {
	for _, v := range web.Views {
		p := page(v)
		p.Scripts, p.Live = false, nil
		var b, frag bytes.Buffer
		if err := web.Render(&b, web.Document, p); err != nil {
			t.Fatal(err)
		}
		if err := web.Render(&frag, web.Fragment, p); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"<script", "htmx-config", "hx-"} {
			if strings.Contains(b.String(), bad) || strings.Contains(frag.String(), bad) {
				t.Errorf("%s: a page without scripts holds %q", v.Name, bad)
			}
		}
		if !strings.Contains(b.String(), `<div id="page">`) {
			t.Errorf("%s: the frame lost its id", v.Name)
		}
	}
	var b bytes.Buffer
	if err := web.Render(&b, web.Fragment, page(web.Views[0])); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), `<div id="page" hx-target="this" hx-swap="outerHTML" hx-get="/tableau"`) {
		t.Errorf("a page with scripts: %.120s", b.String())
	}
}

// TestRaw checks that markup the caller draws replaces the view's body inside
// the frame, byte for byte, and that Render does not call the adapter for it.
func TestRaw(t *testing.T) {
	const raw = `<h1>Raw</h1><p>Drawn by the caller, <a href="x.html">linked</a>.</p>`
	called := false
	register(t, "task", func(web.Env) any { called = true; return nil })
	for _, v := range web.Views {
		p := page(v)
		p.Scripts, p.Live, p.Data, p.Raw = false, nil, nil, raw
		var b bytes.Buffer
		if err := web.Render(&b, web.Document, p); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		want := `<main id="main" class="v-` + v.Name + `">` + raw + "\n</main>"
		if !strings.Contains(b.String(), want) || strings.Contains(b.String(), "<pre>") {
			t.Errorf("%s: the raw markup does not stand in main:\n%s", v.Name, b.String())
		}
	}
	if called {
		t.Error("Render called the adapter for a page with raw markup")
	}
}

// TestFrameError checks an error page in the frame, with its diagnostics and
// the reset control.
func TestFrameError(t *testing.T) {
	p := page(web.Views[0])
	p.Project, p.Data = nil, nil
	p.Err = &web.PageError{
		Status: 503, Text: "Service Unavailable", Message: "the project does not validate",
		Reset:       "/tableau",
		Diagnostics: []source.Diagnostic{{Severity: "error", Code: "S1", Path: ".tableaux/tasks/a1c0.yaml", Message: "no title"}},
	}
	var b bytes.Buffer
	if err := web.Render(&b, web.Document, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<main id="main" class="error">`, `<h1>503 Service Unavailable</h1>`, `<code>S1</code> error`,
		`.tableaux/tasks/a1c0.yaml`, `no title`, `data-columns="">Return to the default window`, `hx-get="/tableau"`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the error page lacks %q:\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "the link to this page") || strings.Contains(b.String(), `class="context"`) {
		t.Error("the error page names a link or a project that is not there")
	}
}

// TestRenderPartAndFailure checks that a template error writes nothing and that
// an unknown part is an error.
func TestRenderPartAndFailure(t *testing.T) {
	p := page(web.Views[0])
	p.Params.Part = "nosuch"
	var b bytes.Buffer
	if err := web.Render(&b, web.Part, p); err == nil || b.Len() != 0 {
		t.Errorf("an unknown part: err %v, %d bytes written", err, b.Len())
	}
	p = page(web.Views[0])
	p.Data = func() {} // json cannot encode it
	if err := web.Render(&b, web.Document, p); err == nil || b.Len() != 0 {
		t.Errorf("a failing template: err %v, %d bytes written", err, b.Len())
	}
}

// TestTemplatesStayNeutral covers T19: outside base.html, no template writes
// an address, names a header, loads a script or leaves the directory.
func TestTemplatesStayNeutral(t *testing.T) {
	bad := []string{`href="/`, `src="/`, `http`, `../`, `HX-Request`, `<script`}
	n := 0
	err := fs.WalkDir(web.Templates, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == "templates/base.html" {
			return err
		}
		b, err := fs.ReadFile(web.Templates, path)
		if err != nil {
			return err
		}
		n++
		for _, s := range bad {
			if strings.Contains(string(b), s) {
				t.Errorf("%s holds %q", path, s)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 10 {
		t.Errorf("scanned %d templates, want at least the ten placeholders", n)
	}
}

// TestStaticHoldsHTMX checks that Static holds the vendored HTMX script and its
// licence. scripts/vendor-htmx.sh fetches both.
func TestStaticHoldsHTMX(t *testing.T) {
	for _, name := range []string{"static/htmx/htmx.min.js", "static/htmx/LICENSE"} {
		info, err := fs.Stat(web.Static, name)
		if err != nil {
			t.Errorf("%s is missing: %v; run scripts/vendor-htmx.sh", name, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("%s is empty", name)
		}
	}
	b, err := fs.ReadFile(web.Static, "static/htmx/htmx.min.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`version:"2.0.6"`)) {
		t.Error("the vendored HTMX is not 2.0.6")
	}
}

// sharedBlock is the SHA-256 of the shared style block, from "/* shared:"
// through "/* end shared */" and its newline: the mockups' block with the
// Tableaux palette.
const sharedBlock = "900cd5d43ee0798036e88f8173d170dfded0b008e7a34741b25c182f338e9640"

// TestStyleSheetStartsWithTheSharedBlock covers the style half of T20.
func TestStyleSheetStartsWithTheSharedBlock(t *testing.T) {
	b, err := fs.ReadFile(web.Static, "static/tableaud.css")
	if err != nil {
		t.Fatal(err)
	}
	const end = "/* end shared */\n"
	i := bytes.Index(b, []byte(end))
	if !bytes.HasPrefix(b, []byte("/* shared:")) || i < 0 {
		t.Fatal("the style sheet does not start with the shared block")
	}
	sum := sha256.Sum256(b[:i+len(end)])
	if got := hex.EncodeToString(sum[:]); got != sharedBlock {
		t.Errorf("the shared block hashes to %s, want %s", got, sharedBlock)
	}
}

// TestScriptIsSmall checks that the one script of tableaud's own stays under
// eighty lines and has no build step.
func TestScriptIsSmall(t *testing.T) {
	b, err := fs.ReadFile(web.Static, "static/tableaud.js")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "\n"); n >= 80 {
		t.Errorf("tableaud.js has %d lines, want fewer than 80", n)
	}
}

// columnsScript runs the cases of testdata/columns.json through redirectFor
// and prints the answers as a JSON array.
const columnsScript = `
const script = require(process.argv[2]);
const doc = JSON.parse(require('fs').readFileSync(process.argv[3], 'utf8'));
const out = doc.cases.map(c => script.redirectFor(c.pathname, c.search, c.hash, c.stored));
process.stdout.write(JSON.stringify(out));
`

// TestColumnRule covers T24: the script's column rule, under node where the
// host has it.
func TestColumnRule(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; the script's syntax stands unproven until CI runs this test")
	}
	raw, err := os.ReadFile("testdata/columns.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Redirect *string `json:"redirect"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	runner := filepath.Join(dir, "run.js")
	if err := os.WriteFile(runner, []byte(columnsScript), 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs("static/tableaud.js")
	cases, _ := filepath.Abs("testdata/columns.json")
	out, err := exec.Command(node, runner, script, cases).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got []*string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node printed %q: %v", out, err)
	}
	if len(got) != len(doc.Cases) {
		t.Fatalf("%d answers for %d cases", len(got), len(doc.Cases))
	}
	for i, c := range doc.Cases {
		switch {
		case c.Redirect == nil && got[i] != nil:
			t.Errorf("case %d: redirects to %s, want to stay", i, *got[i])
		case c.Redirect != nil && got[i] == nil:
			t.Errorf("case %d: stays, want %s", i, *c.Redirect)
		case c.Redirect != nil && *c.Redirect != *got[i]:
			t.Errorf("case %d: %s, want %s", i, *got[i], *c.Redirect)
		}
	}
}

// TestScriptNamesTheMarkup covers the first half of T12: the script stays under
// eighty lines and holds defaultChecked, input[name="columns"], form.columns
// and a[data-columns], the names the markup of the column form writes.
func TestScriptNamesTheMarkup(t *testing.T) {
	b, err := fs.ReadFile(web.Static, "static/tableaud.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"defaultChecked", `input[name="columns"]`, "form.columns", "a[data-columns]"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("tableaud.js lacks %s", want)
		}
	}
	f := fixtureNamed(t, "tableau")
	root := mustParse(t, render(t, web.Document, f.page()))
	forms := root.byClass("form", "columns")
	if len(forms) != 1 {
		t.Fatalf("%d column forms", len(forms))
	}
	boxes := 0
	for _, in := range forms[0].find("input") {
		if in.Attr["name"] == "columns" && in.Attr["type"] == "checkbox" {
			boxes++
		}
	}
	if boxes == 0 {
		t.Error("the markup writes no input named columns")
	}
	m := clone(t, f.Model.(*web.TableauView))
	m.Grid.Control.Reset = &web.Control{Href: "V/tableau", Swap: true}
	root = mustParse(t, render(t, web.Document, pageOf(f.View, m)))
	found := 0
	for _, a := range root.find("a") {
		if v, ok := a.Attr["data-columns"]; ok && v == "" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("%d links with data-columns", found)
	}
}

// submitScript drives the listeners of tableaud.js with a stub of the page and
// prints the writes to the store as a JSON array.
const submitScript = `
const listeners = {}, log = [];
global.document = {
  addEventListener: (type, fn) => { listeners[type] = fn; },
  querySelectorAll: () => [],
};
global.location = { pathname: '/tableau', search: '', hash: '', replace: () => {} };
global.window = { localStorage: {
  getItem: () => null,
  setItem: (k, v) => log.push(['set', k, v]),
  removeItem: (k) => log.push(['remove', k]),
} };
require(process.argv[2]);
const box = (value, checked, defaultChecked) => ({ value, checked, defaultChecked });
const form = (boxes) => ({ matches: (s) => s === 'form.columns', querySelectorAll: () => boxes });
const submit = (boxes) => listeners.submit({ target: form(boxes) });
submit([box('a', true, true), box('b', true, true)]);                 // unchanged: nothing
submit([box('a', true, true), box('b', false, true)]);                // a box cleared: a
submit([box('a', true, false), box('b', true, true)]);                // a box set: a,b
submit([box('a', false, true), box('b', false, true)]);               // none set: the default window
listeners.submit({ target: { matches: () => false } });               // another form: nothing
listeners.click({ target: { closest: () => ({ getAttribute: () => '' }) } });  // the reset link
listeners.click({ target: { closest: () => null } });                 // no link: nothing
process.stdout.write(JSON.stringify(log));
`

// TestSubmitStoresOnlyAChoice covers the second half of T12: the submit
// listener stores the list of the boxes only when a reader changed a box, and
// the reset link clears the store. It runs the script under node where the
// host has it.
func TestSubmitStoresOnlyAChoice(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; the listener stands unproven until CI runs this test")
	}
	dir := t.TempDir()
	runner := filepath.Join(dir, "run.js")
	if err := os.WriteFile(runner, []byte(submitScript), 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs("static/tableaud.js")
	out, err := exec.Command(node, runner, script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	const want = `[["set","tableaud.columns.tableau","a"],["set","tableaud.columns.tableau","a,b"],["remove","tableaud.columns.tableau"],["remove","tableaud.columns.tableau"]]`
	if string(out) != want {
		t.Errorf("the store saw %s, want %s", out, want)
	}
}

// foldsScript runs tableaud.js against a fake document and location and
// prints, for each case of Job 2, the open state of the folds as JSON.
const foldsScript = `
const listeners = {};
const folds = ['a', 'b'].map(id => ({ id, open: false }));
global.document = {
  addEventListener: (type, fn) => { listeners[type] = fn; },
  querySelectorAll: () => folds,
};
global.location = { pathname: '/task', search: '', hash: '' };
require(process.argv[2]);
const page = { id: 'page' }, body = { id: '' };
const fire = (type, target, shouldSwap) => listeners[type]({ detail: { target, shouldSwap } });
const state = () => folds.map(f => f.open);
const out = {};

// A 304 poll swaps nothing; the fold opened after it stays open when its part arrives.
fire('htmx:beforeSwap', page, false);
folds[0].open = true;
fire('htmx:beforeSwap', body, true);
fire('htmx:afterSwap', body, true);
out.poll304 = state();

// A 200 poll swaps #page: the folds keep the state they had before the swap.
folds[0].open = true; folds[1].open = false;
fire('htmx:beforeSwap', page, true);
folds[0].open = false; folds[1].open = true; // the new page draws the other states
fire('htmx:afterSwap', page, true);
out.poll200 = state();

// A part's swap with no poll before it changes no fold.
folds[0].open = false; folds[1].open = true;
fire('htmx:beforeSwap', body, true);
folds[0].open = true;
fire('htmx:afterSwap', body, true);
out.part = state();
process.stdout.write(JSON.stringify(out));
`

// TestFoldRecord covers Job 2 of the script under node: a refresh that swaps
// nothing leaves no record for the next swap to put back (49ce decision 23).
func TestFoldRecord(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; the script's syntax stands unproven until CI runs this test")
	}
	dir := t.TempDir()
	runner := filepath.Join(dir, "run.js")
	if err := os.WriteFile(runner, []byte(foldsScript), 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs("static/tableaud.js")
	out, err := exec.Command(node, runner, script).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got map[string][]bool
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node printed %q: %v", out, err)
	}
	want := map[string][]bool{
		"poll304": {true, false}, // the fold the viewer opened stays open
		"poll200": {true, false}, // the states before the swap come back
		"part":    {true, true},  // a part's swap puts nothing back
	}
	for name, w := range want {
		if !slices.Equal(got[name], w) {
			t.Errorf("%s: folds open %v, want %v", name, got[name], w)
		}
	}
}
