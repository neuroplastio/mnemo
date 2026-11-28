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

func TestParseID(t *testing.T) {
	for _, tc := range []struct {
		id, kind, part string
		ok             bool
	}{
		{"pjk3mz", "p", "jk3mz", true},
		{"prjk3mz", "pr", "jk3mz", true},
		{"issue0000a", "issue", "0000a", true},
		{"issue000ab", "issue", "000ab", true},
		{"pjkxmz", "", "", false},
		{"pjk3mi", "", "", false},
		{"Pjk3mz", "", "", false},
		{"jk3mz", "", "", false},
		{"9jk3mz", "", "", false},
	} {
		kind, part, ok := ParseID(tc.id)
		if ok != tc.ok || ok && (kind != tc.kind || part != tc.part) {
			t.Errorf("ParseID(%q) = %q, %q, %v; want %q, %q, %v", tc.id, kind, part, ok, tc.kind, tc.part, tc.ok)
		}
	}
	if !IDShaped("PJK3MZ") {
		t.Error("PJK3MZ reads as an id")
	}
	if IDShaped("fiddle") {
		t.Error("fiddle has no digit, so it is no id")
	}
	if IDShaped("backend") {
		t.Error("backend has no digit, so it is no id")
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	for _, v := range []uint32{0, 1, 31, 32, 1<<25 - 1, 123456} {
		if got := decodeBits(encodePart(v)); got != v {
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

func editDistance(a, b string) int {
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			sub := prev[j-1]
			if a[i-1] != b[j-1] {
				sub++
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, sub)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func TestWords1(t *testing.T) {
	list := Words1.List()
	if len(list) != 1024 {
		t.Fatalf("Words1 has %d words", len(list))
	}
	block, reserved := readList(t, "words/blocklist.txt"), readList(t, "words/reserved.txt")
	prefixes := map[string]string{}
	for i, w := range list {
		if len(w) < 3 || len(w) > 8 {
			t.Errorf("%q is not 3–8 letters", w)
		}
		if p := w[:3]; prefixes[p] != "" {
			t.Errorf("%q and %q share %q", prefixes[p], w, p)
		} else {
			prefixes[p] = w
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
			if editDistance(w, o) < 2 {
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
	if QWERTY.Cost("") != 0 {
		t.Error("nothing costs nothing")
	}
}

func resolvesTo(ix *Index, form string, kind string, want Entry) bool {
	got := ix.Resolve(form, kind)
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
			e := Entry{Machine: "box", ID: []string{"p", "t", "pr"}[r.IntN(3)] + encodePart(r.Uint32()&(1<<25-1))}
			if _, _, ok := ParseID(e.ID); !ok {
				continue
			}
			if err := ix.Add(e); err != nil {
				continue
			}
			got, _ := ix.Get(Ref{e.Machine, e.ID})
			live = append(live, got)
		default:
			e, err := ix.New([]string{"p", "t", "pr"}[r.IntN(3)], now, r)
			if err != nil {
				t.Fatal(err)
			}
			live = append(live, e)
		}
		if step%50 != 0 {
			continue
		}
		for _, e := range live {
			kind, _, _ := ParseID(e.ID)
			s, ok := ix.Show(Ref{e.Machine, e.ID})
			if !ok {
				t.Fatalf("%s:%s not shown", e.Machine, e.ID)
			}
			if !resolvesTo(ix, Format(s), kind, e) {
				t.Fatalf("step %d: %q resolves to %v, not %s:%s", step, Format(s), ix.Resolve(Format(s), kind), e.Machine, e.ID)
			}
			if s.Prefix != "" && s.Machine == "" && !resolvesTo(ix, s.Prefix, kind, e) {
				t.Fatalf("step %d: prefix %q alone resolves to %v, not %s", step, s.Prefix, ix.Resolve(s.Prefix, kind), e.ID)
			}
			if !resolvesTo(ix, e.Machine+":"+e.ID, kind, e) {
				t.Fatalf("full id %s:%s doesn't resolve", e.Machine, e.ID)
			}
		}
	}
}

func TestShowForms(t *testing.T) {
	ix := NewIndex(Config{Machine: "fw"})
	a := Entry{ID: "pa4kfs", Name: "amber"}
	b := Entry{ID: "pj7dhq", Name: "cedar"}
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
	if got := show(a, ""); got != "amber pa" {
		t.Errorf("shared name shows %q, want amber pa", got)
	}
	if got := ix.Resolve("amber", "p"); len(got) != 2 {
		t.Errorf("amber should be ambiguous, got %v", got)
	}
	if got := ix.Resolve("amb", "p"); len(got) != 2 {
		t.Errorf("amb should be ambiguous, got %v", got)
	}
	// Another machine brings the same id.
	if err := ix.Add(Entry{Machine: "box", ID: a.ID, Name: "amber"}); err != nil {
		t.Fatal(err)
	}
	if got := show(a, "fw"); got != "fw:amber pa" {
		t.Errorf("a duplicated id shows %q, want fw:amber pa", got)
	}
	if got := show(a, "box"); got != "box:amber" {
		t.Errorf("a duplicated id shows %q, want box:amber", got)
	}
	if ix.Rename(Ref{ID: a.ID}, "pa4kf0") == nil {
		t.Error("an id-shaped name was accepted")
	}
}

func TestNewPrefersFreeWordsAndAvoidsFreed(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	ix := NewIndex(Config{Machine: "fw"})
	words := map[string]bool{}
	var made []Entry
	for range 200 {
		e, err := ix.New("p", t0, r)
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
		e, err := ix.New("p", t0.Add(2*time.Hour), r)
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

func TestNewIsDeterministic(t *testing.T) {
	gen := func() []string {
		r := rand.New(rand.NewPCG(9, 9))
		ix := NewIndex(Config{})
		var out []string
		for range 20 {
			e, _ := ix.New("t", t0, r)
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
