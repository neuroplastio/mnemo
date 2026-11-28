package mnemo

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeCode: every Go block in README.md is the body of an example in
// example_test.go, one tab out, so the README runs as the examples do.
func TestReadmeCode(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	examples, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(readme), "```go\n")[1:]
	if len(blocks) == 0 {
		t.Fatal("README.md has no Go block")
	}
	for _, b := range blocks {
		code, _, ok := strings.Cut(b, "```")
		if !ok {
			t.Fatal("README.md: a Go block isn't closed")
		}
		lines := strings.Split(strings.TrimSuffix(code, "\n"), "\n")
		for i, l := range lines {
			if l != "" {
				lines[i] = "\t" + l
			}
		}
		if body := strings.Join(lines, "\n") + "\n}"; !strings.Contains(string(examples), body) {
			t.Errorf("README.md's block is no example's body:\n%s", code)
		}
	}
}
