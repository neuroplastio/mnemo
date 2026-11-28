package mnemo

import (
	"bufio"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func TestValidID(t *testing.T) {
	for _, tc := range []struct {
		id string
		ok bool
	}{
		{"jk3mz", true},
		{"0000a", true},
		{"00000", true},
		{"jkxmz", false},
		{"jk3mi", false},
		{"Jk3mz", false},
		{"jk3m", false},
		{"pjk3mz", false},
	} {
		if got := ValidID(tc.id); got != tc.ok {
			t.Errorf("ValidID(%q) = %v", tc.id, got)
		}
	}
	if !IDShaped("JK3MZ") {
		t.Error("JK3MZ reads as an id")
	}
	if IDShaped("fiddle") || IDShaped("cedar") {
		t.Error("a word with no digit is no id")
	}
}

func TestDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		d    int
	}{
		{"", "", 0},
		{"amber", "amber", 0},
		{"amber", "ambre", 1},
		{"amber", "ambers", 1},
		{"amber", "umber", 1},
		{"cedar", "cider", 2},
		{"", "cedar", 5},
		{"ca", "abc", 3},
	} {
		if got := Distance(tc.a, tc.b); got != tc.d {
			t.Errorf("Distance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.d)
		}
		if got := Distance(tc.b, tc.a); got != tc.d {
			t.Errorf("Distance(%q, %q) = %d, want %d", tc.b, tc.a, got, tc.d)
		}
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	for _, v := range []uint32{0, 1, 31, 32, 1<<25 - 1, 123456} {
		if got := decodeBits(encodeID(v)); got != v {
			t.Errorf("decode(encode(%d)) = %d", v, got)
		}
	}
}

func readList(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
			out[l] = true
		}
	}
	return out
}

func TestWords1(t *testing.T) {
	list := Words1.List()
	if len(list) != 2048 {
		t.Fatalf("Words1 has %d words", len(list))
	}
	block, reserved := readList(t, "words/blocklist.txt"), readList(t, "words/reserved.txt")
	for i, w := range list {
		if len(w) < 4 || len(w) > 8 {
			t.Errorf("%q is not 4–8 letters", w)
		}
		if reserved[w] || block[w] {
			t.Errorf("%q is blocked or reserved", w)
		}
		for b := range block {
			if r, ok := strings.CutPrefix(b, "~"); ok && strings.Contains(w, r) {
				t.Errorf("%q contains the blocked %q", w, r)
			}
		}
		for _, o := range list[i+1:] {
			if Distance(w, o) < 2 {
				t.Errorf("%q and %q are one edit apart", w, o)
			}
		}
	}
}

func TestLayoutCost(t *testing.T) {
	if !(QWERTY.Cost("jaks") < QWERTY.Cost("zqpx")) {
		t.Error("home-row keys should cost less than corner keys")
	}
	if !(QWERTY.Cost("fj") < QWERTY.Cost("fr")) {
		t.Error("switching hands should cost less than the same finger")
	}
	// After any key, a key for the same finger costs more than any key
	// for another: what the generator weighs after a lead letter.
	for _, l := range []*Layout{QWERTY, Colemak, Dvorak} {
		for a, pa := range l.keys {
			worst, cheapSame := 0.0, 1e9
			var worstB, sameB rune
			for b, pb := range l.keys {
				c := l.Cost(string([]rune{a, b}))
				if pa.hand == pb.hand && pa.finger == pb.finger {
					if c < cheapSame {
						cheapSame, sameB = c, b
					}
				} else if c > worst {
					worst, worstB = c, b
				}
			}
			if cheapSame <= worst {
				t.Errorf("%s: %q costs %.2f, one finger twice, no more than %q's %.2f",
					l.Name(), string([]rune{a, sameB}), cheapSame, string([]rune{a, worstB}), worst)
			}
		}
	}
}

func resolvesTo(ix *Index, form string, want Entry) bool {
	got := ix.Resolve(form)
	return len(got) == 1 && got[0].ID == want.ID && got[0].Machine == want.Machine
}

func TestShowResolvesBack(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	ix := NewIndex(Config{Machine: "fw"})
	now := t0
	var live []Entry
	for step := range 3000 {
		now = now.Add(time.Minute)
		switch {
		case len(live) > 0 && r.IntN(3) == 0:
			i := r.IntN(len(live))
			if err := ix.Remove(Ref{live[i].Machine, live[i].ID}, now); err != nil {
				t.Fatal(err)
			}
			live = append(live[:i], live[i+1:]...)
		case len(live) > 0 && r.IntN(5) == 0:
			i := r.IntN(len(live))
			name := []string{"shell", "work", "build"}[r.IntN(3)]
			if err := ix.Rename(Ref{live[i].Machine, live[i].ID}, name); err != nil {
				t.Fatal(err)
			}
			live[i].Name = name
		case r.IntN(8) == 0:
			e := Entry{Machine: "box", ID: encodeID(r.Uint32() & (1<<25 - 1))}
			if !ValidID(e.ID) {
				continue
			}
			if err := ix.Add(e); err != nil {
				continue
			}
			got, _ := ix.Get(Ref{e.Machine, e.ID})
			live = append(live, got)
		default:
			e, err := ix.New(now, r)
			if err != nil {
				t.Fatal(err)
			}
			live = append(live, e)
		}
		if step%50 != 0 {
			continue
		}
		for _, e := range live {
			s, ok := ix.Show(Ref{e.Machine, e.ID})
			if !ok {
				t.Fatalf("%s:%s not shown", e.Machine, e.ID)
			}
			if !resolvesTo(ix, Format(s), e) {
				t.Fatalf("step %d: %q resolves to %v, not %s:%s", step, Format(s), ix.Resolve(Format(s)), e.Machine, e.ID)
			}
			if s.Prefix != "" && s.Machine == "" && !resolvesTo(ix, s.Prefix, e) {
				t.Fatalf("step %d: prefix %q alone resolves to %v, not %s", step, s.Prefix, ix.Resolve(s.Prefix), e.ID)
			}
			if !resolvesTo(ix, e.Machine+":"+e.ID, e) {
				t.Fatalf("full id %s:%s doesn't resolve", e.Machine, e.ID)
			}
		}
	}
}

func TestShowForms(t *testing.T) {
	ix := NewIndex(Config{Machine: "fw"})
	a := Entry{ID: "k4kfs", Name: "amber"}
	b := Entry{ID: "m7dhq", Name: "cedar"}
	for _, e := range []Entry{a, b} {
		if err := ix.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	show := func(e Entry, m string) string {
		s, _ := ix.Show(Ref{m, e.ID})
		return Format(s)
	}
	if got := show(a, ""); got != "amber" {
		t.Errorf("unique name shows %q", got)
	}
	if err := ix.Rename(Ref{ID: b.ID}, "amber"); err != nil {
		t.Fatal(err)
	}
	if got := show(a, ""); got != "amber k" {
		t.Errorf("shared name shows %q, want amber k", got)
	}
	if got := ix.Resolve("amber"); len(got) != 2 {
		t.Errorf("amber should be ambiguous, got %v", got)
	}
	if got := ix.Resolve("amb"); len(got) != 2 {
		t.Errorf("amb should be ambiguous, got %v", got)
	}
	// Another machine brings the same id.
	if err := ix.Add(Entry{Machine: "box", ID: a.ID, Name: "amber"}); err != nil {
		t.Fatal(err)
	}
	if got := show(a, "fw"); got != "fw:amber k" {
		t.Errorf("a duplicated id shows %q, want fw:amber k", got)
	}
	if got := show(a, "box"); got != "box:amber" {
		t.Errorf("a duplicated id shows %q, want box:amber", got)
	}
	if ix.Rename(Ref{ID: a.ID}, "k4kf0") == nil {
		t.Error("an id-shaped name was accepted")
	}
}

func TestNewPrefersFreeWordsAndAvoidsFreed(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	ix := NewIndex(Config{Machine: "fw"})
	words := map[string]bool{}
	var made []Entry
	for range 200 {
		e, err := ix.New(t0, r)
		if err != nil {
			t.Fatal(err)
		}
		if words[e.Name] {
			t.Fatalf("word %q handed out twice among 200", e.Name)
		}
		words[e.Name] = true
		made = append(made, e)
	}
	for _, e := range made[:50] {
		if err := ix.Remove(Ref{ID: e.ID}, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	freed := map[string]bool{}
	for _, e := range made[:50] {
		freed[e.Name] = true
	}
	for range 50 {
		e, err := ix.New(t0.Add(2*time.Hour), r)
		if err != nil {
			t.Fatal(err)
		}
		if freed[e.Name] {
			t.Errorf("word %q came back within the hazard window", e.Name)
		}
	}
	shownAlone := 0
	for _, e := range ix.Entries() {
		if s, _ := ix.Show(Ref{e.Machine, e.ID}); s.Prefix == "" && s.Machine == "" {
			shownAlone++
		}
	}
	if shownAlone != ix.Len() {
		t.Errorf("%d of %d shown as the word alone", shownAlone, ix.Len())
	}
}

func TestNewKeepsLiveWordsApart(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	ix := NewIndex(Config{})
	var words []string
	for range 60 {
		e, err := ix.New(t0, r)
		if err != nil {
			t.Fatal(err)
		}
		words = append(words, e.Name)
	}
	for i, a := range words {
		for _, b := range words[i+1:] {
			if a[:3] == b[:3] || Distance(a, b) < 3 {
				t.Errorf("live words %q and %q could be taken for each other", a, b)
			}
		}
	}
}

func TestNewIsDeterministic(t *testing.T) {
	gen := func() []string {
		r := rand.New(rand.NewPCG(9, 9))
		ix := NewIndex(Config{})
		var out []string
		for range 20 {
			e, _ := ix.New(t0, r)
			out = append(out, e.ID+" "+e.Name)
		}
		return out
	}
	a, b := gen(), gen()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("run %d differs: %q vs %q", i, a[i], b[i])
		}
	}
}

// TestNewScoresAfterLead: with a lead letter, the first characters of new
// ids are cheap to type after it, not alone: after "t", never "f" (the
// same finger) and never "r", "g", "v" or "b" either.
func TestNewScoresAfterLead(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	firsts := func(lead string) map[byte]int {
		out := map[byte]int{}
		for seed := range uint64(200) {
			ix := NewIndex(Config{Machine: "m", Lead: lead})
			e, err := ix.New(now, rand.New(rand.NewPCG(seed, 1)))
			if err != nil {
				t.Fatal(err)
			}
			out[e.ID[0]]++
		}
		return out
	}
	if n := firsts("")['f']; n == 0 {
		t.Fatalf("no lead: want f among the cheapest single keys")
	}
	got := firsts("t")
	for _, c := range "frgvbt" {
		if got[byte(c)] > 0 {
			t.Errorf("lead t: %d new ids start %q, the same finger as t: %v", got[byte(c)], c, got)
		}
	}
}
