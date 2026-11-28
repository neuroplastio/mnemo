package main

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"neuroplast.io/hotty-surf/surfui"
	"neuroplast.io/mnemo"
)

// The arena in percent of the surface: aliens fall from top to ground,
// and the cannon sits below it.
const (
	topPct    = -6.0
	groundPct = 80.0
	lives     = 3
	maxLive   = 18
)

// alien is one live resource of the index, falling. Its element is keyed
// by its id, so a new alien is a new element and its fall starts on
// insertion; the program never moves it.
type alien struct {
	ref   mnemo.Ref
	key   string // element id
	clone bool   // renamed to another live alien's name
	rift  bool   // handed out by the rift fleet's index, out of touch with ours
	x     float64
	born  time.Time
	dur   time.Duration
	dead  bool
	deadY float64
	gone  time.Time // when a dead alien's element goes
}

func (a *alien) y(now time.Time) float64 {
	f := float64(now.Sub(a.born)) / float64(a.dur)
	return topPct + (groundPct-topPct)*min(max(f, 0), 1)
}

// Game is one run of mnemo strike. Every method runs on the surface
// driver's goroutine.
type Game struct {
	ix   *mnemo.Index // every live alien
	rift *mnemo.Index // the rift fleet's: it never sees ours

	aliens []*alien
	binds  []surfui.KeyBinding

	Input   string
	Status  string
	StatusK string // "hit", "miss", "refused", "wave"
	statusT time.Time

	beam    *beam
	beams   int
	CannonX float64

	Score, Best, Lives, Wave, Combo int
	Kills, Typed, Shown             int
	toSpawn                         int
	nextSpawn                       time.Time
	Over, Started                   bool
	Flash                           bool
	flashT                          time.Time
	rng                             *rand.Rand
	now                             func() time.Time

	bot      bool
	botReact time.Duration // how long an alien falls before the bot sees it
	botKey   time.Duration
	botPlan  string
	botT     time.Time
}

type beam struct {
	key  string
	x, y float64
	gone time.Time
}

func newGame(seed uint64, now func() time.Time) *Game {
	g := &Game{rng: rand.New(rand.NewPCG(seed, 7)), now: now, CannonX: 50}
	g.binds = g.bindings()
	g.reset()
	return g
}

func (g *Game) reset() {
	g.ix = mnemo.NewIndex(mnemo.Config{Machine: "here"})
	g.rift = mnemo.NewIndex(mnemo.Config{Machine: "rift"})
	g.aliens = nil
	g.Input, g.Status, g.StatusK = "", "", ""
	g.Score, g.Lives, g.Wave, g.Combo, g.Kills, g.Typed, g.Shown = 0, lives, 0, 0, 0, 0, 0
	g.Over = false
	g.nextWave()
}

func (g *Game) nextWave() {
	g.Wave++
	g.toSpawn = 8 + 4*g.Wave
	g.nextSpawn = g.now().Add(1500 * time.Millisecond)
	if g.Wave > 1 {
		g.say("wave "+strconv.Itoa(g.Wave)+waveNote(g.Wave), "wave")
	}
}

func waveNote(w int) string {
	switch {
	case w%4 == 0:
		return ": the rift fleet joins, named out of touch with us"
	case w%3 == 0:
		return ": twins share a name, so aim by their tag"
	}
	return ""
}

func (g *Game) say(s, kind string) {
	g.Status, g.StatusK, g.statusT = s, kind, g.now().Add(2600*time.Millisecond)
}

func (g *Game) live() int {
	n := 0
	for _, a := range g.aliens {
		if !a.dead {
			n++
		}
	}
	return n
}

// spawn hands an alien a new id and word, as a program hands a new
// resource one, and drops it in at the top.
func (g *Game) spawn(now time.Time) {
	a := &alien{born: now}
	var e mnemo.Entry
	var err error
	if g.Wave%4 == 0 && g.rng.IntN(2) == 0 {
		// The rift's index never saw ours, so its word may already be
		// one of ours; then both show their id prefix.
		if e, err = g.rift.New(now, g.rng); err == nil {
			err = g.ix.Add(e)
		}
		a.rift = true
	} else {
		e, err = g.ix.New(now, g.rng)
	}
	if err != nil {
		return
	}
	a.ref = mnemo.Ref{Machine: e.Machine, ID: e.ID}
	a.key = "al-" + e.Machine + "-" + e.ID
	if g.Wave%3 == 0 && g.rng.IntN(3) > 0 {
		if twin, ok := g.twinName(); ok && g.ix.Rename(a.ref, twin) == nil {
			a.clone = true
		}
	}
	a.x = 8 + g.rng.Float64()*80
	for range 16 { // keep labels from stacking near the top
		clear := true
		for _, o := range g.aliens {
			if !o.dead && abs(o.x-a.x) < 13 && o.y(now) < 18 {
				clear = false
				break
			}
		}
		if clear {
			break
		}
		a.x = 8 + g.rng.Float64()*80
	}
	secs := max(7, 16-0.8*float64(g.Wave)) * (0.85 + 0.3*g.rng.Float64())
	a.dur = time.Duration(secs * float64(time.Second))
	g.aliens = append(g.aliens, a)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// twinName is the name of a live alien no other alien shares yet.
func (g *Game) twinName() (string, bool) {
	var names []string
	for _, a := range g.aliens {
		if a.dead || a.clone {
			continue
		}
		if e, ok := g.ix.Get(a.ref); ok && len(g.ix.Resolve(e.Name)) == 1 {
			names = append(names, e.Name)
		}
	}
	if len(names) == 0 {
		return "", false
	}
	return names[g.rng.IntN(len(names))], true
}

// key is a key the page's scope took.
func (g *Game) key(k string) {
	if !g.Started {
		g.Started = true
		g.nextSpawn = g.now().Add(800 * time.Millisecond)
		if k == "enter" || k == "space" {
			return
		}
	}
	if g.Over {
		if k == "enter" {
			g.reset()
			g.Started = true
		}
		return
	}
	switch {
	case k == "enter":
		g.fire()
	case k == "backspace":
		if g.Input != "" {
			g.Input = g.Input[:len(g.Input)-1]
		}
	case k == "escape" || k == "mod+w" || k == "mod+u":
		g.Input = ""
	case k == "space":
		if g.Input != "" && !strings.HasSuffix(g.Input, " ") {
			g.Input += " "
		}
	case len(k) == 1 && len(g.Input) < 24:
		g.Input += k
	}
}

// fire shoots whatever the input resolves to, the way a command resolves
// a handle: one match is hit, more than one is refused, none is a miss.
func (g *Game) fire() {
	in := strings.TrimSpace(g.Input)
	g.Input = ""
	if in == "" {
		return
	}
	got := g.ix.Resolve(in)
	if len(got) == 0 {
		g.Combo = 0
		g.say("“"+in+"” is no alien", "miss")
		return
	}
	if len(got) > 1 {
		var forms []string
		for _, e := range got {
			if s, ok := g.ix.Show(mnemo.Ref{Machine: e.Machine, ID: e.ID}); ok {
				forms = append(forms, mnemo.Format(s))
			}
		}
		g.Combo = 0
		g.say("“"+in+"” could be "+strings.Join(forms, " or "), "refused")
		return
	}
	ref := mnemo.Ref{Machine: got[0].Machine, ID: got[0].ID}
	a := g.find(ref)
	if a == nil {
		return
	}
	now := g.now()
	shown, _ := g.ix.Show(ref)
	form := mnemo.Format(shown)
	keys := len(in)
	saved := max(0, len(form)-keys)
	g.Combo++
	mult := min(g.Combo, 8)
	pts := (10 + 2*g.Wave + 4*saved) * mult
	g.Score += pts
	g.Best = max(g.Best, g.Score)
	g.Kills++
	g.Typed += keys
	g.Shown += len(form)
	note := form + " in " + plural(keys, "key")
	if saved > 0 {
		note += ", " + strconv.Itoa(saved) + " saved"
	}
	note += "   +" + strconv.Itoa(pts)
	if mult > 1 {
		note += " ×" + strconv.Itoa(mult)
	}
	g.say(note, "hit")
	g.kill(a, now)
	g.CannonX = a.x
	g.beams++
	g.beam = &beam{key: "beam" + strconv.Itoa(g.beams), x: a.x, y: a.deadY, gone: now.Add(300 * time.Millisecond)}
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return strconv.Itoa(n) + " " + w + "s"
}

func (g *Game) find(ref mnemo.Ref) *alien {
	for _, a := range g.aliens {
		if !a.dead && a.ref == ref {
			return a
		}
	}
	return nil
}

// kill takes the alien out of the index, freeing its handle as a deleted
// resource's: the generator won't hand its word out again soon.
func (g *Game) kill(a *alien, now time.Time) {
	a.deadY = a.y(now)
	a.dead = true
	a.gone = now.Add(600 * time.Millisecond)
	g.ix.Remove(a.ref, now)
	if a.rift {
		g.rift.Remove(a.ref, now)
	}
}

// tick moves the game to now: spawns, landings, and what expires.
func (g *Game) tick() {
	now := g.now()
	if g.Status != "" && now.After(g.statusT) {
		g.Status, g.StatusK = "", ""
	}
	if g.Flash && now.After(g.flashT) {
		g.Flash = false
	}
	if g.beam != nil && now.After(g.beam.gone) {
		g.beam = nil
	}
	keep := g.aliens[:0]
	for _, a := range g.aliens {
		if !a.dead || now.Before(a.gone) {
			keep = append(keep, a)
		}
	}
	g.aliens = keep
	if !g.Started || g.Over {
		return
	}
	if g.bot {
		g.botStep(now)
	}
	if g.toSpawn > 0 {
		if now.After(g.nextSpawn) && g.live() < maxLive {
			g.spawn(now)
			g.toSpawn--
			gap := max(0.45, 1.5-0.12*float64(g.Wave)) * (0.7 + 0.6*g.rng.Float64())
			g.nextSpawn = now.Add(time.Duration(gap * float64(time.Second)))
		}
	} else if g.live() == 0 {
		g.nextWave()
	}
	for _, a := range g.aliens {
		if !a.dead && now.Sub(a.born) >= a.dur {
			g.landed(a, now)
		}
	}
}

// landed: an alien reached the ground. It costs a life.
func (g *Game) landed(a *alien, now time.Time) {
	e, _ := g.ix.Get(a.ref)
	g.kill(a, now)
	g.Lives--
	g.Combo = 0
	g.Flash, g.flashT = true, now.Add(250*time.Millisecond)
	g.say(e.Name+" landed", "miss")
	if g.Lives <= 0 {
		g.Over = true
		g.Best = max(g.Best, g.Score)
	}
}

// botStep types like a quick player: the lowest alien's shortest handle,
// a key every 120 ms, then Enter.
func (g *Game) botStep(now time.Time) {
	if now.Before(g.botT) {
		return
	}
	g.botT = now.Add(g.botKey)
	if g.botPlan == "" {
		var low *alien
		for _, a := range g.aliens {
			if !a.dead && now.Sub(a.born) > g.botReact && (low == nil || a.y(now) > low.y(now)) {
				low = a
			}
		}
		if low == nil {
			return
		}
		g.botPlan = shortest(g.ix, low.ref) + "\n"
		g.botT = now.Add(350 * time.Millisecond)
		return
	}
	c := g.botPlan[0]
	g.botPlan = g.botPlan[1:]
	switch c {
	case '\n':
		g.key("enter")
	case ' ':
		g.key("space")
	default:
		g.key(string(c))
	}
}

// shortest is the shortest input that resolves to ref alone.
func shortest(ix *mnemo.Index, ref mnemo.Ref) string {
	e, ok := ix.Get(ref)
	if !ok {
		return ""
	}
	only := func(in string) bool {
		r := ix.Resolve(in)
		return len(r) == 1 && r[0].ID == e.ID && r[0].Machine == e.Machine
	}
	name := strings.ToLower(e.Name)
	for n := 1; n <= len(name); n++ {
		if only(name[:n]) {
			return name[:n]
		}
	}
	for n := 1; n <= len(e.ID); n++ {
		if only(e.ID[:n]) {
			return e.ID[:n]
		}
	}
	s, _ := ix.Show(ref)
	return mnemo.Format(s)
}
