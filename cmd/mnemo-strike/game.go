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
	maxLive   = 18
)

// The two ways to play.
const (
	// Names: each alien shows its name, with an id tag when the name is
	// shared; type enough of it and press enter, as a command reads a
	// handle.
	Names = "names"
	// IDs: each alien shows its id as a program with kind letters spells it,
	// kind letter first;
	// type the kind and the start of the id no other alien of the kind
	// shares, and it fires as soon as one is left, like a link hint.
	IDs = "ids"
)

// levels are the difficulties: how much longer aliens take to fall and
// to come than on normal, and the lives a game starts with.
var levels = []struct {
	Name      string
	fall, gap float64
	lives     int
}{
	{"easy", 1.6, 1.5, 5},
	{"normal", 1, 1, 3},
	{"hard", 0.7, 0.65, 2},
}

// kinds are a program's kinds of resource, a letter each in front of the
// id; each has an index of its own. Names mode uses only the first.
var kinds = []struct{ letter, noun string }{
	{"p", "probe"},
	{"t", "tank"},
	{"w", "wasp"},
}

// alien is one live resource, falling. Its element is keyed by its id, so
// a new alien is a new element and its fall starts on insertion; the
// program never moves it.
type alien struct {
	kind  string
	space string // "here", or "rift" for the rift's
	id    string
	key   string // element id
	clone bool   // renamed to another live alien's name (names mode)
	tag   string // the longest id tag it has been shown with (names mode)
	rift  bool   // handed out by the rift's index, out of touch with ours
	x     float64
	born  time.Time
	dur   time.Duration
	dead  bool
	form  string // the shown form it died with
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
	Mode   string
	ix     map[string]*mnemo.Index // per kind: every live alien of it
	rift   *mnemo.Index            // the rift's space: it never sees ours
	view   *mnemo.Join             // ours of kind p and the rift's, shown together
	aliens []*alien
	binds  []surfui.KeyBinding

	Input   string
	Status  string
	StatusK string // "hit", "miss", "refused", "wave"
	statusT time.Time

	beam    *beam
	beams   int
	CannonX float64

	Level                           int // index into levels
	Score, Best, Lives, Wave, Combo int
	Kills, Typed, Shown             int
	toSpawn                         int
	nextSpawn                       time.Time
	Over, Started, Paused           bool
	Flash                           bool
	flashT                          time.Time
	rng                             *rand.Rand
	now                             func() time.Time // the game's clock: stops while paused
	wall                            func() time.Time
	pausedAt                        time.Time
	pausedFor                       time.Duration
	sfx                             *sound
	Sel                             int    // the pause menu's selected item
	quit                            func() // ends the app
	Muted                           bool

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

func newGame(seed uint64, mode string, now func() time.Time) *Game {
	g := &Game{rng: rand.New(rand.NewPCG(seed, 7)), wall: now, CannonX: 50, Mode: mode, Level: 1}
	g.now = g.clock
	g.binds = g.bindings()
	g.reset()
	return g
}

// clock is wall time less the time spent paused; it stands still while
// paused, as the host's animations do.
func (g *Game) clock() time.Time {
	if g.Paused {
		return g.pausedAt.Add(-g.pausedFor)
	}
	return g.wall().Add(-g.pausedFor)
}

func (g *Game) pause(on bool) {
	if on == g.Paused {
		return
	}
	if on {
		g.pausedAt = g.wall()
		g.Paused = true
		g.sfx.play("pause")
		return
	}
	g.pausedFor += g.wall().Sub(g.pausedAt)
	g.Paused = false
	g.sfx.play("resume")
}

func (g *Game) reset() {
	g.ix = map[string]*mnemo.Index{}
	for _, k := range kinds {
		g.ix[k.letter] = mnemo.NewIndex(mnemo.Config{Lead: g.lead(k.letter)})
	}
	g.rift = mnemo.NewIndex(mnemo.Config{Lead: g.lead("p")})
	g.view = mnemo.NewJoin()
	_ = g.view.Add("here", g.ix["p"])
	_ = g.view.Add("rift", g.rift)
	g.aliens = nil
	g.Input, g.Status, g.StatusK = "", "", ""
	g.Score, g.Lives, g.Wave, g.Combo, g.Kills, g.Typed, g.Shown = 0, levels[g.Level].lives, 0, 0, 0, 0, 0
	g.Over = false
	g.nextWave()
}

// lead is what a person types before an id's prefix: in ids mode the
// kind letter, so the generator picks prefixes cheap to type after it.
func (g *Game) lead(kind string) string {
	if g.Mode == IDs {
		return kind
	}
	return ""
}

func (g *Game) nextWave() {
	g.Wave++
	g.toSpawn = 8 + 4*g.Wave
	g.nextSpawn = g.now().Add(1500 * time.Millisecond)
	if g.Wave > 1 {
		g.sfx.play("wave")
		g.say("wave "+strconv.Itoa(g.Wave)+g.waveNote(), "wave")
	}
}

func (g *Game) waveNote() string {
	switch {
	case g.Wave%4 == 0 && g.Mode == IDs:
		return ": probes from the rift join, with ids handed out out of touch with ours"
	case g.Wave%4 == 0:
		return ": the rift joins, named out of touch with us"
	case g.Wave%3 == 0 && g.Mode == IDs:
		return ": a swarm of probes, so their hints grow"
	case g.Wave%3 == 0:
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

// spawn hands an alien a new id, as a program hands a new resource one, and
// drops it in at the top.
func (g *Game) spawn(now time.Time) {
	kind := "p"
	if g.Mode == IDs && !(g.Wave%3 == 0 && g.rng.IntN(3) > 0) {
		kind = kinds[g.rng.IntN(len(kinds))].letter
	}
	a := &alien{born: now, kind: kind}
	var e mnemo.Entry
	var err error
	if g.Wave%4 == 0 && g.rng.IntN(2) == 0 {
		// The rift's index never saw ours, so what it hands out may
		// land beside ours: the same word, or an id with our start.
		a.kind, a.space, a.rift = "p", "rift", true
		e, err = g.rift.New(now, g.rng)
	} else {
		a.space = "here"
		if kind == "p" {
			e, err = g.view.New("here", now, g.rng) // apart from the rift's too
		} else {
			e, err = g.ix[kind].New(now, g.rng)
		}
	}
	if err != nil {
		return
	}
	a.id = e.ID
	a.key = "al-" + a.space + "-" + a.kind + e.ID
	if g.Mode == Names && g.Wave%3 == 0 && g.rng.IntN(3) > 0 {
		if twin, ok := g.twinName(); ok && g.index(a).Rename(a.id, twin) == nil {
			a.clone = true
		}
	}
	a.x = 8 + g.rng.Float64()*80
	for range 16 { // keep labels from stacking near the top
		clear := true
		for _, o := range g.aliens {
			if !o.dead && abs(o.x-a.x) < 12 && o.y(now) < 18 {
				clear = false
				break
			}
		}
		if clear {
			break
		}
		a.x = 8 + g.rng.Float64()*80
	}
	secs := max(7, 16-0.8*float64(g.Wave)) * (0.85 + 0.3*g.rng.Float64()) * levels[g.Level].fall
	a.dur = time.Duration(secs * float64(time.Second))
	g.aliens = append(g.aliens, a)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// index is the index the alien's space is.
func (g *Game) index(a *alien) *mnemo.Index {
	if a.rift {
		return g.rift
	}
	return g.ix[a.kind]
}

// twinName is the name of a live alien no other alien shares yet.
func (g *Game) twinName() (string, bool) {
	var names []string
	for _, a := range g.aliens {
		if a.dead || a.clone {
			continue
		}
		if e, ok := g.view.Get(a.space, a.id); ok && len(g.view.Resolve(e.Name)) == 1 {
			names = append(names, e.Name)
		}
	}
	if len(names) == 0 {
		return "", false
	}
	return names[g.rng.IntN(len(names))], true
}

// shown is the alien as the game shows it: in names mode its shortest
// unambiguous form ("amber", "amber k"), in ids mode its id with the kind
// letter in front ("pk3mzq").
func (g *Game) shown(a *alien) string {
	if a.dead {
		return a.form
	}
	if g.Mode == IDs {
		return a.kind + a.id
	}
	if s, ok := g.view.Show(a.space, a.id); ok {
		if s.Space == "" && len(a.tag) > len(s.Prefix) {
			// The tag it was shown with still picks it out, so it
			// stays: a person who learned "country s" can type it.
			return s.Name + " " + a.tag
		}
		return mnemo.Format(s)
	}
	e, _ := g.view.Get(a.space, a.id)
	return e.Name
}

// remember keeps each alien's tag as it grows, for when its name stops
// being shared.
func (g *Game) remember() {
	if g.Mode != Names {
		return
	}
	for _, a := range g.aliens {
		if a.dead {
			continue
		}
		if s, ok := g.view.Show(a.space, a.id); ok && len(s.Prefix) > len(a.tag) {
			a.tag = s.Prefix
		}
	}
}

// need is the part of the shown form to type, d[start:end]: the
// shortest input that picks out this alien alone. It is a start of the
// form, or, for a shared name, the id tag after it, which mnemo keeps
// from starting any name.
func (g *Game) need(a *alien) (start, end int) {
	d := g.shown(a)
	end = len(d)
	for n := 1; n <= len(d); n++ {
		if d[n-1] == ' ' {
			continue
		}
		if got := g.resolve(d[:n]); len(got) == 1 && got[0] == a {
			end = n
			break
		}
	}
	if g.Mode == Names && !a.dead {
		if sh, ok := g.view.Show(a.space, a.id); ok && sh.Prefix != "" && sh.Space == "" && len(sh.Prefix) < end {
			if got := g.resolve(sh.Prefix); len(got) == 1 && got[0] == a {
				return len(d) - len(sh.Prefix), len(d)
			}
		}
	}
	return 0, end
}

// resolve is the live aliens an input reaches: in names mode as mnemo
// resolves a handle, in ids mode by kind letter and id start.
func (g *Game) resolve(in string) []*alien {
	var out []*alien
	if g.Mode == IDs {
		if len(in) < 2 {
			return nil
		}
		for _, a := range g.aliens {
			if !a.dead && a.kind == in[:1] && strings.HasPrefix(a.id, in[1:]) {
				out = append(out, a)
			}
		}
		return out
	}
	for _, m := range g.view.Resolve(in) {
		for _, a := range g.aliens {
			if !a.dead && a.space == m.Space && a.id == m.Entry.ID {
				out = append(out, a)
			}
		}
	}
	return out
}

func isKind(s string) bool {
	for _, k := range kinds {
		if k.letter == s {
			return true
		}
	}
	return false
}

// key is a key the page's scope took.
func (g *Game) key(k string) {
	if !g.Started {
		switch k {
		case "up", "down":
			g.Mode = map[string]string{Names: IDs, IDs: Names}[g.Mode]
			g.sfx.play("keyclick")
			return
		case "left", "right", "d":
			g.shiftLevel(k)
			return
		case "1":
			g.Mode = Names
		case "2":
			g.Mode = IDs
		case "enter", "space":
		default:
			return
		}
		g.Started = true
		g.reset()
		g.nextSpawn = g.now().Add(800 * time.Millisecond)
		g.sfx.play("start")
		return
	}
	if g.Over {
		switch k {
		case "1":
			g.Mode = Names
		case "2":
			g.Mode = IDs
		case "enter":
		default:
			return
		}
		g.reset()
		g.sfx.play("start")
		return
	}
	if g.Paused {
		switch k {
		case "up":
			g.Sel = (g.Sel + len(pauseMenu) - 1) % len(pauseMenu)
			g.sfx.play("keyclick")
		case "down":
			g.Sel = (g.Sel + 1) % len(pauseMenu)
			g.sfx.play("keyclick")
		case "enter", "space":
			g.menu(pauseMenu[g.Sel].Key)
		case "left", "right":
			if pauseMenu[g.Sel].Key == "d" {
				g.shiftLevel(k)
			}
		case "escape":
			g.menu("esc")
		default:
			g.menu(k)
		}
		return
	}
	if k == "escape" {
		g.Sel = 0
		g.pause(true)
		return
	}
	switch {
	case k == "enter" && g.Mode == Names:
		g.fireInput()
	case k == "backspace":
		if g.Input != "" {
			g.Input = g.Input[:len(g.Input)-1]
		}
	case k == "enter" || k == "mod+w" || k == "mod+u":
		g.Input = ""
	case k == "space":
		if g.Mode == Names && g.Input != "" && !strings.HasSuffix(g.Input, " ") {
			g.Input += " "
		}
	case len(k) == 1 && g.Mode == IDs:
		g.typedID(k)
	case len(k) == 1 && len(g.Input) < 24:
		g.Input += k
		g.sfx.play("keyclick")
	}
}

// pauseMenu is the pause menu's items, each with its key.
var pauseMenu = []struct{ Key, Label string }{
	{"esc", "go on"},
	{"r", "restart"},
	{"1", "new game: names"},
	{"2", "new game: kind ids"},
	{"d", "difficulty"},
	{"m", "sound"},
	{"ctrl+q", "quit"},
}

// menu runs the pause menu's item for key k.
func (g *Game) menu(k string) {
	switch k {
	case "esc":
		g.pause(false)
	case "m":
		g.Muted = g.sfx.toggle()
		g.sfx.play("mute")
	case "d":
		g.shiftLevel(k)
	case "ctrl+q":
		if g.quit != nil {
			g.quit()
		}
	case "r", "1", "2":
		switch k {
		case "1":
			g.Mode = Names
		case "2":
			g.Mode = IDs
		}
		g.pausedFor += g.wall().Sub(g.pausedAt)
		g.Paused = false
		g.reset()
		g.sfx.play("start")
	}
}

// shiftLevel moves the difficulty: left eases it, right and d harden it,
// d wrapping round. Speeds change at once; lives with the next game.
func (g *Game) shiftLevel(k string) {
	switch k {
	case "left":
		g.Level = max(g.Level-1, 0)
	case "right":
		g.Level = min(g.Level+1, len(levels)-1)
	default:
		g.Level = (g.Level + 1) % len(levels)
	}
	g.sfx.play("keyclick")
}

// typedID reads the input as a program would read a typed id: the kind letter,
// then the start of an id. It fires once one alien is left, and misses
// once none is.
func (g *Game) typedID(c string) {
	in := g.Input + c
	if len(in) == 1 {
		if !isKind(in) {
			g.miss("“" + in + "” is no kind: p, t or w")
			return
		}
		g.Input = in
		g.sfx.play("keyclick")
		return
	}
	got := g.resolve(in)
	switch len(got) {
	case 0:
		g.miss("no " + nounOf(in[:1]) + " id starts " + in[1:])
	case 1:
		g.Input = ""
		g.fire(got[0], len(in))
	default:
		g.Input = in
		g.sfx.play("keyclick")
	}
}

func nounOf(letter string) string {
	for _, k := range kinds {
		if k.letter == letter {
			return k.noun
		}
	}
	return letter
}

func (g *Game) miss(s string) {
	g.sfx.play("miss")
	g.Input = ""
	g.Combo = 0
	g.say(s, "miss")
}

// fireInput shoots whatever the typed handle resolves to, the way a
// command resolves one: one match is hit, more than one is refused, none
// is a miss.
func (g *Game) fireInput() {
	in := strings.TrimSpace(g.Input)
	g.Input = ""
	if in == "" {
		return
	}
	got := g.resolve(in)
	switch len(got) {
	case 0:
		g.miss("“" + in + "” is no alien")
	case 1:
		g.fire(got[0], len(in))
	default:
		var forms []string
		for _, a := range got {
			forms = append(forms, g.shown(a))
		}
		g.Combo = 0
		g.sfx.play("refused")
		g.say("“"+in+"” could be "+strings.Join(forms, " or "), "refused")
	}
}

func (g *Game) fire(a *alien, keys int) {
	now := g.now()
	form := g.shown(a)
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
	g.sfx.play("shoot")
	g.sfx.play("boom")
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

// kill takes the alien out of its index, freeing its handle as a closed
// resource's: the generator won't hand it out again soon.
func (g *Game) kill(a *alien, now time.Time) {
	a.form = g.shown(a)
	a.deadY = a.y(now)
	a.dead = true
	a.gone = now.Add(600 * time.Millisecond)
	_ = g.index(a).Remove(a.id, now)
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
	if !g.Started || g.Over || g.Paused {
		return
	}
	if g.bot {
		g.botStep(now)
	}
	if g.toSpawn > 0 {
		if now.After(g.nextSpawn) && g.live() < maxLive {
			g.spawn(now)
			g.toSpawn--
			gap := max(0.45, 1.5-0.12*float64(g.Wave)) * (0.7 + 0.6*g.rng.Float64()) * levels[g.Level].gap
			g.nextSpawn = now.Add(time.Duration(gap * float64(time.Second)))
		}
	} else if g.live() == 0 {
		g.nextWave()
	}
	g.remember()
	for _, a := range g.aliens {
		if !a.dead && now.Sub(a.born) >= a.dur {
			g.landed(a, now)
		}
	}
}

// landed: an alien reached the ground. It costs a life.
func (g *Game) landed(a *alien, now time.Time) {
	form := g.shown(a)
	g.kill(a, now)
	if g.Mode == IDs && g.Input != "" && len(g.resolve(g.Input)) == 0 && len(g.Input) > 1 {
		g.Input = ""
	}
	g.Lives--
	g.Combo = 0
	g.Flash, g.flashT = true, now.Add(250*time.Millisecond)
	g.say(form+" landed", "miss")
	g.sfx.play("landed")
	if g.Lives <= 0 {
		g.sfx.play("over")
		g.Over = true
		g.Best = max(g.Best, g.Score)
	}
}

// botStep types like a quick player: what the lowest alien needs, a key
// every botKey, then enter in names mode.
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
		st, en := g.need(low)
		g.botPlan = g.shown(low)[st:en]
		if g.Mode == Names {
			g.botPlan += "\n"
		}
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
