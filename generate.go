package mnemo

import (
	"math/rand/v2"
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

// A field is what a new id is ranked against: the tally of every id and
// name it must keep apart from, the shown prefixes of shared names, and
// every freed record that counts.
type field struct {
	t      *tally
	shared []string
	freed  []*freedSet
}

// mint picks a new id under cfg against f; [Join.New] lists the ranks.
func mint(cfg *Config, f field, now time.Time, r *rand.Rand) (Entry, error) {
	var cands []candidate
	for round := 0; round < 64 && len(cands) == 0; round++ {
		for range cfg.Candidates {
			id := encodeID(r.Uint32() & (1<<(5*IDLen) - 1))
			if !ValidID(id) || f.t.idCount(id) > 0 {
				continue
			}
			cands = append(cands, score(cfg, f, id, now))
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
		if c.cost <= best*(1+cfg.Tolerance) {
			keep = append(keep, c)
		}
	}
	c := keep[r.IntN(len(keep))]
	return Entry{ID: c.id, Name: c.word}, nil
}

func score(cfg *Config, f field, id string, now time.Time) candidate {
	word := cfg.Words.ForID(id)
	c := candidate{id: id, word: word, used: f.t.names[word] > 0}
	list := cfg.Words.list
	for _, n := range cfg.Words.neighbours(word) {
		if f.t.names[list[n]] > 0 {
			c.nearLive = true
			break
		}
	}
	for _, p := range f.shared {
		if strings.HasPrefix(id, p) {
			c.disturbs++
		}
	}
	// Ages are counted in hazard windows, and one older than Remember
	// counts as never freed, pruned or not.
	never := windows(cfg, cfg.Remember)
	age := func(at time.Time) int { return min(never, windows(cfg, now.Sub(at))) }
	c.nameAge, c.prefixAge = never, never
	for _, fr := range f.freed {
		if at, ok := fr.name[word]; ok {
			c.nameAge = min(c.nameAge, age(at))
		}
		for l := 1; l <= len(id); l++ {
			if at, ok := fr.prefix[id[:l]]; ok {
				c.prefixAge = min(c.prefixAge, age(at))
			}
		}
	}
	c.prefixLen = f.t.prefixLen(f.t.ids, id)
	c.cost = cfg.Layout.Cost(cfg.Lead+id[:c.prefixLen]) - cfg.Layout.Cost(cfg.Lead)
	return c
}

func windows(cfg *Config, d time.Duration) int { return max(0, int(d/cfg.Hazard)) }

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
