//go:build unix

package ingest

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestDirectorySkipsNonRegularFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "live.jsonl"), 0600); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	if _, err := Read([]string{dir}, ""); err == nil || !strings.Contains(err.Error(), "no .jsonl") {
		t.Fatal(err)
	}
}
