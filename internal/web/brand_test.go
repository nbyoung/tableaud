package web_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/nbyoung/tableaud/internal/web"
)

// brandDir finds brand/assets of the tableaux checkout, which sits beside this
// repository, above its worktree or around it as a submodule.
func brandDir(t *testing.T) string {
	t.Helper()
	cands := []string{
		"../../../tableaux/brand/assets",
		"../../../../tableaux/brand/assets",
		"../../../../brand/assets",
	}
	if d := os.Getenv("TABLEAUX_DIR"); d != "" {
		cands = append([]string{filepath.Join(d, "brand", "assets")}, cands...)
	}
	for _, c := range cands {
		if fi, err := os.Stat(filepath.Join(c, "logo-flat.svg")); err == nil && !fi.IsDir() {
			return c
		}
	}
	t.Skip("the tableaux checkout with brand/assets is absent; set TABLEAUX_DIR to its directory")
	return ""
}

// TestLogosMatchTableaux checks that the three logos under static/ are the
// tableaux repository's, byte for byte: extract.py cuts them there, and this
// repository only copies them.
func TestLogosMatchTableaux(t *testing.T) {
	dir := brandDir(t)
	for _, name := range []string{"logo-3d.svg", "logo-flat.svg", "logo-outline.svg"} {
		got, err := fs.ReadFile(web.Static, "static/"+name)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("static/%s differs from %s; copy it from there", name, filepath.Join(dir, name))
		}
	}
}

// TestLogoAndIcon checks the medium's choice: the daemon's live page shows the
// 3D logo with the flat icon, and the export's snapshot the flat logo with
// the outline icon. The logo leads to the global tableau.
func TestLogoAndIcon(t *testing.T) {
	v, _ := web.Lookup("task")
	for _, c := range []struct {
		scripts    bool
		logo, icon string
	}{
		{true, "logo-3d.svg", "logo-flat.svg"},
		{false, "logo-flat.svg", "logo-outline.svg"},
	} {
		p := &web.Page{View: v, Params: web.NewParams(), Link: plainLinker{}, Scripts: c.scripts}
		if got := p.Logo(); got != c.logo {
			t.Errorf("scripts %v: logo %q, want %q", c.scripts, got, c.logo)
		}
		if got := p.Icon(); got != c.icon {
			t.Errorf("scripts %v: icon %q, want %q", c.scripts, got, c.icon)
		}
		if got, want := p.Home(), p.To("tableau"); got != want || got == "" {
			t.Errorf("scripts %v: home %q, want %q", c.scripts, got, want)
		}
		if _, err := fs.Stat(web.Static, "static/"+c.logo); err != nil {
			t.Error(err)
		}
		if _, err := fs.Stat(web.Static, "static/"+c.icon); err != nil {
			t.Error(err)
		}
	}
}
