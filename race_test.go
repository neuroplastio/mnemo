package mnemo

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

// TestRaceAll calls every exported method at once, for the race detector:
// writers on three indexes, through themselves and through two joins that
// share them; spaces leaving and joining; readers of both joins; and a
// fresh word list, so its neighbours are built under contention. Each
// goroutine has its own random source, as New asks.
func TestRaceAll(t *testing.T) {
	ws, _ := NewWords("x", Words1.List()) // fresh, so nearOnce runs under contention
	ixs := make([]*Index, 3)
	for i := range ixs {
		ixs[i] = NewIndex(Config{Words: ws})
	}
	j1, j2 := NewJoin(), NewJoin()
	for i, ix := range ixs {
		_ = j1.Add(fmt.Sprint("a", i), ix)
		_ = j2.Add(fmt.Sprint("b", i), ix)
	}
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(g), 9))
			ix := ixs[g%3]
			for i := range 200 {
				now := t0.Add(time.Duration(i) * time.Minute)
				var e Entry
				var err error
				switch g % 3 {
				case 0:
					e, err = ix.New(now, r)
				case 1:
					e, err = j1.New(fmt.Sprint("a", g%3), now, r)
				default:
					e, err = j2.New(fmt.Sprint("b", g%3), now, r)
				}
				if errors.Is(err, ErrMissing) { // the space left that join for now
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				_ = ix.Rename(e.ID, "same")
				_, _ = ix.Show(e.ID)
				_ = ix.Resolve("same")
				_, _ = ix.Get(e.ID)
				_ = ix.Len()
				_, _ = ix.DefaultName(e.ID)
				if i%3 == 0 {
					_ = ix.Remove(e.ID, now)
				}
				for _, f := range ix.Freed() {
					ix.AddFreed(f)
				}
				_ = ix.Entries()
				_ = ws.ForID(e.ID)
				_ = ws.neighbours(e.Name)
				_ = QWERTY.Cost(e.ID)
			}
		}()
	}
	for g := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j := []*Join{j1, j2}[g]
			p := []string{"a", "b"}[g]
			for range 100 {
				_ = j.Remove(p + "1")
				_ = j.Add(p+"1", ixs[1])
				for _, m := range j.Entries() {
					if s, ok := j.Show(m.Space, m.Entry.ID); ok {
						_ = j.Resolve(Format(s))
					}
					_, _ = j.Get(m.Space, m.Entry.ID)
				}
				_ = j.Labels()
			}
		}()
	}
	wg.Wait()
	checkJoin(t, j1)
	checkJoin(t, j2)
}
