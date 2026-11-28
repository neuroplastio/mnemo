package mnemo

import (
	"flag"
	"os"
	"slices"
	"testing"
)

var updateNear = flag.Bool("update-near", false, "rewrite words/v1.near from words/v1.txt")

// encodeNear writes a table of neighbours as words1Near holds it.
func encodeNear(near [][]int32) []byte {
	var out []byte
	for i, ns := range near {
		for _, j := range ns {
			if int(j) > i {
				out = append(out, byte(i), byte(i>>8), byte(j), byte(j>>8))
			}
		}
	}
	return out
}

// TestWords1Near holds the shipped table to the one buildNear makes from
// the list, and checks Words1 reads it rather than building its own.
func TestWords1Near(t *testing.T) {
	built, _ := NewWords("1", Words1.List())
	built.nearOnce.Do(built.buildNear)
	want := encodeNear(built.near)
	if *updateNear {
		if err := os.WriteFile("words/v1.near", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if string(want) != words1Near {
		t.Fatal("words/v1.near doesn't match words/v1.txt: run go test -run TestWords1Near -update-near")
	}
	shipped, ok := nearFromPairs(Words1.Len(), words1Near)
	if !ok {
		t.Fatal("words/v1.near doesn't read")
	}
	for i := range built.near {
		if !slices.Equal(shipped[i], built.near[i]) {
			t.Fatalf("%s: shipped neighbours %v, built %v", Words1.list[i], shipped[i], built.near[i])
		}
	}
	if Words1.nearPairs != words1Near {
		t.Fatal("Words1 doesn't carry its shipped table")
	}
}

// TestNearFromPairsRefuses checks a table that doesn't fit its list is
// refused, so the list's own is built instead.
func TestNearFromPairsRefuses(t *testing.T) {
	for _, pairs := range []string{"", "\x00", "\x01\x00\x00\x00", "\x00\x00\x00\x00", "\x00\x00\x04\x00"} {
		if _, ok := nearFromPairs(4, pairs); ok {
			t.Errorf("nearFromPairs(4, %q) read", pairs)
		}
	}
	if near, ok := nearFromPairs(4, "\x00\x00\x03\x00"); !ok || !slices.Equal(near[0], []int32{3}) || !slices.Equal(near[3], []int32{0}) {
		t.Errorf("nearFromPairs(4, 0–3) = %v, %v", near, ok)
	}
}
