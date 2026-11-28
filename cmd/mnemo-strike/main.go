// Command mnemo-strike is a typing game on mnemo's handles, for a hotty
// terminal. Aliens fall; each is a resource of a mnemo index, and its label
// highlights the part you have to type to pick it out.
//
//   - names: the alien's name, or its shortest unambiguous form ("amber k");
//     type enough of it and press enter, as a command reads a handle.
//
//   - ids: the id after a kind letter ("pk3mzq"); type the kind letter and the
//     start no other alien of the kind shares, and it fires by itself.
//
// Esc pauses. Sound plays on the machine the game runs on, through the
// first of pw-cat, paplay, aplay or sox's play it finds.
//
//	go run . [-mode names|ids] [-mute] [-bot] [-seed n]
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
	mode := flag.String("mode", Names, "names or ids")
	level := flag.String("level", "normal", "easy, normal or hard")
	mute := flag.Bool("mute", false, "start with the sound off (m while paused turns it on)")
	flag.Parse()

	g := newGame(*seed, *mode, time.Now)
	for i, l := range levels {
		if l.Name == *level {
			g.Level = i
			g.reset()
		}
	}
	sfx, stopSound := newSound(*mute)
	defer stopSound()
	g.sfx, g.Muted = sfx, sfx.isMuted()
	if *bot {
		g.bot, g.Started, g.botReact, g.botKey = true, true, *react, *keyGap
	}
	s := surf.New("mnemo-strike", Page(g), css)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.quit = cancel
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
