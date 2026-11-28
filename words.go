package mnemo

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed words/v1.txt
var words1 string

// Words is a versioned word list. Its order is part of the format: an
// id's last three characters pick a word by position.
type Words struct {
	version string
	list    []string
	bits    uint
}

// Words1 is the first list.
var Words1 = mustWords("1", strings.Fields(words1))

func mustWords(version string, list []string) *Words {
	w, err := NewWords(version, list)
	if err != nil {
		panic(err)
	}
	return w
}

// NewWords checks a list and makes it usable. It needs a power of two
// between 2 and 32,768 words, each lowercase a–z, none repeated.
func NewWords(version string, list []string) (*Words, error) {
	n := len(list)
	if n < 2 || n > 1<<15 || n&(n-1) != 0 {
		return nil, fmt.Errorf("mnemo: a word list needs a power of two between 2 and 32768 words, not %d", n)
	}
	seen := make(map[string]bool, n)
	for _, w := range list {
		if w == "" || strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") != "" {
			return nil, fmt.Errorf("mnemo: %q is not a lowercase a–z word", w)
		}
		if seen[w] {
			return nil, fmt.Errorf("mnemo: %q is listed twice", w)
		}
		seen[w] = true
	}
	bits := uint(0)
	for 1<<bits < n {
		bits++
	}
	return &Words{version: version, list: append([]string(nil), list...), bits: bits}, nil
}

// Version names the list.
func (w *Words) Version() string { return w.version }

// Len is the number of words.
func (w *Words) Len() int { return len(w.list) }

// List is a copy of the words in order.
func (w *Words) List() []string { return append([]string(nil), w.list...) }

// ForPart is the word an id's random part maps to: the low bits of its
// last three characters pick it.
func (w *Words) ForPart(part string) string {
	v := decodeBits(part[len(part)-3:])
	return w.list[v&(1<<w.bits-1)]
}
