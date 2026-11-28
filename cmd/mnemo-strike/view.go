package main

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"neuroplast.io/hotty-surf/surfui"
)

// label is an alien's shown form in parts: what comes before the part to
// type, what of that part has been typed, what of it still needs typing,
// and the rest.
type label struct {
	Pre, Typed, Need, Rest string
	Lock                   bool // the input picks out this alien alone
	Off                    bool // the input can no longer reach it
}

func (g *Game) label(a *alien) label {
	d := g.shown(a)
	if a.dead {
		return label{Rest: d}
	}
	start, end := g.need(a)
	in := g.Input
	l := label{Pre: d[:start], Need: d[start:end], Rest: d[end:]}
	if in == "" {
		return l
	}
	from := -1
	tagAt := strings.IndexByte(d, ' ') + 1
	switch {
	case strings.HasPrefix(strings.ToLower(d), in):
		from = 0
	case tagAt > 0 && strings.HasPrefix(a.ref.ID, in): // the tag alone
		from = tagAt
	}
	if from < 0 {
		l.Off = true
		return l
	}
	to := min(from+len(in), len(d))
	l = label{Pre: d[:from], Typed: d[from:to]}
	if from == start && to < end {
		l.Need, l.Rest = d[to:end], d[end:]
	} else {
		l.Rest = d[to:]
	}
	got := g.resolve(strings.TrimSpace(in))
	l.Lock = len(got) == 1 && got[0] == a
	return l
}

func alienClass(g *Game, a *alien) string {
	c := "al"
	if a.dead {
		return c + " dead"
	}
	if g.Mode == IDs {
		c += " k-" + a.kind
	}
	if a.clone {
		c += " clone"
	}
	if a.rift {
		c += " rift"
	}
	return c
}

func labelClass(l label) string {
	switch {
	case l.Lock:
		return "tag lock"
	case l.Off:
		return "tag off"
	case l.Typed != "":
		return "tag match"
	}
	return "tag"
}

func pct(v float64) string { return strconv.FormatFloat(float64(int(v*10))/10, 'f', -1, 64) + "%" }

// alienStyle places the alien: its column and how long its fall lasts.
// The host runs the fall; a dead alien stays where it was hit.
func alienStyle(a *alien) templ.Attributes {
	if a.dead {
		return templ.Attributes{"style": "left:" + pct(a.x) + ";top:" + pct(a.deadY) + ";animation:none"}
	}
	return templ.Attributes{"style": "left:" + pct(a.x) + ";animation-duration:" +
		strconv.FormatFloat(a.dur.Seconds(), 'f', 2, 64) + "s"}
}

func beamStyle(b *beam) templ.Attributes {
	return templ.Attributes{"style": "left:" + pct(b.x) + ";top:" + pct(b.y+4)}
}

func cannonStyle(g *Game) templ.Attributes {
	return templ.Attributes{"style": "left:" + pct(g.CannonX)}
}

func (g *Game) hearts() []bool {
	out := make([]bool, max(g.Lives, levels[g.Level].lives))
	for i := range out {
		out[i] = i < g.Lives
	}
	return out
}

// efficiency is keys typed per kill against the characters the kills
// were shown with: what mnemo's short handles saved.
func (g *Game) efficiency() string {
	if g.Kills == 0 {
		return "type the highlighted part of a label"
	}
	return strconv.FormatFloat(float64(g.Typed)/float64(g.Kills), 'f', 1, 64) + " keys a kill, for " +
		strconv.FormatFloat(float64(g.Shown)/float64(g.Kills), 'f', 1, 64) + " shown"
}

// keyNames are the keys the page takes: letters and digits type, space
// splits a name from its tag, enter fires.
var keyNames = func() []string {
	var ks []string
	for c := 'a'; c <= 'z'; c++ {
		ks = append(ks, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		ks = append(ks, string(c))
	}
	return append(ks, "space", "backspace", "enter", "escape", "up", "down", "left", "right", "mod+w", "mod+u")
}()

func (g *Game) bindings() []surfui.KeyBinding {
	bs := make([]surfui.KeyBinding, len(keyNames))
	for i, k := range keyNames {
		bs[i] = surfui.KeyBinding{Key: k, Run: func() bool { g.key(k); return true }}
	}
	return bs
}

func soundState(g *Game) string {
	switch {
	case g.sfx == nil:
		return "(no player found)"
	case g.Muted:
		return "off"
	}
	return "on"
}

// menuNote is what a pause menu item says beside its label: the sound's
// state, or that a mode is the one being played.
func (g *Game) menuNote(key string) string {
	switch {
	case key == "m":
		return soundState(g)
	case key == "d":
		return "‹ " + levels[g.Level].Name + " ›"
	case key == "1" && g.Mode == Names, key == "2" && g.Mode == IDs:
		return "· playing"
	}
	return ""
}
