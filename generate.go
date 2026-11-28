package mnemo

import (
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

type candidate struct {
	id, word  string
	used      bool
	nearLive  bool
	nameAge   int
	prefixAge int
	disturbs  int
	prefixLen int
	cost      float64
}

// New hands out a new id on this machine, with its word as its name, and
// adds it to the index.
//
// It draws Candidates random ids that are not in the index and ranks
// them:
//  1. a word not freed within the last hazard window, so a stale handle
//     ("amber", or "amber k") reaches nothing rather than a new resource;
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
// type, and ranking it would make machines out of touch pick the same
// few words.
//
// It picks uniformly among what is left, so two machines with the same
// index still draw different ids.
func (ix *Index) New(now time.Time, r *rand.Rand) (Entry, error) {
	ix.pruneFreed(now)
	shared := ix.sharedPrefixes()
	var cands []candidate
	for round := 0; round < 64 && len(cands) == 0; round++ {
		for range ix.cfg.Candidates {
			id := encodeID(r.Uint32() & (1<<(5*IDLen) - 1))
			if !ValidID(id) || ix.hasID(id) {
				continue
			}
			cands = append(cands, ix.score(id, shared, now))
		}
	}
	if len(cands) == 0 {
		return Entry{}, ErrFull
	}
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.nameAge == 0) })
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.used) })
	cands = keepMin(cands, func(c candidate) float64 { return b2f(c.nearLive) })
	cands = keepMin(cands, func(c candidate) float64 { return -float64(c.nameAge) })
	cands = keepMin(cands, func(c candidate) float64 { return float64(c.disturbs) })
	cands = keepMin(cands, func(c candidate) float64 { return -float64(c.prefixAge) })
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
		if ix.names[strings.ToLower(e.Name)] > 1 {
			if s, _ := ix.Show(ref); s.Prefix != "" {
				out = append(out, s.Prefix)
			}
		}
	}
	return out
}

func (ix *Index) score(id string, shared []string, now time.Time) candidate {
	word := ix.cfg.Words.ForID(id)
	c := candidate{id: id, word: word, used: ix.names[word] > 0}
	for _, n := range ix.cfg.Words.neighbours(word) {
		if ix.names[n] > 0 {
			c.nearLive = true
			break
		}
	}
	for _, p := range shared {
		if strings.HasPrefix(id, p) {
			c.disturbs++
		}
	}
	never := ix.windows(ix.cfg.Remember)
	c.nameAge, c.prefixAge = never, never
	if at, ok := ix.freedName[word]; ok {
		c.nameAge = ix.windows(now.Sub(at))
	}
	for l := 1; l <= len(id); l++ {
		if at, ok := ix.freedPrefix[id[:l]]; ok {
			c.prefixAge = min(c.prefixAge, ix.windows(now.Sub(at)))
		}
	}
	c.prefixLen = ix.prefixLen(ix.ids, id)
	c.cost = ix.cfg.Layout.Cost(ix.cfg.Lead+id[:c.prefixLen]) - ix.cfg.Layout.Cost(ix.cfg.Lead)
	return c
}

func (ix *Index) windows(d time.Duration) int { return int(d / ix.cfg.Hazard) }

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
