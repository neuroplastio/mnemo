package mnemo

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

type candidate struct {
	id, word    string
	usedInKind  bool
	usedAnyKind bool
	freedAge    int
	disturbs    int
	prefixLen   int
	cost        float64
}

// New hands out a new id of kind on this machine, with its word as its
// name, and adds it to the index.
//
// It draws Candidates random ids that are not in the index and ranks
// them:
//  1. no name or shown prefix freed within the last hazard window, so a
//     stale handle reaches nothing rather than a new resource;
//  2. a word nobody of the kind uses;
//  3. the word and prefix freed longest ago, counted in hazard windows;
//  4. no existing shown form made longer;
//  5. a word no other kind uses;
//  6. the shortest own prefix;
//  7. a typing cost within Tolerance of the cheapest.
//
// It picks uniformly among what is left, so two machines with the same
// index still draw different ids.
func (ix *Index) New(kind string, now time.Time, r *rand.Rand) (Entry, error) {
	if !ValidKind(kind) {
		return Entry{}, fmt.Errorf("%w: kind %q", ErrBadID, kind)
	}
	ix.pruneFreed(now)
	shared := ix.sharedPrefixes()
	var cands []candidate
	for round := 0; round < 64 && len(cands) == 0; round++ {
		for range ix.cfg.Candidates {
			part := encodePart(r.Uint32() & (1<<(5*PartLen) - 1))
			if !validPart(part) {
				continue
			}
			id := kind + part
			if ix.hasID(id) {
				continue
			}
			cands = append(cands, ix.score(kind, id, part, shared, now))
		}
	}
	if len(cands) == 0 {
		return Entry{}, ErrFull
	}
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.freedAge == 0) })
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.usedInKind) })
	cands = keepMin(cands, func(c candidate) float64 { return -float64(c.freedAge) })
	cands = keepMin(cands, func(c candidate) float64 { return float64(c.disturbs) })
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.usedAnyKind) })
	cands = keepMin(cands, func(c candidate) float64 { return float64(c.prefixLen) })
	best := cands[0].cost
	for _, c := range cands {
		best = min(best, c.cost)
	}
	keep := cands[:0]
	for _, c := range cands {
		if c.cost <= best*(1+ix.cfg.Tolerance) {
			keep = append(keep, c)
		}
	}
	c := keep[r.IntN(len(keep))]
	e := Entry{Machine: ix.cfg.Machine, ID: c.id, Name: c.word}
	if err := ix.Add(e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

func (ix *Index) hasID(id string) bool {
	i := sort.SearchStrings(ix.ids, id)
	return i < len(ix.ids) && ix.ids[i] == id
}

// sharedPrefixes are the id prefixes shown today, for entries whose name
// is shared: a new id under one of them makes that shown form longer.
func (ix *Index) sharedPrefixes() []string {
	var out []string
	for ref, e := range ix.entries {
		kind, _, _ := ParseID(e.ID)
		if ix.names[kind][strings.ToLower(e.Name)] > 1 {
			if s, _ := ix.Show(ref); s.Prefix != "" {
				out = append(out, s.Prefix)
			}
		}
	}
	return out
}

func (ix *Index) score(kind, id, part string, shared []string, now time.Time) candidate {
	word := ix.cfg.Words.ForPart(part)
	c := candidate{
		id:          id,
		word:        word,
		usedInKind:  ix.names[kind][word] > 0,
		usedAnyKind: ix.namePrefixedExactly(word),
	}
	for _, p := range shared {
		if strings.HasPrefix(id, p) {
			c.disturbs++
		}
	}
	c.freedAge = ix.windows(ix.cfg.Remember)
	if at, ok := ix.freedName[kind+"\x00"+word]; ok {
		c.freedAge = min(c.freedAge, ix.windows(now.Sub(at)))
	}
	for l := len(kind) + 1; l <= len(id); l++ {
		if at, ok := ix.freedPrefix[id[:l]]; ok {
			c.freedAge = min(c.freedAge, ix.windows(now.Sub(at)))
		}
	}
	c.prefixLen = ix.prefixLen(ix.ids, id, len(kind))
	c.cost = ix.cfg.Layout.Cost(word) + ix.cfg.PrefixWeight*ix.cfg.Layout.Cost(id[:c.prefixLen])
	return c
}

func (ix *Index) windows(d time.Duration) int { return int(d / ix.cfg.Hazard) }

func (ix *Index) namePrefixedExactly(name string) bool {
	i := sort.SearchStrings(ix.allName, name)
	return i < len(ix.allName) && ix.allName[i] == name
}

func keepMin(cs []candidate, f func(candidate) float64) []candidate {
	best := f(cs[0])
	for _, c := range cs[1:] {
		best = min(best, f(c))
	}
	out := cs[:0]
	for _, c := range cs {
		if f(c) == best {
			out = append(out, c)
		}
	}
	return out
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
