// Command mnemo-strike is a typing game on mnemo's handles, for a hotty
// terminal. Aliens fall; each is a resource of a mnemo index, shown in its
// shortest unambiguous form. Type its name, or just enough of it, and
// press enter: the input resolves the way a command's would, so a handle
// two aliens share is refused, and twins need the id tag after their name.
//
//	go run . [-bot] [-seed n]
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"time"

	"neuroplast.io/hotty-surf"
	"neuroplast.io/hotty-surf/surfapp"
)

//go:embed style.css
var css string

func main() {
	bot := flag.Bool("bot", false, "play by itself")
	react := flag.Duration("react", 3*time.Second, "how long an alien falls before the bot sees it")
	keyGap := flag.Duration("keygap", 180*time.Millisecond, "the bot's time between keys")
	seed := flag.Uint64("seed", uint64(time.Now().UnixNano()), "random seed")
	flag.Parse()

	g := newGame(*seed, time.Now)
	if *bot {
		g.bot, g.Started, g.botReact, g.botKey = true, true, *react, *keyGap
	}
	s := surf.New("mnemo-strike", Page(g), css)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.Do(g.tick)
			}
		}
	}()
	if err := surfapp.Run(ctx, s); err != nil {
		fmt.Fprintln(os.Stderr, "mnemo-strike:", err)
		os.Exit(1)
	}
	fmt.Printf("mnemo strike: score %d, wave %d, %d shot; %s\n", g.Score, g.Wave, g.Kills, g.efficiency())
}
