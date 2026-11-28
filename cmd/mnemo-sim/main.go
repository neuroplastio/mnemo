// mnemo-sim replays workloads through mnemo and reports the spec's
// metrics for each scheme.
//
//	mnemo-sim -scenario all
//
// Schemes:
//   - mnemo: the generator as configured by default.
//   - unsteered: one random candidate per id, the word it maps to, and no
//     ranking (what plain random ids with derived words would give).
//   - idonly: random ids shown as their shortest unique prefix, no words.
//   - counter: today's numbered ids, p-1, p-2, ….
//
// Workload: Poisson arrivals at -rate per machine per day, exponential
// lifetimes with mean -live/-rate days, so about -live entries are alive
// on each machine. With -machines above 1, machines work alone until
// -join, then learn each other's entries and stay in touch. Metrics are
// measured from machine 0's view, once a day.
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"neuroplast.io/mnemo"
)

type scenario struct {
	name     string
	live     float64
	rate     float64
	machines int
	join     int
	days     int
}

var scenarios = []scenario{
	{"one machine, 20 alive", 20, 25, 1, 0, 120},
	{"one machine, 200 alive", 200, 200, 1, 0, 60},
	{"one machine, 1000 alive", 1000, 1000, 1, 0, 30},
	{"3 machines x 20, join day 30", 20, 25, 3, 30, 90},
	{"5 machines x 100, join day 20", 100, 100, 5, 20, 60},
}

func main() {
	which := flag.String("scenario", "all", "a scenario number from 1, or all")
	seed := flag.Uint64("seed", 1, "random seed")
	twin := flag.Bool("twin", true, "run the twin test (M5)")
	flag.Parse()
	var run []scenario
	if *which == "all" {
		run = scenarios
	} else {
		n, err := strconv.Atoi(*which)
		if err != nil || n < 1 || n > len(scenarios) {
			fmt.Fprintln(os.Stderr, "mnemo-sim: no scenario", *which)
			os.Exit(2)
		}
		run = scenarios[n-1 : n]
	}
	for _, sc := range run {
		fmt.Printf("## %s (%d days, %.0f created a day per machine)\n\n", sc.name, sc.days, sc.rate)
		fmt.Println("| scheme | M1 shown chars, median / p95 | M1 word alone | M2 changed in life | M3 misdirected 1d / 7d / 30d | M4 refused 1d / 7d / 30d | M5 full-id clashes | M6 typed keys / cost, median |")
		fmt.Println("|---|---|---|---|---|---|---|---|")
		for _, scheme := range []string{"mnemo", "unsteered", "idonly", "counter"} {
			res := simulate(sc, scheme, *seed)
			fmt.Println(res.row(scheme))
		}
		fmt.Println()
	}
	if *twin {
		twinTest(*seed)
	}
}

type live struct {
	machine int
	id      string
	born    time.Time
	dies    time.Time
	counter int
}

type check struct {
	form   string
	kind   string
	id     string
	due    time.Time
	window int
}

type result struct {
	shown     []int
	alone     int
	total     int
	changed   int
	ended     int
	checks    [3][3]int // window × {misdirected, refused, all}
	clashes   int
	keys      []int
	costs     []float64
	countLast int
}

var windows = []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour}

const day = 24 * time.Hour

func simulate(sc scenario, scheme string, seed uint64) result {
	r := rand.New(rand.NewPCG(seed, uint64(len(scheme))))
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cfg := func(m int) mnemo.Config {
		c := mnemo.Config{Machine: "m" + strconv.Itoa(m)}
		if scheme == "unsteered" || scheme == "idonly" {
			c.Candidates = 1
		}
		return c
	}
	ix := make([]*mnemo.Index, sc.machines)
	for m := range ix {
		ix[m] = mnemo.NewIndex(cfg(m))
	}
	joined := sc.machines == 1
	var alive []*live
	lastShown := map[string]string{}
	changedOnce := map[string]bool{}
	var res result
	var pending []check
	counter := 0
	meanLife := sc.live / sc.rate * float64(day)

	key := func(l *live) string { return strconv.Itoa(l.machine) + ":" + l.id }
	shownOf := func(l *live) (string, string) {
		if scheme == "counter" {
			return "p-" + strconv.Itoa(l.counter), ""
		}
		ref := mnemo.Ref{Machine: "m" + strconv.Itoa(l.machine), ID: l.id}
		s, ok := ix[0].Show(ref)
		if !ok {
			return "", ""
		}
		if scheme == "idonly" {
			return idPrefix(ix[0], l), s.Machine
		}
		return mnemo.Format(s), s.Machine
	}
	visible := func(l *live) bool { return l.machine == 0 || joined }

	t := start
	end := start.Add(time.Duration(sc.days) * day)
	nextDay := start.Add(day)
	for t.Before(end) {
		dt := time.Duration(r.ExpFloat64() / (sc.rate * float64(sc.machines)) * float64(day))
		t = t.Add(dt)
		for len(alive) > 0 {
			if alive[0].dies.After(t) {
				break
			}
			l := alive[0]
			alive = alive[1:]
			for m := range ix {
				if m == l.machine || joined {
					_ = ix[m].Remove(mnemo.Ref{Machine: "m" + strconv.Itoa(l.machine), ID: l.id}, l.dies)
				}
			}
			if visible(l) {
				res.ended++
				if changedOnce[key(l)] {
					res.changed++
				}
			}
		}
		for !nextDay.After(t) {
			if !joined && sc.join > 0 && nextDay.Sub(start) >= time.Duration(sc.join)*day {
				joined = true
				for m := range ix {
					for _, l := range alive {
						if l.machine != m {
							got, _ := ix[l.machine].Get(mnemo.Ref{Machine: "m" + strconv.Itoa(l.machine), ID: l.id})
							if err := ix[m].Add(got); err != nil {
								panic(err)
							}
						}
					}
				}
			}
			snapshot(&res, ix[0], alive, visible, shownOf, scheme, &pending, nextDay, lastShown, changedOnce, key)
			nextDay = nextDay.Add(day)
		}
		m := r.IntN(sc.machines)
		counter++
		l := &live{machine: m, born: t, dies: t.Add(time.Duration(r.ExpFloat64() * meanLife)), counter: counter}
		e, err := ix[m].New("p", t, r)
		if err != nil {
			panic(err)
		}
		l.id = e.ID
		if joined {
			for o := range ix {
				if o != m {
					if err := ix[o].Add(e); err != nil {
						panic(err)
					}
				}
			}
		}
		i := sort.Search(len(alive), func(i int) bool { return alive[i].dies.After(l.dies) })
		alive = append(alive, nil)
		copy(alive[i+1:], alive[i:])
		alive[i] = l
	}
	for _, l := range alive {
		if visible(l) {
			res.ended++
			if changedOnce[key(l)] {
				res.changed++
			}
		}
	}
	return res
}

func snapshot(res *result, ix *mnemo.Index, alive []*live, visible func(*live) bool,
	shownOf func(*live) (string, string), scheme string, pending *[]check, now time.Time,
	lastShown map[string]string, changedOnce map[string]bool, key func(*live) string) {
	keep := (*pending)[:0]
	for _, c := range *pending {
		if c.due.After(now) {
			keep = append(keep, c)
			continue
		}
		var got []mnemo.Entry
		if scheme == "counter" {
			for _, l := range alive {
				if "p-"+strconv.Itoa(l.counter) == c.form {
					got = append(got, mnemo.Entry{ID: l.id})
				}
			}
		} else {
			got = ix.Resolve(c.form, c.kind)
		}
		res.checks[c.window][2]++
		switch {
		case len(got) > 1:
			res.checks[c.window][1]++
		case len(got) == 1 && got[0].ID != c.id:
			res.checks[c.window][0]++
		}
	}
	*pending = keep
	ids := map[string]int{}
	for _, l := range alive {
		if visible(l) {
			ids[l.id]++
		}
	}
	for _, n := range ids {
		if n > 1 {
			res.clashes += n - 1
		}
	}
	stride := max(1, len(alive)/40)
	for i, l := range alive {
		if !visible(l) {
			continue
		}
		form, _ := shownOf(l)
		if form == "" {
			continue
		}
		k := key(l)
		if prev, ok := lastShown[k]; ok && prev != form {
			changedOnce[k] = true
		}
		lastShown[k] = form
		res.shown = append(res.shown, len(form))
		res.total++
		if scheme != "idonly" && scheme != "counter" && !strings.ContainsAny(form, " :") {
			res.alone++
		}
		keys, cost := typed(ix, l, form, scheme)
		res.keys = append(res.keys, keys)
		res.costs = append(res.costs, cost)
		if i%stride == 0 {
			for w, d := range windows {
				*pending = append(*pending, check{form: form, kind: "p", id: l.id, due: now.Add(d), window: w})
			}
		}
	}
}

// typed is the shortest input a person can type that reaches l alone: a
// prefix of its name, or the id prefix shown.
func typed(ix *mnemo.Index, l *live, form, scheme string) (int, float64) {
	if scheme == "counter" || scheme == "idonly" {
		return len(form), mnemo.QWERTY.Cost(form)
	}
	got, _ := ix.Get(mnemo.Ref{Machine: "m" + strconv.Itoa(l.machine), ID: l.id})
	best, bestCost := len(form), math.Inf(1)
	for n := 1; n <= len(got.Name); n++ {
		in := got.Name[:n]
		if r := ix.Resolve(in, "p"); len(r) == 1 && r[0].ID == l.id {
			best, bestCost = n, mnemo.QWERTY.Cost(in)
			break
		}
	}
	if s, _ := ix.Show(mnemo.Ref{Machine: got.Machine, ID: got.ID}); s.Prefix != "" && s.Machine == "" {
		if c := mnemo.QWERTY.Cost(s.Prefix); math.IsInf(bestCost, 1) || c < bestCost {
			best, bestCost = len(s.Prefix), c
		}
	}
	if math.IsInf(bestCost, 1) {
		bestCost = mnemo.QWERTY.Cost(form)
	}
	return best, bestCost
}

// idPrefix is l's shortest id prefix that no other live id shares.
func idPrefix(ix *mnemo.Index, l *live) string {
	for n := 2; n <= len(l.id); n++ {
		hits := 0
		for _, e := range ix.Entries() {
			if strings.HasPrefix(e.ID, l.id[:n]) {
				hits++
			}
		}
		if hits == 1 {
			return l.id[:n]
		}
	}
	return l.id
}

func (res result) row(scheme string) string {
	pct := func(a, b int) string {
		if b == 0 {
			return "–"
		}
		return fmt.Sprintf("%.2g%%", 100*float64(a)/float64(b))
	}
	alone := "–"
	if scheme == "mnemo" || scheme == "unsteered" {
		alone = pct(res.alone, res.total)
	}
	var m3, m4 []string
	for w := range windows {
		m3 = append(m3, pct(res.checks[w][0], res.checks[w][2]))
		m4 = append(m4, pct(res.checks[w][1], res.checks[w][2]))
	}
	return fmt.Sprintf("| %s | %d / %d | %s | %s | %s | %s | %d | %d / %.1f |",
		scheme, quantile(res.shown, 0.5), quantile(res.shown, 0.95), alone,
		pct(res.changed, res.ended), strings.Join(m3, " / "), strings.Join(m4, " / "),
		res.clashes, quantile(res.keys, 0.5), quantileF(res.costs, 0.5))
}

func quantile(v []int, q float64) int {
	if len(v) == 0 {
		return 0
	}
	s := append([]int(nil), v...)
	sort.Ints(s)
	return s[int(q*float64(len(s)-1))]
}

func quantileF(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[int(q*float64(len(s)-1))]
}

// twinTest is M5: two machines start from the same index and each hands
// out m ids alone, with its own seed. The ids they share give the bits the
// generator keeps: log2(m² / shared).
func twinTest(seed uint64) {
	const m = 3000
	const runs = 40
	const words = 50
	fmt.Println("## M5, kept entropy (twin test)")
	fmt.Println()
	fmt.Printf("Two machines with the same index each hand out %d ids alone; %d runs. Ideal is %.1f bits.\n\n", m, runs, math.Log2(28400800))
	fmt.Println("| index size | scheme | shared ids per run | effective bits | shared words among each side's first 50 |")
	fmt.Println("|---|---|---|---|---|")
	for _, n := range []int{0, 20, 200} {
		for _, scheme := range []string{"mnemo", "unsteered"} {
			shared, sharedWords := 0, 0
			for run := range runs {
				mk := func(s uint64) *mnemo.Index {
					c := mnemo.Config{Machine: "a"}
					if scheme == "unsteered" {
						c.Candidates = 1
					}
					ix := mnemo.NewIndex(c)
					base := rand.New(rand.NewPCG(seed, uint64(run)))
					for range n {
						if _, err := ix.New("p", time.Unix(0, 0), base); err != nil {
							panic(err)
						}
					}
					return ix
				}
				a, b := mk(0), mk(0)
				ra := rand.New(rand.NewPCG(seed+1, uint64(run)))
				rb := rand.New(rand.NewPCG(seed+2, uint64(run)))
				ida, wa := map[string]bool{}, map[string]bool{}
				for i := range m {
					e, _ := a.New("p", time.Unix(0, 0), ra)
					ida[e.ID] = true
					if i < words {
						wa[e.Name] = true
					}
				}
				for i := range m {
					e, _ := b.New("p", time.Unix(0, 0), rb)
					if ida[e.ID] {
						shared++
					}
					if i < words && wa[e.Name] {
						sharedWords++
					}
				}
			}
			bits := "≥ " + fmt.Sprintf("%.1f", math.Log2(float64(m)*float64(m)*runs))
			if shared > 0 {
				bits = fmt.Sprintf("%.1f", math.Log2(float64(m)*float64(m)*runs/float64(shared)))
			}
			fmt.Printf("| %d | %s | %.2f | %s | %.0f |\n", n, scheme, float64(shared)/runs, bits, float64(sharedWords)/runs)
		}
	}
	fmt.Println()
}
