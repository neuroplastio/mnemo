package mnemo

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

// The hot paths, at a steady size: each New is followed by a Remove.
// go test -run - -bench . -benchmem

func benchSpaces(b *testing.B, n int) (*Index, *Join, *rand.Rand) {
	r := rand.New(rand.NewPCG(1, 2))
	here, there := NewIndex(Config{}), NewIndex(Config{})
	for _, ix := range []*Index{here, there} {
		for range n {
			if _, err := ix.New(t0, r); err != nil {
				b.Fatal(err)
			}
		}
	}
	j := NewJoin()
	if err := j.Add("here", here); err != nil {
		b.Fatal(err)
	}
	if err := j.Add("there", there); err != nil {
		b.Fatal(err)
	}
	return here, j, r
}

func BenchmarkNew(b *testing.B) {
	now := t0.Add(30 * 24 * time.Hour)
	for _, n := range []int{10, 1000} {
		ix, j, r := benchSpaces(b, n)
		b.Run(fmt.Sprintf("Index/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e, err := ix.New(now, r)
				if err != nil {
					b.Fatal(err)
				}
				_ = ix.Remove(e.ID, now)
			}
		})
		b.Run(fmt.Sprintf("Join/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e, err := j.New("here", now, r)
				if err != nil {
					b.Fatal(err)
				}
				_ = ix.Remove(e.ID, now)
			}
		})
	}
}

func BenchmarkShow(b *testing.B) {
	ix, j, _ := benchSpaces(b, 1000)
	id := ix.Entries()[500].ID
	b.Run("Index", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = ix.Show(id)
		}
	})
	b.Run("Join", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = j.Show("here", id)
		}
	})
}
