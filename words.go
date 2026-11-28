package mnemo

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

//go:embed words/v1.txt
var words1 string

// words1Near is Words1's table of neighbours, made with the list so that no
// program pays to build it: each pair of confusable words, i before j, as
// two little-endian uint16 positions, in order. TestWords1Near holds it to
// the table buildNear makes.
//
//go:embed words/v1.near
var words1Near string

// Words is a versioned word list, safe for concurrent use. Its order is
// part of the format: an id's last three characters pick a word by
// position, so a released list never changes, and a new list is a new
// version.
type Words struct {
	version string
	list    []string
	bits    uint
	index   map[string]int

	nearOnce  sync.Once
	near      [][]int32
	nearPairs string // a shipped table, read on first use instead of built
}

// Words1 is the first list: 2,048 concrete, common English nouns of 4 to 8
// letters, each at least 2 edits from every other, none sounding like
// another, and no two starting with the same four letters. cmd/mnemo-words
// builds it from openly licensed dictionaries; NOTICE names them.
var Words1 = withNear(mustWords("1", strings.Fields(words1)), words1Near)

func withNear(w *Words, pairs string) *Words {
	w.nearPairs = pairs
	return w
}

func mustWords(version string, list []string) *Words {
	w, err := NewWords(version, list)
	if err != nil {
		panic(err)
	}
	return w
}

// NewWords checks a list and makes it usable, for a program that brings
// its own. It needs a power of two between 2 and 32,768 words, each
// lowercase a–z, none repeated. The version is the program's name for the
// list. The first New with the list compares every pair of its words to
// find the ones a person could take for each other, which for 2,048 words
// takes tens of milliseconds; Words1 ships that table instead.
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
	index := make(map[string]int, n)
	for i, w := range list {
		index[w] = i
	}
	return &Words{version: version, list: append([]string(nil), list...), bits: bits, index: index}, nil
}

// Version names the list.
func (w *Words) Version() string { return w.version }

// Len is the number of words.
func (w *Words) Len() int { return len(w.list) }

// List is a copy of the words in order.
func (w *Words) List() []string { return append([]string(nil), w.list...) }

// ForID is the word an id maps to: the low bits of its last three
// characters pick it, so every id has one. It is "" if id is not an id
// ([ValidID]).
func (w *Words) ForID(id string) string {
	if !ValidID(id) {
		return ""
	}
	v := decodeBits(id[len(id)-3:])
	return w.list[v&(1<<w.bits-1)]
}

// neighbours are the positions of the words a person could take word for:
// the same first three letters, or fewer than 3 edits apart. Nil if word
// is not listed. The slice is shared: don't change it.
func (w *Words) neighbours(word string) []int32 {
	i, ok := w.index[word]
	if !ok {
		return nil
	}
	w.nearOnce.Do(w.buildNear)
	return w.near[i]
}

func (w *Words) buildNear() {
	if near, ok := nearFromPairs(len(w.list), w.nearPairs); ok {
		w.near = near
		return
	}
	n := len(w.list)
	hist := make([][26]int8, n)
	for i, s := range w.list {
		for j := 0; j < len(s); j++ {
			hist[i][s[j]-'a']++
		}
	}
	w.near = make([][]int32, n)
	for i := 0; i < n; i++ {
		a := w.list[i]
		for j := i + 1; j < n; j++ {
			b := w.list[j]
			if !confusable(a, b, &hist[i], &hist[j]) {
				continue
			}
			w.near[i] = append(w.near[i], int32(j))
			w.near[j] = append(w.near[j], int32(i))
		}
	}
}

// nearFromPairs reads a table of neighbours for n words from its pairs,
// as words1Near holds them. It is false if pairs is empty or isn't a
// table for n words.
func nearFromPairs(n int, pairs string) ([][]int32, bool) {
	if pairs == "" || len(pairs)%4 != 0 {
		return nil, false
	}
	pair := func(k int) (int, int) {
		return int(pairs[k]) | int(pairs[k+1])<<8, int(pairs[k+2]) | int(pairs[k+3])<<8
	}
	deg := make([]int, n)
	for k := 0; k < len(pairs); k += 4 {
		i, j := pair(k)
		if i >= j || j >= n {
			return nil, false
		}
		deg[i]++
		deg[j]++
	}
	flat := make([]int32, len(pairs)/2)
	near := make([][]int32, n)
	off := 0
	for i, d := range deg {
		near[i] = flat[off : off : off+d]
		off += d
	}
	for k := 0; k < len(pairs); k += 4 {
		i, j := pair(k)
		near[i] = append(near[i], int32(j))
		near[j] = append(near[j], int32(i))
	}
	return near, true
}

func confusable(a, b string, ha, hb *[26]int8) bool {
	if len(a) >= 3 && len(b) >= 3 && a[:3] == b[:3] {
		return true
	}
	if d := len(a) - len(b); d > 2 || d < -2 {
		return false
	}
	// Each edit changes the letter counts by at most 2, so counts that
	// differ by more than 4 are 3 or more edits apart.
	diff := 0
	for k := range ha {
		d := int(ha[k]) - int(hb[k])
		if d < 0 {
			d = -d
		}
		diff += d
	}
	return diff <= 4 && Distance(a, b) < 3
}

// Distance is the Damerau edit distance between a and b in its restricted
// form (optimal string alignment): insertions, deletions, substitutions
// and swaps of two neighbouring letters each count one. It is the measure
// a typo is: one slip is one edit.
func Distance(a, b string) int {
	if len(a) < len(b) {
		a, b = b, a
	}
	n := len(b) + 1
	var buf [3 * 33]int
	var rows []int
	if 3*n <= len(buf) {
		rows = buf[:3*n]
	} else {
		rows = make([]int, 3*n)
	}
	pp, p, c := rows[:n], rows[n:2*n], rows[2*n:]
	for j := range p {
		p[j] = j
	}
	for i := 1; i <= len(a); i++ {
		c[0] = i
		for j := 1; j < n; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			c[j] = min(p[j]+1, c[j-1]+1, p[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				c[j] = min(c[j], pp[j-2]+1)
			}
		}
		pp, p, c = p, c, pp
	}
	return p[n-1]
}
