package main

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// mark is logo E, Bracket: interval notation [ lo, hi ] around the estimate.
const mark = `<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M11.5 5H6v22h5.5M20.5 5H26v22h-5.5" fill="none" stroke="currentColor" stroke-width="2.5"/><circle class="logo-fill" cx="16" cy="16" r="4.2"/></svg>`

// head is shared by every page. go-import on every page lets
// `go install unnoise.dev/...` resolve whatever path the go tool asks for.
const head = `<meta name="go-import" content="unnoise.dev git https://github.com/unnoise-dev/unnoise">
  <meta name="go-source" content="unnoise.dev https://github.com/unnoise-dev/unnoise https://github.com/unnoise-dev/unnoise/tree/main{/dir} https://github.com/unnoise-dev/unnoise/blob/main{/dir}/{file}#L{line}">
  <meta name="theme-color" content="#f6f3eb">
  <link rel="icon" href="/favicon.svg" type="image/svg+xml">
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Bricolage+Grotesque:opsz,wght@12..96,600;12..96,700&amp;family=IBM+Plex+Mono:wght@400;500&amp;family=Instrument+Sans:wght@400;500;600&amp;display=swap">
  <script src="/theme.js"></script>
  <link rel="stylesheet" href="/styles.css">`

const header = `<a class="skip" href="#content">Skip to content</a>
  <header class="top">
    <div class="wrap">
      <a class="brand" href="/">` + mark + `unnoise</a>
      <nav aria-label="Sections">
        <a href="/#demo">Demo</a>
        <a href="/#how">How it works</a>
        <a href="/docs/">Docs</a>
        <a href="https://github.com/unnoise-dev/unnoise">GitHub</a>
      </nav>
      <details class="appearance" hidden>
        <summary>Appearance</summary>
        <div class="appearance-panel">
          <label for="theme-mode">Theme</label>
          <select id="theme-mode">
            <option value="system">System</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </select>
          <label class="color-safe"><input id="color-safe" type="checkbox"> Color-safe palette</label>
          <p>Blue and orange verdicts instead of green and red.</p>
        </div>
      </details>
    </div>
  </header>`

const footer = `<footer class="foot">
    <div class="wrap">
      <p><a class="brand" href="/">` + mark + `unnoise</a></p>
      <p><a href="https://github.com/unnoise-dev/unnoise">GitHub</a> · <a href="/docs/">Docs</a> · <a href="https://github.com/unnoise-dev/unnoise/releases">Releases</a></p>
      <p>&copy; 2026 The unnoise authors. Licensed under the <a href="https://github.com/unnoise-dev/unnoise/blob/main/LICENSE">MIT License</a>.</p>
    </div>
  </footer>`

var (
	// The README's documented commands and their outputs, which
	// cmd/unnoise's TestDocsOutput runs against the real CLI.
	readmeOutput      = regexp.MustCompile("(?s)```sh\n(unnoise [^\n]*)\n```\n<!-- output \\(exit (\\d)\\) -->\n```text\n(.*?)```")
	outputPlaceholder = regexp.MustCompile(`<!-- output: (unnoise [^>]*?) -->`)
	verdictWord       = regexp.MustCompile(`\b(inconclusive|regressed|regression|improved|no_meaningful_change|fail|pass)\b`)
)

// shared fills the <!-- head -->, <!-- header --> and <!-- footer -->
// placeholders of a hand-written page; a missing one is an error.
func shared(name, page string) (string, error) {
	for _, part := range [][2]string{{"<!-- head -->", head}, {"<!-- header -->", header}, {"<!-- footer -->", footer}} {
		if !strings.Contains(page, part[0]) {
			return "", fmt.Errorf("site/%s: no %s placeholder", name, part[0])
		}
		page = strings.Replace(page, part[0], part[1], 1)
	}
	return page, nil
}

// handWritten fills the shared parts of site/index.html and site/404.html, and
// replaces each <!-- output: COMMAND --> with the README's tested output for
// that exact command, so the front page cannot show stale numbers.
func handWritten(root fs.FS, out string) error {
	readme, err := fs.ReadFile(root, "README.md")
	if err != nil {
		return err
	}
	outputs := map[string]string{}
	for _, m := range readmeOutput.FindAllSubmatch(readme, -1) {
		outputs[string(m[1])] = string(m[3])
	}
	for _, name := range []string{"index.html", "404.html"} {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			return err
		}
		page, err := shared(name, string(data))
		if err != nil {
			return err
		}
		var missing []error
		page = outputPlaceholder.ReplaceAllStringFunc(page, func(m string) string {
			command := outputPlaceholder.FindStringSubmatch(m)[1]
			text, ok := outputs[command]
			if !ok {
				missing = append(missing, fmt.Errorf("site/%s: README.md has no tested output for %q", name, command))
				return m
			}
			escaped := html.EscapeString(strings.TrimRight(text, "\n"))
			return verdictWord.ReplaceAllString(escaped, `<span class="v v-$1">$1</span>`)
		})
		if err := errors.Join(missing...); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, name), []byte(page), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// goImportPage is served at unnoise.dev/<pkg>, the URL the go tool fetches
// (with ?go-get=1) for that import path. People are sent on to pkg.go.dev.
func goImportPage(pkg string) string {
	ref := "https://pkg.go.dev/" + module + "/" + pkg
	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>` + module + "/" + pkg + `</title>
  ` + head + `
  <meta http-equiv="refresh" content="0; url=` + ref + `">
</head>
<body><p><a href="` + ref + `">` + module + "/" + pkg + ` on pkg.go.dev</a></p></body>
</html>
`
}
