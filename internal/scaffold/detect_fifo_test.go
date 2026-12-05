//go:build unix

package scaffold

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestDetectDoesNotBlockOnFIFOs: detection must never open a FIFO (it would block until a writer
// appears), whether it is named like a manifest or like a directory a glob walks through.
func TestDetectDoesNotBlockOnFIFOs(t *testing.T) {
	for _, fifo := range []string{"src", "package.json", "app.gemspec", "go.mod", "exe"} {
		t.Run(fifo, func(t *testing.T) {
			dir := t.TempDir()
			if err := syscall.Mkfifo(filepath.Join(dir, fifo), 0o600); err != nil {
				t.Skipf("mkfifo: %v", err)
			}
			done := make(chan error, 1)
			go func() { _, err := Detect(dir); done <- err }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Detect: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Detect blocked on a FIFO")
			}
		})
	}
}
