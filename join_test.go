package mnemo

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
)

func resolvesTo(ix *Index, form string, want Entry) bool {
	got := ix.Resolve(form)
	return len(got) == 1 && got[0].ID == want.ID
}

func joinResolvesTo(j *Join, form, label string, want Entry) bool {
	got := j.Resolve(form)
	return len(got) == 1 && got[0].Space == label && got[0].Entry.ID == want.ID
}

// checkJoin: the join's tally and its members' copies are what a join
// built afresh from its indexes would hold.
func checkJoin(t *testing.T, j *Join) {
	t.Helper()
	j.mu.RLock()
	defer j.mu.RUnlock()
	want := newTally()
	for label, m := range j.members {
		m.ix.mu.Lock()
		own := newTally()
		for id, e := range m.ix.entries {
			own.add(id, e.Name)
			if m.entries[id] != *e {
				t.Errorf("%s: join has %v for %s, index %v", label, m.entries[id], id, *e)
			}
		}
		if len(m.entries) != len(m.ix.entries) {
			t.Errorf("%s: join has %d entries, index %d", label, len(m.entries), len(m.ix.entries))
		}
		if fmt.Sprint(m.freed) != fmt.Sprint(m.ix.freed) {
			t.Errorf("%s: freed records differ", label)
		}
		m.ix.mu.Unlock()
		if fmt.Sprint(own) != fmt.Sprint(m.t) {
			t.Errorf("%s: member tally differs from its index", label)
		}
		want.merge(&own)
	}
	if fmt.Sprint(want) != fmt.Sprint(j.t) {
		t.Errorf("join tally differs from its members'")
	}
}

// TestShowResolvesBack: across spaces, with renames, removals, true
// collisions and spaces leaving and joining again, every shown form reads
// back as its entry alone, and so does a shown prefix alone.
func TestShowResolvesBack(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	east, west := NewIndex(Config{}), NewIndex(Config{})
	j := NewJoin()
	for _, s := range []struct {
		l  string
		ix *Index
	}{{"east", east}, {"west", west}} {
		if err := j.Add(s.l, s.ix); err != nil {
			t.Fatal(err)
		}
	}
	type live struct {
		label string
		e     Entry
	}
	index := map[string]*Index{"east": east, "west": west}
	var alive []live
	now := t0
	for step := range 3000 {
		now = now.Add(time.Minute)
		switch {
		case len(alive) > 0 && r.IntN(3) == 0:
			i := r.IntN(len(alive))
			if err := index[alive[i].label].Remove(alive[i].e.ID, now); err != nil {
				t.Fatal(err)
			}
			alive = slices.Delete(alive, i, i+1)
		case len(alive) > 0 && r.IntN(5) == 0:
			i := r.IntN(len(alive))
			name := []string{"shell", "work", "build"}[r.IntN(3)]
			if err := index[alive[i].label].Rename(alive[i].e.ID, name); err != nil {
				t.Fatal(err)
			}
			alive[i].e.Name = name
		case r.IntN(8) == 0:
			// west hands out ids out of touch with east: they may
			// collide with east's, word and id.
			e, err := west.New(now, r)
			if err != nil {
				t.Fatal(err)
			}
			alive = append(alive, live{"west", e})
		case r.IntN(10) == 0 && len(alive) > 0:
			// A true collision: west takes an id east has.
			i := r.IntN(len(alive))
			if alive[i].label != "east" {
				continue
			}
			if err := west.Add(Entry{ID: alive[i].e.ID}); err != nil {
				continue
			}
			got, _ := west.Get(alive[i].e.ID)
			alive = append(alive, live{"west", got})
		case r.IntN(40) == 0:
			// west leaves and joins again.
			if err := j.Remove("west"); err != nil {
				t.Fatal(err)
			}
			if err := j.Add("west", west); err != nil {
				t.Fatal(err)
			}
		default:
			e, err := j.New("east", now, r)
			if err != nil {
				t.Fatal(err)
			}
			alive = append(alive, live{"east", e})
		}
		if step%50 != 0 {
			continue
		}
		checkJoin(t, j)
		for _, l := range alive {
			s, ok := j.Show(l.label, l.e.ID)
			if !ok {
				t.Fatalf("%s:%s not shown", l.label, l.e.ID)
			}
			if !joinResolvesTo(j, Format(s), l.label, l.e) {
				t.Fatalf("step %d: %q resolves to %v, not %s:%s", step, Format(s), j.Resolve(Format(s)), l.label, l.e.ID)
			}
			if s.Prefix != "" && s.Space == "" && !joinResolvesTo(j, s.Prefix, l.label, l.e) {
				t.Fatalf("step %d: prefix %q alone resolves to %v, not %s", step, s.Prefix, j.Resolve(s.Prefix), l.e.ID)
			}
			if !joinResolvesTo(j, l.label+":"+l.e.ID, l.label, l.e) {
				t.Fatalf("full id %s:%s doesn't resolve", l.label, l.e.ID)
			}
			// Each index alone agrees with itself too.
			own, _ := index[l.label].Show(l.e.ID)
			if !resolvesTo(index[l.label], Format(own), l.e) {
				t.Fatalf("step %d: %q alone in %s doesn't resolve", step, Format(own), l.label)
			}
		}
	}
}

func TestJoinForms(t *testing.T) {
	east, west, north := NewIndex(Config{}), NewIndex(Config{}), NewIndex(Config{})
	j := NewJoin()
	for _, e := range []struct {
		ix *Index
		e  Entry
	}{
		{east, Entry{ID: "t6zsf"}},                // tiger
		{west, Entry{ID: "t6zsf"}},                // the same id, out of touch
		{north, Entry{ID: "t6zsf", Name: "kite"}}, // the same id, another name
		{east, Entry{ID: "a4m10"}},                // amber
		{west, Entry{ID: "a9t10"}},                // amber too
	} {
		if err := e.ix.Add(e.e); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []string{"east", "west", "north"} {
		ix := map[string]*Index{"east": east, "west": west, "north": north}[l]
		if err := j.Add(l, ix); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ label, id, want string }{
		{"east", "t6zsf", "east:tiger"},
		{"west", "t6zsf", "west:tiger"},
		{"north", "t6zsf", "kite"},
		{"east", "a4m10", "amber a4"},
		{"west", "a9t10", "amber a9"},
	} {
		if s, _ := j.Show(tc.label, tc.id); Format(s) != tc.want {
			t.Errorf("%s:%s shows %q, want %q", tc.label, tc.id, Format(s), tc.want)
		}
	}
	if got := j.Resolve("t6zsf"); len(got) != 3 {
		t.Errorf("the bare id should match 3, got %v", got)
	}
	if got := j.Labels(); !slices.Equal(got, []string{"east", "north", "west"}) {
		t.Errorf("labels %v", got)
	}
	if j.Add("east", NewIndex(Config{})) == nil || j.Add("south", east) == nil || j.Add("a:b", NewIndex(Config{})) == nil {
		t.Error("a taken label, a joined index or a bad label was accepted")
	}
	// north leaves: the bare tigers still clash, kite is gone.
	if err := j.Remove("north"); err != nil {
		t.Fatal(err)
	}
	if got := j.Resolve("kite"); got != nil {
		t.Errorf("kite after north left: %v", got)
	}
	// west leaves: east's tiger and amber are alone again.
	if err := j.Remove("west"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, want string }{{"t6zsf", "tiger"}, {"a4m10", "amber"}} {
		if s, _ := j.Show("east", tc.id); Format(s) != tc.want {
			t.Errorf("east:%s shows %q after west left, want %q", tc.id, Format(s), tc.want)
		}
	}
	if j.Remove("west") == nil {
		t.Error("west removed twice")
	}
	checkJoin(t, j)
	// west carries on alone, and no longer tells the join.
	if err := west.Rename("a9t10", "plum"); err != nil {
		t.Fatal(err)
	}
	if len(west.joins) != 0 {
		t.Error("west still points at the join")
	}
	checkJoin(t, j)
}

// TestJoinNewAvoidsOtherSpaces: an id handed out through a join is unused
// in every space, and so is its word.
func TestJoinNewAvoidsOtherSpaces(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	east, west := NewIndex(Config{}), NewIndex(Config{})
	for range 300 {
		if _, err := west.New(t0, r); err != nil {
			t.Fatal(err)
		}
	}
	j := NewJoin()
	_ = j.Add("east", east)
	_ = j.Add("west", west)
	for range 300 {
		e, err := j.New("east", t0, r)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := west.Get(e.ID); ok {
			t.Fatalf("%s is west's", e.ID)
		}
		if got := west.Resolve(e.Name); len(got) > 0 && got[0].Name == e.Name {
			t.Fatalf("word %s is west's", e.Name)
		}
	}
	if _, err := j.New("south", t0, r); err == nil {
		t.Error("New in a space the join hasn't")
	}
}

// TestJoinConcurrent: spaces join and leave while their indexes change
// and readers show and resolve, from many goroutines. Run with -race.
func TestJoinConcurrent(t *testing.T) {
	j := NewJoin()
	spaces := make([]*Index, 4)
	for i := range spaces {
		spaces[i] = NewIndex(Config{})
	}
	if err := j.Add("s0", spaces[0]); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func() { // writers: each its own space, half through the join
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(g), 1))
			ix := spaces[g]
			var ids []string
			for i := range 300 {
				now := t0.Add(time.Duration(i) * time.Minute)
				var e Entry
				var err error
				if g == 0 {
					e, err = j.New("s0", now, r)
				} else {
					e, err = ix.New(now, r)
				}
				if err != nil {
					t.Error(err)
					return
				}
				ids = append(ids, e.ID)
				if r.IntN(3) == 0 {
					k := r.IntN(len(ids))
					_ = ix.Remove(ids[k], now)
					ids = slices.Delete(ids, k, k+1)
				}
				if r.IntN(5) == 0 && len(ids) > 0 {
					_ = ix.Rename(ids[r.IntN(len(ids))], "same")
				}
			}
		}()
	}
	for g := 1; g < 4; g++ {
		wg.Add(1)
		go func() { // membership: spaces join and leave
			defer wg.Done()
			label := fmt.Sprintf("s%d", g)
			for range 100 {
				_ = j.Add(label, spaces[g])
				_ = j.Remove(label)
			}
			_ = j.Add(label, spaces[g])
		}()
	}
	for range 2 {
		wg.Add(1)
		go func() { // readers
			defer wg.Done()
			for range 300 {
				for _, m := range j.Entries() {
					if s, ok := j.Show(m.Space, m.Entry.ID); ok {
						_ = j.Resolve(Format(s))
					}
				}
			}
		}()
	}
	wg.Wait()
	checkJoin(t, j)
	if got := len(j.Labels()); got != 4 {
		t.Errorf("%d spaces at the end, want 4", got)
	}
}

// FuzzInput: nothing a person types makes an index or a join panic, and a
// name it accepts keeps Show and Resolve in agreement.
func FuzzInput(f *testing.F) {
	for _, s := range []string{"", "amber", "amber k", "east:amber k", "a", ":", " : ", "jk3mz", "ёлка", "\xff", "a:b:c"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		east, west := NewIndex(Config{}), NewIndex(Config{})
		j := NewJoin()
		_ = j.Add("east", east)
		_ = j.Add(s, west)
		r := rand.New(rand.NewPCG(1, 1))
		var made []Entry
		for range 8 {
			e, err := j.New("east", t0, r)
			if err != nil {
				t.Fatal(err)
			}
			made = append(made, e)
		}
		_ = east.Resolve(s)
		_ = j.Resolve(s)
		_ = east.Add(Entry{ID: s})
		_ = west.Add(Entry{ID: made[2].ID, Name: s})
		_, _ = east.DefaultName(s)
		_, _ = j.Show(s, made[2].ID)
		_ = QWERTY.Cost(s)
		_ = Distance(s, "amber")
		if err := east.Rename(made[0].ID, s); err != nil {
			if ValidName(s) {
				t.Fatalf("Rename refused the valid name %q: %v", s, err)
			}
			return
		}
		_ = east.Rename(made[1].ID, s)
		for _, m := range j.Entries() {
			sh, _ := j.Show(m.Space, m.Entry.ID)
			if !joinResolvesTo(j, Format(sh), m.Space, m.Entry) {
				t.Fatalf("name %q: %q resolves to %v, not %s:%s", s, Format(sh), j.Resolve(Format(sh)), m.Space, m.Entry.ID)
			}
		}
		checkJoin(t, j)
	})
}
