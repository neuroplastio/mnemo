package mnemo

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// An Entry is one resource the index knows: the machine that owns it, its
// id and its name.
type Entry struct {
	Machine string
	ID      string
	Name    string
}

// A Ref names one entry. The same id can exist on two machines only if
// both handed it out while out of touch.
type Ref struct {
	Machine string
	ID      string
}

// Shown is an entry's shortest unambiguous form: its name, the id prefix
// that tells it apart when the name is shared, and its machine when even
// the full id is shared. [Format] spells it.
type Shown struct {
	Machine string
	Name    string
	Prefix  string
}

// Format spells a shown form: "amber", "amber pj" or "fw:amber pj".
func Format(s Shown) string {
	var b strings.Builder
	if s.Machine != "" {
		b.WriteString(s.Machine)
		b.WriteByte(':')
	}
	b.WriteString(s.Name)
	if s.Prefix != "" {
		b.WriteByte(' ')
		b.WriteString(s.Prefix)
	}
	return b.String()
}

// A Freed record is what a removed entry leaves behind, so the generator
// avoids handing its handle out again soon: its kind and name, and the id
// prefix it was shown with, if any.
type Freed struct {
	Kind   string
	Name   string
	Prefix string
	At     time.Time
}

// Config sets up an [Index]. Zero fields take the defaults.
type Config struct {
	// Machine names this machine. Entries added with no machine are its.
	Machine string
	// Words is the word list new ids take their names from. Default [Words1].
	Words *Words
	// Layout scores typing cost. Default [QWERTY].
	Layout *Layout
	// Candidates is how many random ids [Index.New] draws to choose from.
	// Default 64.
	Candidates int
	// Tolerance is how far above the cheapest candidate's typing cost a
	// candidate may be and still be picked, as a fraction. Default 0.15;
	// negative means 0.
	Tolerance float64
	// PrefixWeight weighs the id prefix's typing cost against the word's.
	// Default 0.5.
	PrefixWeight float64
	// Hazard is the window freed names and shown prefixes are aged in: one
	// freed within the last window is the last choice, and among older
	// ones the oldest goes first. Default 7 days.
	Hazard time.Duration
	// Remember is how long freed records are kept. Past it a name counts
	// as never used. Default 180 days.
	Remember time.Duration
}

// An Index holds every entry a program knows. It is not safe for
// concurrent use.
type Index struct {
	cfg     Config
	entries map[Ref]*Entry
	ids     []string                  // every entry's id, sorted, repeats kept
	names   map[string]map[string]int // kind → lowercase name → count
	allName []string                  // every entry's lowercase name, sorted, repeats kept

	freedName   map[string]time.Time // kind + "\x00" + name → when last freed
	freedPrefix map[string]time.Time // shown prefix → when last freed
	pruned      time.Time
}

// NewIndex makes an empty index.
func NewIndex(cfg Config) *Index {
	if cfg.Words == nil {
		cfg.Words = Words1
	}
	if cfg.Layout == nil {
		cfg.Layout = QWERTY
	}
	if cfg.Candidates <= 0 {
		cfg.Candidates = 64
	}
	if cfg.Tolerance == 0 {
		cfg.Tolerance = 0.15
	} else if cfg.Tolerance < 0 {
		cfg.Tolerance = 0
	}
	if cfg.PrefixWeight == 0 {
		cfg.PrefixWeight = 0.5
	}
	if cfg.Hazard <= 0 {
		cfg.Hazard = 7 * 24 * time.Hour
	}
	if cfg.Remember <= 0 {
		cfg.Remember = 180 * 24 * time.Hour
	}
	return &Index{
		cfg:     cfg,
		entries: map[Ref]*Entry{},
		names:   map[string]map[string]int{},

		freedName:   map[string]time.Time{},
		freedPrefix: map[string]time.Time{},
	}
}

// Errors the index answers with.
var (
	ErrBadID   = errors.New("mnemo: not an id")
	ErrBadName = errors.New("mnemo: not a name")
	ErrExists  = errors.New("mnemo: already in the index")
	ErrMissing = errors.New("mnemo: not in the index")
	ErrFull    = errors.New("mnemo: no free id found")
)

// ValidName reports whether s can name an entry: 1 to 64 bytes, no space,
// tab, newline or ':', and not shaped like an id.
func ValidName(s string) bool {
	return s != "" && len(s) <= 64 && !strings.ContainsAny(s, " \t\r\n:") && !IDShaped(s)
}

// Len is the number of entries.
func (ix *Index) Len() int { return len(ix.entries) }

// Get is the entry ref names.
func (ix *Index) Get(ref Ref) (Entry, bool) {
	e, ok := ix.entries[ix.ref(ref)]
	if !ok {
		return Entry{}, false
	}
	return *e, true
}

// Entries are every entry, in no order.
func (ix *Index) Entries() []Entry {
	out := make([]Entry, 0, len(ix.entries))
	for _, e := range ix.entries {
		out = append(out, *e)
	}
	return out
}

// DefaultName is the word an id maps to in the index's list.
func (ix *Index) DefaultName(id string) (string, bool) {
	_, part, ok := ParseID(id)
	if !ok {
		return "", false
	}
	return ix.cfg.Words.ForPart(part), true
}

func (ix *Index) ref(r Ref) Ref {
	if r.Machine == "" {
		r.Machine = ix.cfg.Machine
	}
	return r
}

// Add puts an entry the program already has into the index. An empty
// machine is this machine; an empty name is the id's word.
func (ix *Index) Add(e Entry) error {
	kind, part, ok := ParseID(e.ID)
	if !ok {
		return fmt.Errorf("%w: %q", ErrBadID, e.ID)
	}
	if e.Machine == "" {
		e.Machine = ix.cfg.Machine
	}
	if e.Name == "" {
		e.Name = ix.cfg.Words.ForPart(part)
	} else if !ValidName(e.Name) {
		return fmt.Errorf("%w: %q", ErrBadName, e.Name)
	}
	ref := Ref{e.Machine, e.ID}
	if _, ok := ix.entries[ref]; ok {
		return fmt.Errorf("%w: %s:%s", ErrExists, e.Machine, e.ID)
	}
	ix.entries[ref] = &e
	i := sort.SearchStrings(ix.ids, e.ID)
	ix.ids = append(ix.ids, "")
	copy(ix.ids[i+1:], ix.ids[i:])
	ix.ids[i] = e.ID
	ix.countName(kind, e.Name, 1)
	return nil
}

func (ix *Index) countName(kind, name string, d int) {
	name = strings.ToLower(name)
	m := ix.names[kind]
	if m == nil {
		m = map[string]int{}
		ix.names[kind] = m
	}
	if m[name] += d; m[name] == 0 {
		delete(m, name)
	}
	i := sort.SearchStrings(ix.allName, name)
	if d > 0 {
		ix.allName = append(ix.allName, "")
		copy(ix.allName[i+1:], ix.allName[i:])
		ix.allName[i] = name
	} else {
		ix.allName = append(ix.allName[:i], ix.allName[i+1:]...)
	}
}

// namePrefixed reports whether some name starts with p.
func (ix *Index) namePrefixed(p string) bool {
	i := sort.SearchStrings(ix.allName, p)
	return i < len(ix.allName) && strings.HasPrefix(ix.allName[i], p)
}

// Rename gives an entry a new name, which needn't be unique.
func (ix *Index) Rename(ref Ref, name string) error {
	ref = ix.ref(ref)
	e, ok := ix.entries[ref]
	if !ok {
		return fmt.Errorf("%w: %s:%s", ErrMissing, ref.Machine, ref.ID)
	}
	if !ValidName(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}
	kind, _, _ := ParseID(e.ID)
	ix.countName(kind, e.Name, -1)
	e.Name = name
	ix.countName(kind, e.Name, 1)
	return nil
}

// Remove takes an entry out, freeing its id at once. Its name, and the id
// prefix it was shown with, go to the back of [Index.New]'s queue.
func (ix *Index) Remove(ref Ref, now time.Time) error {
	ref = ix.ref(ref)
	e, ok := ix.entries[ref]
	if !ok {
		return fmt.Errorf("%w: %s:%s", ErrMissing, ref.Machine, ref.ID)
	}
	shown, _ := ix.Show(ref)
	kind, _, _ := ParseID(e.ID)
	ix.AddFreed(Freed{Kind: kind, Name: strings.ToLower(e.Name), Prefix: shown.Prefix, At: now})
	ix.countName(kind, e.Name, -1)
	i := sort.SearchStrings(ix.ids, e.ID)
	ix.ids = append(ix.ids[:i], ix.ids[i+1:]...)
	delete(ix.entries, ref)
	return nil
}

// Freed are the records [Index.Remove] has left that are still kept, for a
// program to save and give back with [Index.AddFreed] after a restart.
func (ix *Index) Freed() []Freed {
	var out []Freed
	for k, at := range ix.freedName {
		kind, name, _ := strings.Cut(k, "\x00")
		out = append(out, Freed{Kind: kind, Name: name, At: at})
	}
	for p, at := range ix.freedPrefix {
		out = append(out, Freed{Prefix: p, At: at})
	}
	return out
}

// AddFreed gives back a record [Index.Freed] answered.
func (ix *Index) AddFreed(f Freed) {
	if f.Name != "" {
		k := f.Kind + "\x00" + strings.ToLower(f.Name)
		if f.At.After(ix.freedName[k]) {
			ix.freedName[k] = f.At
		}
	}
	if f.Prefix != "" && f.At.After(ix.freedPrefix[f.Prefix]) {
		ix.freedPrefix[f.Prefix] = f.At
	}
}

func (ix *Index) pruneFreed(now time.Time) {
	if now.Sub(ix.pruned) < ix.cfg.Hazard {
		return
	}
	ix.pruned = now
	for k, at := range ix.freedName {
		if now.Sub(at) >= ix.cfg.Remember {
			delete(ix.freedName, k)
		}
	}
	for k, at := range ix.freedPrefix {
		if now.Sub(at) >= ix.cfg.Remember {
			delete(ix.freedPrefix, k)
		}
	}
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
// in the sorted list shares and that starts no name, at least the kind and
// one character.
func (ix *Index) prefixLen(ids []string, id string, kindLen int) int {
	i := sort.SearchStrings(ids, id)
	l := kindLen + 1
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
	for l < len(id) && ix.namePrefixed(id[:l]) {
		l++
	}
	return l
}

// Show is ref's shortest form that [Index.Resolve], searching its kind,
// reads back as ref alone.
func (ix *Index) Show(ref Ref) (Shown, bool) {
	ref = ix.ref(ref)
	e, ok := ix.entries[ref]
	if !ok {
		return Shown{}, false
	}
	kind, _, _ := ParseID(e.ID)
	name := strings.ToLower(e.Name)
	i := sort.SearchStrings(ix.ids, e.ID)
	dup := i+1 < len(ix.ids) && ix.ids[i+1] == e.ID
	if !dup {
		if ix.names[kind][name] == 1 {
			return Shown{Name: e.Name}, true
		}
		return Shown{Name: e.Name, Prefix: e.ID[:ix.prefixLen(ix.ids, e.ID, len(kind))]}, true
	}
	var ids []string
	names := 0
	for _, o := range ix.entries {
		if o.Machine != e.Machine {
			continue
		}
		ids = append(ids, o.ID)
		if k, _, _ := ParseID(o.ID); k == kind && strings.EqualFold(o.Name, name) {
			names++
		}
	}
	s := Shown{Machine: e.Machine, Name: e.Name}
	if names > 1 {
		sort.Strings(ids)
		s.Prefix = e.ID[:ix.prefixLen(ids, e.ID, len(kind))]
	}
	return s, true
}

// Resolve reads a handle back: a name, a name's prefix, an id, an id's
// prefix (at least its kind and one more character), or a shown form
// ("amber pj"), each optionally after "machine:". Exact matches of a name
// or id win over prefix matches. It answers every entry the input matches,
// among the given kinds or, with none given, every kind; a caller treats
// more than one as ambiguous and refuses it.
func (ix *Index) Resolve(input string, kinds ...string) []Entry {
	input = strings.TrimSpace(input)
	machine := ""
	if i := strings.LastIndexByte(input, ':'); i >= 0 {
		machine, input = input[:i], input[i+1:]
	}
	name, prefix := strings.ToLower(input), ""
	if i := strings.IndexByte(input, ' '); i >= 0 {
		name, prefix = strings.ToLower(input[:i]), strings.ToLower(strings.TrimSpace(input[i+1:]))
	}
	if name == "" {
		return nil
	}
	var exact, near []Entry
	for _, e := range ix.entries {
		if machine != "" && e.Machine != machine {
			continue
		}
		kind, _, _ := ParseID(e.ID)
		if len(kinds) > 0 && !contains(kinds, kind) {
			continue
		}
		en := strings.ToLower(e.Name)
		if prefix != "" {
			if en == name && len(prefix) > len(kind) && strings.HasPrefix(e.ID, prefix) {
				exact = append(exact, *e)
			}
			continue
		}
		switch {
		case en == name || e.ID == name:
			exact = append(exact, *e)
		case strings.HasPrefix(en, name) || len(name) > len(kind) && strings.HasPrefix(e.ID, name):
			near = append(near, *e)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return near
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
