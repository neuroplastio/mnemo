package mnemo

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

// A Join shows and resolves several spaces together, each an [Index] under
// a label the program picks: its own space, and one for each other machine
// it knows of, say. An entry is shown in the shortest form that tells it
// from every entry of every space, and only an id two spaces both hold
// brings the label in front ("east:amber").
//
// Spaces join and leave at any time ([Join.Add], [Join.Remove]), from any
// goroutine. The Join keeps its own tally of every space's ids and names,
// merging a space in when it joins and taking it out when it leaves, and
// each member index tells it of every change as it happens. Nothing is
// rebuilt. A Join is safe for concurrent use.
//
// The same Index may be in several joins, under any labels.
type Join struct {
	mu      sync.RWMutex
	members map[string]*member // label → member
	byIndex map[*Index]*member
	t       tally // every member's entries together
}

// A member is a Join's copy of one space, kept in step by its index.
type member struct {
	label   string
	ix      *Index
	entries map[string]Entry // id → entry
	t       tally
	freed   freedSet
}

// A Match is an entry [Join.Resolve] found, and the label of its space.
type Match struct {
	Space string
	Entry Entry
}

// NewJoin makes a join with no spaces.
func NewJoin() *Join {
	return &Join{members: map[string]*member{}, byIndex: map[*Index]*member{}, t: newTally()}
}

// Add brings an index into the join as the space label. It refuses a label
// that isn't one ([ErrBadLabel], see [ValidLabel]), and a label or an
// index already in the join ([ErrExists]).
func (j *Join) Add(label string, ix *Index) error {
	if !ValidLabel(label) {
		return fmt.Errorf("%w: %q", ErrBadLabel, label)
	}
	// Locks go index first, then join, everywhere.
	ix.mu.Lock()
	defer ix.mu.Unlock()
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, ok := j.members[label]; ok {
		return fmt.Errorf("%w: space %s", ErrExists, label)
	}
	if m, ok := j.byIndex[ix]; ok {
		return fmt.Errorf("%w: the index is space %s", ErrExists, m.label)
	}
	m := &member{
		label:   label,
		ix:      ix,
		entries: make(map[string]Entry, len(ix.entries)),
		t:       ix.t.clone(),
		freed:   ix.freed.clone(),
	}
	for id, e := range ix.entries {
		m.entries[id] = *e
	}
	j.members[label] = m
	j.byIndex[ix] = m
	j.t.merge(&m.t)
	ix.joins = append(ix.joins, j)
	return nil
}

// Remove takes the space label out of the join. Its index carries on alone.
// It refuses a label the join doesn't have ([ErrMissing]).
func (j *Join) Remove(label string) error {
	for {
		j.mu.RLock()
		m, ok := j.members[label]
		j.mu.RUnlock()
		if !ok {
			return fmt.Errorf("%w: space %s", ErrMissing, label)
		}
		ix := m.ix
		ix.mu.Lock()
		j.mu.Lock()
		if j.members[label] != m {
			// It left, or left and came back, while the locks were
			// taken: look again.
			j.mu.Unlock()
			ix.mu.Unlock()
			continue
		}
		delete(j.members, label)
		delete(j.byIndex, ix)
		j.t.unmerge(&m.t)
		ix.joins = slices.DeleteFunc(ix.joins, func(o *Join) bool { return o == j })
		j.mu.Unlock()
		ix.mu.Unlock()
		return nil
	}
}

// Labels are the spaces' labels, in order.
func (j *Join) Labels() []string {
	j.mu.RLock()
	defer j.mu.RUnlock()
	out := make([]string, 0, len(j.members))
	for l := range j.members {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

// Get is the entry with id in the space label, and false if there is none.
func (j *Join) Get(label, id string) (Entry, bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	if m, ok := j.members[label]; ok {
		e, ok := m.entries[id]
		return e, ok
	}
	return Entry{}, false
}

// Entries are every space's entries, ordered by id and then label.
func (j *Join) Entries() []Match {
	j.mu.RLock()
	defer j.mu.RUnlock()
	out := make([]Match, 0, len(j.t.ids))
	for _, m := range j.members {
		for _, e := range m.entries {
			out = append(out, Match{m.label, e})
		}
	}
	sortMatches(out)
	return out
}

func sortMatches(ms []Match) {
	slices.SortFunc(ms, func(a, b Match) int {
		return cmp.Or(strings.Compare(a.Entry.ID, b.Entry.ID), strings.Compare(a.Space, b.Space))
	})
}

// Show is the shortest form of the entry with id in the space label that
// [Join.Resolve] reads back as that entry alone, in this order:
//   - the name alone, when no other entry of any space has it: "amber";
//   - the name and the shortest prefix of the id that no other id shares
//     and that starts no name, so that the prefix alone also reads back:
//     "amber k";
//   - the label in front, when another space holds the same id and the
//     name doesn't tell them apart: "east:amber", or "east:amber k" when
//     the name is shared within east too.
//
// It reports false when the space or the id isn't there.
func (j *Join) Show(label, id string) (Shown, bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	m, ok := j.members[label]
	if !ok {
		return Shown{}, false
	}
	e, ok := m.entries[id]
	if !ok {
		return Shown{}, false
	}
	return show(&j.t, &m.t, label, e), true
}

// Resolve reads a handle back across every space: a name, a name's prefix,
// an id, an id's prefix, or a shown form ("amber jk"), each optionally
// after "label:", which reads only that space. Case doesn't matter. An
// exact name or id wins over a prefix.
//
// It answers every entry the input matches, ordered by id and then label,
// and nil when nothing matches. A caller treats more than one as
// ambiguous and refuses it, never picks one: [Join.Show] of each tells the
// person what to type instead.
func (j *Join) Resolve(input string) []Match {
	q, ok := parseQuery(input)
	if !ok {
		return nil
	}
	j.mu.RLock()
	defer j.mu.RUnlock()
	var exact, near []Match
	for _, m := range j.members {
		if q.label != "" && m.label != q.label {
			continue
		}
		for _, e := range m.entries {
			switch x, n := q.match(e); {
			case x:
				exact = append(exact, Match{m.label, e})
			case n:
				near = append(near, Match{m.label, e})
			}
		}
	}
	if len(exact) > 0 {
		near = exact
	}
	sortMatches(near)
	return near
}

// New hands out a new id in the space label, with its word as its name,
// and adds it to that space's index. It ranks candidates against every
// space of the join, so the new id is in none of them and its word is
// unused and unlike every live word across them all, but under the
// space's own [Config].
//
// It draws Candidates random ids that no space holds and ranks them:
//  1. a word not freed within the last hazard window in any space, so a
//     stale handle ("amber", or "amber k") reaches nothing rather than a
//     new resource;
//  2. a word nobody uses;
//  3. a word no live word could be taken for: none shares its first three
//     letters or is within 2 edits;
//  4. the word freed longest ago, counted in hazard windows;
//  5. no existing shown form made longer;
//  6. no prefix of the id shown alone by a resource freed within the
//     window, then the one freed longest ago;
//  7. the shortest own prefix;
//  8. a shown prefix whose typing cost, typed after Lead, is within
//     Tolerance of the cheapest.
//
// A freed prefix ranks below the word: a one-character prefix covers a
// thirty-second of all ids, and under churn freed ones would crowd out
// the choice of word.
//
// The word's own typing cost is not ranked: the list is already easy to
// type, and ranking it would make programs out of touch pick the same
// few words.
//
// It picks uniformly among what is left, so two programs with the same
// spaces still draw different ids. It refuses a label the join doesn't
// have ([ErrMissing]).
//
// Like [Index.New], it draws from r for the length of the call: give each
// goroutine its own source, or guard a shared one.
func (j *Join) New(label string, now time.Time, r *rand.Rand) (Entry, error) {
	j.mu.RLock()
	m, ok := j.members[label]
	j.mu.RUnlock()
	if !ok {
		return Entry{}, fmt.Errorf("%w: space %s", ErrMissing, label)
	}
	ix := m.ix
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.pruneLocked(now)
	j.mu.RLock()
	if j.members[label] != m {
		j.mu.RUnlock()
		return Entry{}, fmt.Errorf("%w: space %s", ErrMissing, label)
	}
	f := field{t: &j.t}
	for _, o := range j.members {
		f.freed = append(f.freed, &o.freed)
		for _, e := range o.entries {
			if j.t.names[strings.ToLower(e.Name)] > 1 {
				if s := show(&j.t, &o.t, o.label, e); s.Prefix != "" {
					f.shared = append(f.shared, s.Prefix)
				}
			}
		}
	}
	e, err := mint(&ix.cfg, f, now, r)
	j.mu.RUnlock()
	if err != nil {
		return Entry{}, err
	}
	// ix.mu is still held, so the space can't have changed or left.
	return e, ix.addLocked(e)
}

// The index tells its joins of each change, holding its own lock.

func (j *Join) added(ix *Index, e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := j.byIndex[ix]
	m.entries[e.ID] = e
	m.t.add(e.ID, e.Name)
	j.t.add(e.ID, e.Name)
}

func (j *Join) removed(ix *Index, e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := j.byIndex[ix]
	delete(m.entries, e.ID)
	m.t.remove(e.ID, e.Name)
	j.t.remove(e.ID, e.Name)
}

func (j *Join) renamed(ix *Index, id, old, name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := j.byIndex[ix]
	m.entries[id] = Entry{ID: id, Name: name}
	m.t.countName(old, -1)
	m.t.countName(name, 1)
	j.t.countName(old, -1)
	j.t.countName(name, 1)
}

func (j *Join) freedName(ix *Index, name string, at time.Time, set bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	setFreed(j.byIndex[ix].freed.name, name, at, set)
}

func (j *Join) freedPrefix(ix *Index, prefix string, at time.Time, set bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	setFreed(j.byIndex[ix].freed.prefix, prefix, at, set)
}

func setFreed(m map[string]time.Time, k string, at time.Time, set bool) {
	if set {
		m[k] = at
	} else {
		delete(m, k)
	}
}

// shownPrefix is the id prefix e is shown with in the join, if any.
func (j *Join) shownPrefix(ix *Index, e Entry) string {
	j.mu.RLock()
	defer j.mu.RUnlock()
	m := j.byIndex[ix]
	return show(&j.t, &m.t, m.label, e).Prefix
}
