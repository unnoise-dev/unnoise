package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBuildRepository(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "site")
	if err := build(os.DirFS(filepath.Join("..", "..")), out, "https://unnoise.dev"); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// The go tool fetches https://unnoise.dev/<import path>?go-get=1.
	const meta = `<meta name="go-import" content="unnoise.dev git https://github.com/unnoise-dev/unnoise">`
	for _, name := range []string{"cmd/unnoise/index.html", "emit/index.html", "schema/index.html", "stats/index.html", "index.html", "404.html", "docs/cli/index.html"} {
		if !strings.Contains(read(name), meta) {
			t.Errorf("%s: no go-import meta", name)
		}
	}
	home := read("index.html")
	for _, want := range []string{"60 cases can detect changes of about 0.069 or more", `<span class="v v-regression">regression</span>`, "<header", "<footer"} {
		if !strings.Contains(home, want) {
			t.Errorf("index.html: missing %q", want)
		}
	}
	if strings.Contains(home, "<!-- ") {
		t.Error("index.html: a placeholder was not filled")
	}
	for _, internal := range []string{"docs/PLAN/index.html", "docs/TASKS/index.html", "docs/launch/index.html"} {
		if _, err := os.Stat(filepath.Join(out, internal)); err == nil {
			t.Errorf("%s: build records must not be published", internal)
		}
	}
}

func TestBuildFailures(t *testing.T) {
	t.Parallel()
	page := "<!-- head --><!-- header --><!-- footer -->"
	base := fstest.MapFS{
		"README.md":       {Data: []byte("# unnoise\n")},
		"site/404.html":   {Data: []byte(page)},
		"site/styles.css": {Data: []byte("")}, "site/docs.js": {Data: []byte("")},
		"site/theme.js": {Data: []byte("")}, "site/favicon.svg": {Data: []byte("")},
	}
	for name, tc := range map[string]struct{ file, data, want string }{
		"broken link":    {"docs/README.md", "# Docs\n\n[gone](gone.md)\n", "gone.md does not exist"},
		"missing output": {"site/index.html", page + "<!-- output: unnoise compare a b -->", `no tested output for "unnoise compare a b"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := fstest.MapFS{"site/index.html": {Data: []byte(page)}, "docs/README.md": {Data: []byte("# Docs\n")}}
			for k, v := range base {
				root[k] = v
			}
			root[tc.file] = &fstest.MapFile{Data: []byte(tc.data)}
			err := build(root, filepath.Join(t.TempDir(), "site"), "https://unnoise.dev")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}
