package mnemo_test

import (
	"fmt"
	"math/rand/v2"
	"time"

	"neuroplast.io/mnemo"
)

// The examples follow the design's, E1 to E6. Their ids are chosen so that
// each id's default word is the name it carries.

var now = time.Date(2026, 11, 28, 14, 2, 0, 0, time.UTC)

func show(ix *mnemo.Index, id string) string {
	s, _ := ix.Show(id)
	return mnemo.Format(s)
}

// A first resource is shown as its word alone, and any prefix of the word
// reads back (E1).
func Example() {
	ix := mnemo.NewIndex(mnemo.Config{})
	rng := rand.New(rand.NewPCG(1, 1))

	e, err := ix.New(now, rng)
	if err != nil {
		panic(err)
	}
	fmt.Println(e.ID, e.Name)
	fmt.Println(show(ix, e.ID))
	fmt.Println(ix.Resolve(e.Name[:2]))
	// Output:
	// kjk5q novelist
	// novelist
	// [{kjk5q novelist}]
}

// Six new resources get six unused words, no two of them sharing their
// first three letters or within 2 edits, so each is shown as its word
// alone. Their ids start on the home row, so a prefix, if one is ever
// needed, is short and cheap to type (E2).
func ExampleIndex_New() {
	ix := mnemo.NewIndex(mnemo.Config{})
	rng := rand.New(rand.NewPCG(2, 2))
	for range 6 {
		e, err := ix.New(now, rng)
		if err != nil {
			panic(err)
		}
		fmt.Println(e.ID, show(ix, e.ID))
	}
	// Output:
	// fh30b live
	// kqqz9 worker
	// jk9hc sheriff
	// d8skd snapshot
	// ga7wv vendor
	// hvns9 throttle
}

// Two resources a person names the same keep their ids apart: each is
// shown with the shortest prefix that tells it from the other, and the
// shared name alone is refused, listing what to type instead (E3).
func ExampleIndex_Rename() {
	ix := mnemo.NewIndex(mnemo.Config{})
	for _, id := range []string{"j7r9w", "d3wj1"} { // cedar and dove
		if err := ix.Add(mnemo.Entry{ID: id}); err != nil {
			panic(err)
		}
		if err := ix.Rename(id, "build"); err != nil {
			panic(err)
		}
	}
	matches := ix.Resolve("build")
	fmt.Println(len(matches), "match build:")
	for _, e := range matches {
		fmt.Println(show(ix, e.ID))
	}
	// Output:
	// 2 match build:
	// build d
	// build j
}

// A second space joins, another machine's say, with a resource of the
// same word. Both shown forms grow by the prefix that tells them apart;
// the ids don't change, and the word alone, from yesterday's message, is
// now refused rather than sent to the wrong one (E4).
func ExampleJoin() {
	east, west := mnemo.NewIndex(mnemo.Config{}), mnemo.NewIndex(mnemo.Config{})
	if err := east.Add(mnemo.Entry{ID: "a4m10"}); err != nil { // amber
		panic(err)
	}
	if err := west.Add(mnemo.Entry{ID: "a9t10"}); err != nil { // amber too
		panic(err)
	}
	all := mnemo.NewJoin()
	if err := all.Add("east", east); err != nil {
		panic(err)
	}
	s, _ := all.Show("east", "a4m10")
	fmt.Println(mnemo.Format(s))

	if err := all.Add("west", west); err != nil {
		panic(err)
	}
	for _, m := range all.Resolve("amber") {
		s, _ := all.Show(m.Space, m.Entry.ID)
		fmt.Println(m.Space, mnemo.Format(s))
	}

	// west leaves: east's amber is alone again.
	if err := all.Remove("west"); err != nil {
		panic(err)
	}
	s, _ = all.Show("east", "a4m10")
	fmt.Println(mnemo.Format(s))
	// Output:
	// amber
	// east amber a4
	// west amber a9
	// amber
}

// Only a true collision, the same id in two spaces, puts the label in
// front, and only while the name doesn't already tell them apart.
func ExampleJoin_Show() {
	all := mnemo.NewJoin()
	for _, s := range []struct {
		label string
		e     mnemo.Entry
	}{
		{"east", mnemo.Entry{ID: "t6zsf"}}, // tiger
		{"west", mnemo.Entry{ID: "t6zsf"}}, // the same id, handed out out of touch
		{"north", mnemo.Entry{ID: "t6zsf", Name: "kite"}},
	} {
		ix := mnemo.NewIndex(mnemo.Config{})
		if err := ix.Add(s.e); err != nil {
			panic(err)
		}
		if err := all.Add(s.label, ix); err != nil {
			panic(err)
		}
	}
	for _, l := range all.Labels() {
		s, _ := all.Show(l, "t6zsf")
		fmt.Println(mnemo.Format(s))
	}
	// Output:
	// east:tiger
	// kite
	// west:tiger
}

// New through a join hands out an id in one space, ranked against all of
// them: its word is unused in every space.
func ExampleJoin_New() {
	east, west := mnemo.NewIndex(mnemo.Config{}), mnemo.NewIndex(mnemo.Config{})
	if err := west.Add(mnemo.Entry{ID: "kjk5q"}); err != nil { // novelist
		panic(err)
	}
	all := mnemo.NewJoin()
	_ = all.Add("east", east)
	_ = all.Add("west", west)

	// The seed of Example, which alone hands out kjk5q, novelist.
	e, err := all.New("east", now, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		panic(err)
	}
	fmt.Println(e.ID, e.Name)
	fmt.Println(len(all.Resolve(e.Name)), "match", e.Name)
	// Output:
	// d4xn2 squash
	// 1 match squash
}

// Remove frees the id at once, but its word goes to the back of the
// queue: a new resource made two hours later gets another word, and a
// message saying "amber" reaches nothing instead of the new resource
// (E5). The program saves Freed and gives it back after a restart.
func ExampleIndex_Remove() {
	ix := mnemo.NewIndex(mnemo.Config{})
	if err := ix.Add(mnemo.Entry{ID: "a4m10"}); err != nil { // amber
		panic(err)
	}
	if err := ix.Remove("a4m10", now); err != nil {
		panic(err)
	}
	saved := ix.Freed()
	fmt.Println(saved)

	// A restart: the program loads its entries and its freed records.
	ix = mnemo.NewIndex(mnemo.Config{})
	for _, f := range saved {
		ix.AddFreed(f)
	}
	rng := rand.New(rand.NewPCG(5, 5))
	for range 200 {
		e, err := ix.New(now.Add(2*time.Hour), rng)
		if err != nil {
			panic(err)
		}
		if e.Name == "amber" {
			fmt.Println("amber came back")
		}
	}
	fmt.Println(len(ix.Resolve("amber")), "match amber")
	// Output:
	// [{amber  2026-11-28 14:02:00 +0000 UTC}]
	// 0 match amber
}

// Resolve reads every form Show writes, and a unique prefix of a name or
// an id.
func ExampleIndex_Resolve() {
	ix := mnemo.NewIndex(mnemo.Config{})
	for _, id := range []string{"a4m10", "j7r9w", "f2jp2", "s9gt7", "d3wj1", "k8pyf"} {
		if err := ix.Add(mnemo.Entry{ID: id}); err != nil {
			panic(err)
		}
	}
	for _, in := range []string{"kite", "ki", "Harp", "f2", "d3wj1", "c", "zebra"} {
		fmt.Printf("%-6s %v\n", in, ix.Resolve(in))
	}
	// Output:
	// kite   [{k8pyf kite}]
	// ki     [{k8pyf kite}]
	// Harp   [{s9gt7 harp}]
	// f2     [{f2jp2 flint}]
	// d3wj1  [{d3wj1 dove}]
	// c      [{j7r9w cedar}]
	// zebra  []
}

// The list keeps every word 2 edits from every other, so amber and
// ambler can't both be on it, while cedar and cider can. The generator
// keeps live words 3 edits apart, so a typo never lands between two
// (E6).
func ExampleDistance() {
	fmt.Println(mnemo.Distance("amber", "ambler"))
	fmt.Println(mnemo.Distance("cedar", "cider"))
	fmt.Println(mnemo.Distance("amber", "ambre")) // a swap is one slip
	// Output:
	// 1
	// 2
	// 1
}

func ExampleFormat() {
	fmt.Println(mnemo.Format(mnemo.Shown{Name: "amber"}))
	fmt.Println(mnemo.Format(mnemo.Shown{Name: "amber", Prefix: "pj"}))
	fmt.Println(mnemo.Format(mnemo.Shown{Space: "east", Name: "amber", Prefix: "pj"}))
	// Output:
	// amber
	// amber pj
	// east:amber pj
}

// An id is 5 characters of lowercase Crockford base32 with at least one
// digit. Input is read without case, so a name must not be shaped like an
// id in any case.
func ExampleValidID() {
	fmt.Println(mnemo.ValidID("jk3mz"), mnemo.ValidID("jkxmz"), mnemo.ValidID("JK3MZ"))
	fmt.Println(mnemo.IDShaped("JK3MZ"), mnemo.ValidName("JK3MZ"), mnemo.ValidName("build"))
	// Output:
	// true false false
	// true false true
}

// Typing cost is in keystroke equivalents. Switching hands is cheap, and
// one finger twice is the dearest pair: so with a Config.Lead of "t", the
// generator steers new ids away from prefixes starting f, r, g, v or b.
func ExampleLayout_Cost() {
	fmt.Printf("%.2f\n", mnemo.QWERTY.Cost("tj"))
	fmt.Printf("%.2f\n", mnemo.QWERTY.Cost("tf"))
	// Output:
	// 3.31
	// 8.31
}
