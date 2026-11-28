package main

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"neuroplast.io/hotty-surf/surfui"
)

// label is an alien's shown form, split where the input matches it.
type label struct {
	Machine    string // "rift:" when the full id is on two machines
	HL, Rest   string // the name: the part typed, the rest
	TagHL, Tag string // the id prefix: the part typed, the rest
	Match      bool   // the input could still become this alien's handle
	Lock       bool   // the input resolves to this alien alone
}

func (g *Game) label(a *alien) label {
	e, _ := g.ix.Get(a.ref)
	s, ok := g.ix.Show(a.ref)
	if !ok { // dead: show what it was
		return label{Rest: e.Name}
	}
	l := label{Rest: s.Name, Tag: s.Prefix}
	if s.Machine != "" {
		l.Machine = s.Machine + ":"
	}
	in := strings.TrimLeft(g.Input, " ")
	if in == "" {
		return l
	}
	name := strings.ToLower(s.Name)
	word, px, spaced := strings.Cut(in, " ")
	switch {
	case !spaced && strings.HasPrefix(name, in):
		l.HL, l.Rest, l.Match = s.Name[:len(in)], s.Name[len(in):], true
	case !spaced && strings.HasPrefix(e.ID, in):
		l.TagHL, l.Tag, l.Match = in, e.ID[len(in):max(len(in), len(s.Prefix))], true
	case spaced && word == name && strings.HasPrefix(e.ID, px):
		l.HL, l.Rest, l.Match = s.Name, "", true
		l.TagHL, l.Tag = px, e.ID[len(px):max(len(px), len(s.Prefix))]
	}
	if l.Match {
		got := g.ix.Resolve(in)
		l.Lock = len(got) == 1 && got[0].ID == a.ref.ID && got[0].Machine == a.ref.Machine
	}
	return l
}

func alienClass(g *Game, a *alien) string {
	c := "al"
	if a.dead {
		return c + " dead"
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
	case l.Match:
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
	out := make([]bool, lives)
	for i := range out {
		out[i] = i < g.Lives
	}
	return out
}

// efficiency is keys typed per kill against the characters the kills
// were shown with: what mnemo's short handles saved.
func (g *Game) efficiency() string {
	if g.Kills == 0 {
		return "type a name, or just enough of it, then enter"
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
	return append(ks, "space", "backspace", "enter", "escape", "mod+w", "mod+u")
}()

func (g *Game) bindings() []surfui.KeyBinding {
	bs := make([]surfui.KeyBinding, len(keyNames))
	for i, k := range keyNames {
		bs[i] = surfui.KeyBinding{Key: k, Run: func() bool { g.key(k); return true }}
	}
	return bs
}
