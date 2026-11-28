package main

import (
	"encoding/binary"
	"io"
	"math"
	"math/rand/v2"
	"os/exec"
	"sync"
	"time"
)

// Sound plays the game's effects on the machine the game runs on: a hotty
// host plays no audio, so the game mixes its own and pipes it, raw, into
// the first player it finds. With none, it stays silent.
//
// The mixer writes a few milliseconds ahead of the clock and no further,
// so an effect starts within that much of its event.
type sound struct {
	mu     sync.Mutex
	voices [][]float32
	muted  bool
	fx     map[string][]float32
}

const (
	rate    = 48000
	chunk   = rate / 200 // 5 ms
	aheadMS = 30
)

// players are tried in order: raw signed 16-bit mono at rate, from stdin.
var players = [][]string{
	{"pw-cat", "--playback", "--raw", "--format", "s16", "--rate", "48000", "--channels", "1", "--latency", "10ms", "-"},
	{"paplay", "--raw", "--format=s16le", "--rate=48000", "--channels=1", "--latency-msec=10"},
	{"aplay", "-q", "-t", "raw", "-f", "S16_LE", "-r", "48000", "-c", "1", "-B", "20000"},
	{"play", "-q", "-t", "raw", "-b", "16", "-e", "signed", "-r", "48000", "-c", "1", "-"},
}

// newSound starts a player and its mixer; nil if no player runs. stop ends
// both.
func newSound(muted bool) (s *sound, stop func()) {
	for _, p := range players {
		if _, err := exec.LookPath(p[0]); err != nil {
			continue
		}
		cmd := exec.Command(p[0], p[1:]...)
		w, err := cmd.StdinPipe()
		if err != nil {
			continue
		}
		if cmd.Start() != nil {
			continue
		}
		s := &sound{muted: muted, fx: effects()}
		done := make(chan struct{})
		go s.run(w, done)
		return s, func() {
			close(done)
			w.Close()
			cmd.Process.Kill()
			cmd.Wait()
		}
	}
	return nil, func() {}
}

// play starts an effect by name, over whatever is playing.
func (s *sound) play(name string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.muted || len(s.voices) > 12 {
		return
	}
	if v, ok := s.fx[name]; ok {
		s.voices = append(s.voices, v)
	}
}

func (s *sound) toggle() bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.muted = !s.muted
	s.voices = nil
	return s.muted
}

func (s *sound) isMuted() bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.muted
}

func (s *sound) run(w io.Writer, done <-chan struct{}) {
	buf := make([]byte, 2*chunk)
	mix := make([]float32, chunk)
	start := time.Now()
	written := 0
	t := time.NewTicker(5 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		want := int(time.Since(start).Seconds()*rate) + rate*aheadMS/1000
		if written < want-rate/5 { // fell behind (a stall): skip, don't burst
			written = want - rate*aheadMS/1000
		}
		for written < want {
			s.mix(mix)
			for i, v := range mix {
				binary.LittleEndian.PutUint16(buf[2*i:], uint16(int16(math.Tanh(float64(v))*30000)))
			}
			if _, err := w.Write(buf); err != nil {
				return
			}
			written += chunk
		}
	}
}

func (s *sound) mix(out []float32) {
	clear(out)
	s.mu.Lock()
	defer s.mu.Unlock()
	keep := s.voices[:0]
	for _, v := range s.voices {
		for i := range min(len(out), len(v)) {
			out[i] += v[i]
		}
		if len(v) > len(out) {
			keep = append(keep, v[len(out):])
		}
	}
	clear(s.voices[len(keep):])
	s.voices = keep
}

// effects synthesizes every effect once.
func effects() map[string][]float32 {
	r := rand.New(rand.NewPCG(1, 2))
	noise := func() float64 { return r.Float64()*2 - 1 }
	return map[string][]float32{
		// A laser: a square wave sweeping down.
		"shoot": synth(0.11, func(t, p float64) float64 {
			return 0.22 * sq(sweepPhase(t, 1800, 260, 0.11)) * (1 - p)
		}),
		// The hit: low-passed noise and a sinking thump.
		"boom": synth(0.32, lowpass(func(t, p float64) float64 {
			return (0.55*noise() + 0.5*math.Sin(sweepPhase(t, 140, 40, 0.32))) * math.Pow(1-p, 2.2)
		}, 0.18)),
		// A typed key that reaches nothing: a short low buzz.
		"miss": synth(0.13, func(t, p float64) float64 {
			return 0.18 * sq(2*math.Pi*110*t) * (1 - p) * (1 - p)
		}),
		// A handle that reaches several: two flat blips.
		"refused": synth(0.18, func(t, p float64) float64 {
			if p > 0.45 && p < 0.55 {
				return 0
			}
			return 0.14 * sq(2*math.Pi*196*t) * (1 - p)
		}),
		// An alien landed: a heavy falling thud.
		"landed": synth(0.55, lowpass(func(t, p float64) float64 {
			return (0.7*math.Sin(sweepPhase(t, 220, 35, 0.55)) + 0.35*noise()*(1-p)) * math.Pow(1-p, 1.5)
		}, 0.08)),
		"wave":     notes(0.09, 0.22, 660, 880, 1320),
		"start":    notes(0.07, 0.2, 523, 659, 784, 1047),
		"over":     notes(0.18, 0.25, 440, 349, 262, 196),
		"pause":    notes(0.06, 0.2, 880, 587),
		"resume":   notes(0.06, 0.2, 587, 880),
		"mute":     notes(0.05, 0.15, 440),
		"keyclick": synth(0.012, func(t, p float64) float64 { return 0.06 * noise() * (1 - p) }),
	}
}

func synth(secs float64, f func(t, p float64) float64) []float32 {
	n := int(secs * rate)
	out := make([]float32, n)
	for i := range out {
		t := float64(i) / rate
		v := f(t, t/secs)
		if i < 48 { // no click at the start
			v *= float64(i) / 48
		}
		out[i] = float32(v)
	}
	return out
}

// notes is a short tune of square-ish tones, each step secs long.
func notes(step, vol float64, hz ...float64) []float32 {
	total := step * float64(len(hz))
	return synth(total, func(t, _ float64) float64 {
		i := min(int(t/step), len(hz)-1)
		lt := t - float64(i)*step
		env := math.Exp(-lt / (step * 0.6))
		ph := 2 * math.Pi * hz[i] * t
		return vol * env * (0.7*math.Sin(ph) + 0.3*sq(ph))
	})
}

// sweepPhase is the phase at t of a tone sweeping exponentially from f0 to
// f1 over d seconds.
func sweepPhase(t, f0, f1, d float64) float64 {
	k := math.Log(f1/f0) / d
	return 2 * math.Pi * f0 * (math.Exp(k*t) - 1) / k
}

func sq(ph float64) float64 {
	if math.Sin(ph) >= 0 {
		return 1
	}
	return -1
}

// lowpass smooths f with a one-pole filter of coefficient a.
func lowpass(f func(t, p float64) float64, a float64) func(t, p float64) float64 {
	var y float64
	return func(t, p float64) float64 {
		y += a * (f(t, p) - y)
		return y * 1.8
	}
}
