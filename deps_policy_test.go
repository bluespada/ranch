package ranch

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestDependencyPolicy(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go command unavailable: %v", err)
	}
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{.Main}}", "all")
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			t.Skipf("go command unavailable: %v", err)
		}
		t.Fatalf("go list -m all: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		path, main := fields[0], fields[1]
		if main == "true" {
			continue
		}
		if !strings.HasPrefix(path, "golang.org/x/") {
			t.Errorf("dependency %q is not the main module or a Go-team module (golang.org/x/*)", path)
		}
	}
}
