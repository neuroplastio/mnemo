package mnemo

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// An Entry is one resource of a space: its id and its name. The program
// stores both with the resource. Which space it is in is the program's to
// know: an Index holds one space's entries.
type Entry struct {
	ID   string
	Name string
}

// Shown is an entry's shortest unambiguous form: its name, the id prefix
// that tells it apart when the name is shared, and its space's label when
// another space holds the same id. [Format] spells it.
type Shown struct {
	Space  string
	Name   string
	Prefix string
}

// Format spells a shown form: "amber", "amber pj" or "east:amber pj".
// [Index.Resolve] and [Join.Resolve] read each back.
func Format(s Shown) string {
	var b strings.Builder
	if s.Space != "" {
		b.WriteString(s.Space)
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
// avoids handing its handle out again soon: its name or an id prefix it was
// shown with, and when it was removed. A handle seen before then would
// otherwise reach a new resource.
type Freed struct {
	Name   string
	Prefix string
	At     time.Time
}

// Config sets up an [Index]. Zero fields take the defaults.
type Config struct {
	// Words is the word list new ids take their names from. Default [Words1].
	Words *Words
	// Layout scores typing cost. Default [QWERTY].
	Layout *Layout
	// Lead is what a person types before an id's shown prefix, when a
	// program has them type a fixed key or sigil first: the prefix's
	// typing cost is scored as it follows Lead, so after "t", "tf", one
	// finger twice, costs more than "tj". Default none.
	Lead string
	// Candidates is how many random ids [Index.New] draws to choose from.
	// Default 64.
	Candidates int
	// Tolerance is how far above the cheapest shown prefix's typing cost
	// a candidate's may be and still be picked, as a fraction. Default
	// 0.15; negative means 0.
	Tolerance float64
	// Hazard is the window freed names and shown prefixes are aged in: one
	// freed within the last window is the last choice, and among older
	// ones the oldest goes first. Default 7 days.
	Hazard time.Duration
	// Remember is how long freed records are kept. Past it a name counts
	// as never used. Default 180 days.
	Remember time.Duration
}

// An Index is one space: ids are unique in it, and it hands out new ones.
// It holds the space's entries and the records of those it removed. A
// program with one space uses an Index alone; one that also knows other
// spaces, another machine's say, keeps an Index for each and joins them
// ([Join]) to show and resolve across them.
//
// An Index is safe for concurrent use, and its reads run together.
type Index struct {
	cfg Config

	mu      sync.RWMutex      // reads share it; Join locks it before its own
	entries map[string]*Entry // id → entry
	t       tally
	freed   freedSet
	pruned  time.Time
	joins   []*Join // the joins this index is in; each holds a copy
}

// NewIndex makes an empty index. The program then gives it what it
// stored, with [Index.Add] and [Index.AddFreed].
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
	if cfg.Hazard <= 0 {
		cfg.Hazard = 7 * 24 * time.Hour
	}
	if cfg.Remember <= 0 {
		cfg.Remember = 180 * 24 * time.Hour
	}
	return &Index{
		cfg:     cfg,
		entries: map[string]*Entry{},
		t:       newTally(),
		freed:   newFreedSet(),
	}
}

// Errors mnemo answers with, wrapped with the input: test for them with
// [errors.Is].
var (
	ErrBadID    = errors.New("mnemo: not an id")
	ErrBadName  = errors.New("mnemo: not a name")
	ErrBadLabel = errors.New("mnemo: not a space label")
	ErrExists   = errors.New("mnemo: already there")
	ErrMissing  = errors.New("mnemo: not there")
	ErrFull     = errors.New("mnemo: no free id found") // in 64 rounds of candidates
)

// ValidName reports whether s can name an entry: 1 to 64 bytes of UTF-8,
// with no space, control character or ':', and not shaped like an id.
// Names are compared without case.
func ValidName(s string) bool {
	return printable(s) && !IDShaped(s)
}

// ValidLabel reports whether s can label a space in a [Join]: 1 to 64
// bytes of UTF-8, with no space, control character or ':'.
func ValidLabel(s string) bool { return printable(s) }

func printable(s string) bool {
	if s == "" || len(s) > 64 || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == ':' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Len is the number of entries.
func (ix *Index) Len() int {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return len(ix.entries)
}

// Get is the entry with id, and false if the index has none.
func (ix *Index) Get(id string) (Entry, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	e, ok := ix.entries[id]
	if !ok {
		return Entry{}, false
	}
	return *e, true
}

// Entries are every entry, ordered by id.
func (ix *Index) Entries() []Entry {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	out := make([]Entry, 0, len(ix.entries))
	for _, e := range ix.entries {
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// DefaultName is the word an id maps to in the index's list, the name
// [Index.New] gives it and [Index.Add] gives an entry with none. It reports
// false if id is not an id.
func (ix *Index) DefaultName(id string) (string, bool) {
	w := ix.cfg.Words.ForID(id)
	return w, w != ""
}

// Add puts an entry the program already has into the index, from its
// store, say. An empty name is the id's word. It refuses an id that isn't
// one ([ErrBadID]), a name that isn't one ([ErrBadName], see [ValidName])
// and an id the index already has ([ErrExists]).
func (ix *Index) Add(e Entry) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return ix.addLocked(e)
}

func (ix *Index) addLocked(e Entry) error {
	if !ValidID(e.ID) {
		return fmt.Errorf("%w: %q", ErrBadID, e.ID)
	}
	if e.Name == "" {
		e.Name = ix.cfg.Words.ForID(e.ID)
	} else if !ValidName(e.Name) {
		return fmt.Errorf("%w: %q", ErrBadName, e.Name)
	}
	if _, ok := ix.entries[e.ID]; ok {
		return fmt.Errorf("%w: %s", ErrExists, e.ID)
	}
	ix.entries[e.ID] = &e
	ix.t.add(e.ID, e.Name)
	for _, j := range ix.joins {
		j.added(ix, e)
	}
	return nil
}

// Rename gives an entry a new name, which needn't be unique: a person's
// name for a resource. A shared name is shown with an id prefix. It
// refuses an id the index doesn't have ([ErrMissing]) and a name that
// isn't one ([ErrBadName]).
func (ix *Index) Rename(id, name string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	e, ok := ix.entries[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrMissing, id)
	}
	if !ValidName(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}
	old := e.Name
	e.Name = name
	ix.t.countName(old, -1)
	ix.t.countName(name, 1)
	for _, j := range ix.joins {
		j.renamed(ix, id, old, name)
	}
	return nil
}

// Remove takes an entry out, freeing its id at once. Its name, and every id
// prefix it was shown with (alone, and in each join the index is in), go
// to the back of [Index.New]'s queue, as [Freed] records dated now. It
// refuses an id the index doesn't have ([ErrMissing]).
func (ix *Index) Remove(id string, now time.Time) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	e, ok := ix.entries[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrMissing, id)
	}
	prefixes := []string{show(&ix.t, &ix.t, "", *e).Prefix}
	for _, j := range ix.joins {
		prefixes = append(prefixes, j.shownPrefix(ix, *e))
	}
	ix.addFreedLocked(Freed{Name: e.Name, At: now})
	for _, p := range prefixes {
		ix.addFreedLocked(Freed{Prefix: p, At: now})
	}
	delete(ix.entries, id)
	ix.t.remove(e.ID, e.Name)
	for _, j := range ix.joins {
		j.removed(ix, *e)
	}
	return nil
}

// Freed are the records [Index.Remove] has left, for a program to save and
// give back with [Index.AddFreed] after a restart. Each record holds a name
// or a prefix, not both: names first, then prefixes, each in order. Records
// older than [Config.Remember] are dropped the next time the index hands
// out an id.
func (ix *Index) Freed() []Freed {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	out := make([]Freed, 0, len(ix.freed.name)+len(ix.freed.prefix))
	for name, at := range ix.freed.name {
		out = append(out, Freed{Name: name, At: at})
	}
	for p, at := range ix.freed.prefix {
		out = append(out, Freed{Prefix: p, At: at})
	}
	slices.SortFunc(out, func(a, b Freed) int {
		return cmp.Or(
			strings.Compare(a.Prefix, b.Prefix), // names, with no prefix, first
			strings.Compare(a.Name, b.Name),
		)
	})
	return out
}

// AddFreed gives back a record [Index.Freed] answered, or one the program
// made itself. A record may hold a name, a prefix or both; where the index
// already holds the same name or prefix, the later time is kept.
func (ix *Index) AddFreed(f Freed) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.addFreedLocked(f)
}

func (ix *Index) addFreedLocked(f Freed) {
	if f.Name != "" {
		k := strings.ToLower(f.Name)
		if f.At.After(ix.freed.name[k]) {
			ix.freed.name[k] = f.At
			for _, j := range ix.joins {
				j.freedName(ix, k, f.At, true)
			}
		}
	}
	if f.Prefix != "" && f.At.After(ix.freed.prefix[f.Prefix]) {
		ix.freed.prefix[f.Prefix] = f.At
		for _, j := range ix.joins {
			j.freedPrefix(ix, f.Prefix, f.At, true)
		}
	}
}

func (ix *Index) pruneLocked(now time.Time) {
	if now.Sub(ix.pruned) < ix.cfg.Hazard {
		return
	}
	ix.pruned = now
	for k, at := range ix.freed.name {
		if now.Sub(at) >= ix.cfg.Remember {
			delete(ix.freed.name, k)
			for _, j := range ix.joins {
				j.freedName(ix, k, at, false)
			}
		}
	}
	for k, at := range ix.freed.prefix {
		if now.Sub(at) >= ix.cfg.Remember {
			delete(ix.freed.prefix, k)
			for _, j := range ix.joins {
				j.freedPrefix(ix, k, at, false)
			}
		}
	}
}

// Show is the shortest form of the entry with id that [Index.Resolve]
// reads back as that entry alone, among this index's entries:
//   - the name alone, when no other entry has it: "amber";
//   - the name and the shortest prefix of the id that no other id shares
//     and that starts no name, so that the prefix alone also reads back:
//     "amber k".
//
// It reports false when the index has no such id. Across several spaces,
// [Join.Show] answers instead.
func (ix *Index) Show(id string) (Shown, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	e, ok := ix.entries[id]
	if !ok {
		return Shown{}, false
	}
	return show(&ix.t, &ix.t, "", *e), true
}

// Resolve reads a handle back: a name, a name's prefix, an id, an id's
// prefix, or a shown form ("amber jk"). Case doesn't matter. An exact name
// or id wins over a prefix, so "deck" reaches the entry named deck even
// when an id starts with "deck". An input with a space label ("east:amber")
// matches nothing here: [Join.Resolve] reads those.
//
// It answers every entry the input matches, ordered by id, and nil when
// nothing matches. A caller treats more than one as ambiguous and refuses
// it, never picks one: [Index.Show] of each tells the person what to type
// instead.
func (ix *Index) Resolve(input string) []Entry {
	q, ok := parseQuery(input)
	if !ok || q.label != "" {
		return nil
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	var exact, near []Entry
	for _, e := range ix.entries {
		switch x, n := q.match(*e); {
		case x:
			exact = append(exact, *e)
		case n:
			near = append(near, *e)
		}
	}
	if len(exact) > 0 {
		near = exact
	}
	slices.SortFunc(near, func(a, b Entry) int { return strings.Compare(a.ID, b.ID) })
	return near
}

// New hands out a new id in this space, with its word as its name, and
// adds it to the index. It ranks candidates against this index alone: a
// program that shows several spaces together hands out ids with
// [Join.New], so that the new word is unused across all of them. The
// generator's ranks are on [Join.New].
//
// New draws from r for the length of the call, and a [rand.Rand] is not
// safe for concurrent use: give each goroutine its own, or guard a shared
// one.
func (ix *Index) New(now time.Time, r *rand.Rand) (Entry, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.pruneLocked(now)
	var shared []string
	for _, e := range ix.entries {
		if ix.t.names[strings.ToLower(e.Name)] > 1 {
			shared = append(shared, show(&ix.t, &ix.t, "", *e).Prefix)
		}
	}
	e, err := mint(&ix.cfg, field{t: &ix.t, shared: shared, freed: []*freedSet{&ix.freed}}, now, r)
	if err != nil {
		return Entry{}, err
	}
	return e, ix.addLocked(e)
}
