package mnemo

import (
	"sort"
	"strings"
	"time"
)

// A tally is what shown forms are computed over: every id and every name,
// sorted, with repeats kept. An Index keeps one for its own space and a
// Join one for all its spaces together.
type tally struct {
	ids     []string       // sorted, repeats kept
	names   map[string]int // lowercase name → count
	allName []string       // lowercase names, sorted, repeats kept
}

func newTally() tally { return tally{names: map[string]int{}} }

func (t *tally) clone() tally {
	c := tally{
		ids:     append([]string(nil), t.ids...),
		names:   make(map[string]int, len(t.names)),
		allName: append([]string(nil), t.allName...),
	}
	for k, v := range t.names {
		c.names[k] = v
	}
	return c
}

func insertSorted(s []string, v string) []string {
	i := sort.SearchStrings(s, v)
	s = append(s, "")
	copy(s[i+1:], s[i:])
	s[i] = v
	return s
}

func deleteSorted(s []string, v string) []string {
	i := sort.SearchStrings(s, v)
	if i < len(s) && s[i] == v {
		s = append(s[:i], s[i+1:]...)
	}
	return s
}

// mergeSorted is a and b together, sorted, repeats kept.
func mergeSorted(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] <= b[j] {
			out = append(out, a[i])
			i++
		} else {
			out = append(out, b[j])
			j++
		}
	}
	out = append(out, a[i:]...)
	return append(out, b[j:]...)
}

// subtractSorted is a without one copy of each string in b, both sorted;
// b holds only strings a has.
func subtractSorted(a, b []string) []string {
	out := make([]string, 0, max(0, len(a)-len(b)))
	j := 0
	for _, v := range a {
		if j < len(b) && b[j] == v {
			j++
			continue
		}
		out = append(out, v)
	}
	return out
}

func (t *tally) add(id, name string) {
	t.ids = insertSorted(t.ids, id)
	t.countName(name, 1)
}

func (t *tally) remove(id, name string) {
	t.ids = deleteSorted(t.ids, id)
	t.countName(name, -1)
}

func (t *tally) countName(name string, d int) {
	name = strings.ToLower(name)
	if t.names[name] += d; t.names[name] <= 0 {
		delete(t.names, name)
	}
	if d > 0 {
		t.allName = insertSorted(t.allName, name)
	} else {
		t.allName = deleteSorted(t.allName, name)
	}
}

// merge adds all of o; unmerge takes it away again.
func (t *tally) merge(o *tally) {
	t.ids = mergeSorted(t.ids, o.ids)
	t.allName = mergeSorted(t.allName, o.allName)
	for k, v := range o.names {
		t.names[k] += v
	}
}

func (t *tally) unmerge(o *tally) {
	t.ids = subtractSorted(t.ids, o.ids)
	t.allName = subtractSorted(t.allName, o.allName)
	for k, v := range o.names {
		if t.names[k] -= v; t.names[k] <= 0 {
			delete(t.names, k)
		}
	}
}

// idCount is how many entries have id.
func (t *tally) idCount(id string) int {
	i := sort.SearchStrings(t.ids, id)
	n := 0
	for ; i+n < len(t.ids) && t.ids[i+n] == id; n++ {
	}
	return n
}

// namePrefixed reports whether some name starts with p.
func (t *tally) namePrefixed(p string) bool {
	i := sort.SearchStrings(t.allName, p)
	return i < len(t.allName) && strings.HasPrefix(t.allName[i], p)
}

func lcp(a, b string) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// prefixLen is the length of the shortest prefix of id that no other id
// in the sorted list ids shares and that starts no name of t, at least one
// character.
func (t *tally) prefixLen(ids []string, id string) int {
	i := sort.SearchStrings(ids, id)
	l := 1
	for j := i - 1; j >= 0; j-- {
		if ids[j] != id {
			l = max(l, lcp(ids[j], id)+1)
			break
		}
	}
	for j := i; j < len(ids); j++ {
		if ids[j] != id {
			l = max(l, lcp(ids[j], id)+1)
			break
		}
	}
	l = min(l, len(id))
	for l < len(id) && t.namePrefixed(id[:l]) {
		l++
	}
	return l
}

// show is e's shortest form over all, the tally of everything shown
// together; own is the tally of e's space, labelled label. A space's ids
// are unique in it, so an id all holds twice is in two spaces, and only
// then does the label show.
func show(all, own *tally, label string, e Entry) Shown {
	name := strings.ToLower(e.Name)
	if all.names[name] == 1 {
		return Shown{Name: e.Name}
	}
	if all.idCount(e.ID) < 2 {
		return Shown{Name: e.Name, Prefix: e.ID[:all.prefixLen(all.ids, e.ID)]}
	}
	s := Shown{Space: label, Name: e.Name}
	if own.names[name] > 1 {
		s.Prefix = e.ID[:all.prefixLen(own.ids, e.ID)]
	}
	return s
}

// freedSet is a space's freed records: when each name and each shown
// prefix was last freed.
type freedSet struct {
	name   map[string]time.Time
	prefix map[string]time.Time
}

func newFreedSet() freedSet {
	return freedSet{name: map[string]time.Time{}, prefix: map[string]time.Time{}}
}

func (f *freedSet) clone() freedSet {
	c := freedSet{name: make(map[string]time.Time, len(f.name)), prefix: make(map[string]time.Time, len(f.prefix))}
	for k, v := range f.name {
		c.name[k] = v
	}
	for k, v := range f.prefix {
		c.prefix[k] = v
	}
	return c
}

// A query is a handle as typed: "label:name prefix", every part but the
// name optional.
type query struct {
	label, name, prefix string
}

func parseQuery(input string) (query, bool) {
	var q query
	input = strings.TrimSpace(input)
	if i := strings.LastIndexByte(input, ':'); i >= 0 {
		q.label, input = input[:i], input[i+1:]
	}
	q.name = strings.ToLower(input)
	if i := strings.IndexByte(input, ' '); i >= 0 {
		q.name, q.prefix = strings.ToLower(input[:i]), strings.ToLower(strings.TrimSpace(input[i+1:]))
	}
	return q, q.name != ""
}

// match reports whether e is an exact match of q (its name, its id, or
// its name and an id prefix) or a prefix match (of its name or its id).
func (q query) match(e Entry) (exact, near bool) {
	en := strings.ToLower(e.Name)
	if q.prefix != "" {
		return en == q.name && strings.HasPrefix(e.ID, q.prefix), false
	}
	if en == q.name || e.ID == q.name {
		return true, false
	}
	return false, strings.HasPrefix(en, q.name) || strings.HasPrefix(e.ID, q.name)
}
