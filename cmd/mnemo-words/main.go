// mnemo-words builds a word list from published word norms.
//
//	mnemo-words -conc conc.xlsx -known prevalence.xlsx -vars variables.xlsx \
//	    -cmudict cmudict.dict > words/v1.txt
//
// The sources:
//   - -conc: Brysbaert, Warriner & Kuperman 2014, concreteness ratings
//     (Word, Bigram, Conc.M, SUBTLEX);
//   - -known: Brysbaert et al. 2019, word prevalence (Word, Pknown);
//   - -vars: the same paper's word variables (Word, Lemma);
//   - -cmudict: the CMU Pronouncing Dictionary.
//
// A word is a candidate if it is -min to -max letters of a–z, a single
// word with a pronunciation, not blocked or reserved, its own lemma, at
// least -concmin concrete, known to
// at least -pknown of people, and between -zipfmin and -zipfmax in
// frequency. Plurals and past forms of any rated word are dropped, and -ing
// forms of another candidate. Candidates are taken most memorable first (Zipf plus
// concreteness above 3) while each is at least 2 edits (Damerau, OSA) from
// every word already taken and sounds like none of them, until the list has
// -size words. The list is written in alphabetical order.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"neuroplast.io/mnemo"
)

type opts struct {
	conc, known, vars, cmudict, block, reserved, why string
	size, minLen, maxLen                             int
	concMin, pknown, zipfMin, zipfMax                float64
}

func main() {
	var o opts
	flag.StringVar(&o.conc, "conc", "", "concreteness ratings, xlsx")
	flag.StringVar(&o.known, "known", "", "word prevalence, xlsx")
	flag.StringVar(&o.vars, "vars", "", "word variables with lemmas, xlsx")
	flag.StringVar(&o.cmudict, "cmudict", "", "CMU Pronouncing Dictionary")
	flag.StringVar(&o.block, "block", "words/blocklist.txt,words/ldnoobw-en.txt", "blocked words, comma-separated files; a line starting with ~ blocks every word containing it")
	flag.StringVar(&o.reserved, "reserved", "words/reserved.txt", "reserved words")
	flag.StringVar(&o.why, "why", "", "write each passing-threshold word left out, and why, to this file")
	flag.IntVar(&o.size, "size", 2048, "words in the list, a power of two")
	flag.IntVar(&o.minLen, "min", 4, "shortest word")
	flag.IntVar(&o.maxLen, "max", 8, "longest word")
	flag.Float64Var(&o.concMin, "concmin", 3.5, "least concreteness, 1 to 5")
	flag.Float64Var(&o.pknown, "pknown", 0.95, "least share of people who know the word")
	flag.Float64Var(&o.zipfMin, "zipfmin", 3.0, "least SUBTLEX Zipf frequency")
	flag.Float64Var(&o.zipfMax, "zipfmax", 6.0, "most SUBTLEX Zipf frequency")
	flag.Parse()
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "mnemo-words:", err)
		os.Exit(1)
	}
}

type cand struct {
	word  string
	score float64
	prons []string
}

func run(o opts) error {
	conc, err := readSheet(o.conc)
	if err != nil {
		return err
	}
	known, err := readSheet(o.known)
	if err != nil {
		return err
	}
	vars, err := readSheet(o.vars)
	if err != nil {
		return err
	}
	prons, err := readCMU(o.cmudict)
	if err != nil {
		return err
	}
	var block []string
	for _, path := range strings.Split(o.block, ",") {
		b, err := readWords(path)
		if err != nil {
			return err
		}
		block = append(block, b...)
	}
	reserved, err := readWords(o.reserved)
	if err != nil {
		return err
	}
	exact := map[string]bool{}
	var roots []string
	for _, b := range block {
		if r, ok := strings.CutPrefix(b, "~"); ok {
			roots = append(roots, r)
		} else {
			exact[b] = true
		}
	}
	for _, r := range reserved {
		exact[r] = true
	}
	pknown := map[string]float64{}
	for _, r := range known {
		if p, err := strconv.ParseFloat(r["Pknown"], 64); err == nil {
			pknown[r["Word"]] = p
		}
	}
	lemma := map[string]string{}
	for _, r := range vars {
		lemma[r["Word"]] = r["Lemma"]
	}

	known1 := map[string]bool{}
	for _, r := range conc {
		known1[r["Word"]] = true
	}
	var why []string
	drop := func(w, reason string) { why = append(why, w+"\t"+reason) }
	byWord := map[string]*cand{}
	for _, r := range conc {
		w := r["Word"]
		if r["Bigram"] != "0" || len(w) < o.minLen || len(w) > o.maxLen ||
			strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") != "" {
			continue
		}
		cm, err1 := strconv.ParseFloat(r["Conc.M"], 64)
		sub, err2 := strconv.ParseFloat(r["SUBTLEX"], 64)
		if err1 != nil || err2 != nil || cm < o.concMin || pknown[w] < o.pknown {
			continue
		}
		zipf := math.Log10((sub+1)/51) + 3
		if zipf < o.zipfMin || zipf > o.zipfMax {
			continue
		}
		switch {
		case exact[w]:
			drop(w, "blocked or reserved")
		case hasRoot(w, roots):
			drop(w, "contains a blocked root")
		case len(prons[w]) == 0:
			drop(w, "no pronunciation")
		case lemma[w] != "" && lemma[w] != w:
			drop(w, "not its own lemma: "+lemma[w])
		case inflected(w, known1):
			drop(w, "plural or past form")
		default:
			byWord[w] = &cand{word: w, score: zipf + cm - 3, prons: prons[w]}
		}
	}
	var pool []*cand
	for w, c := range byWord {
		if gerund(w, byWord) {
			drop(w, "-ing form of another candidate")
			continue
		}
		pool = append(pool, c)
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].score != pool[j].score {
			return pool[i].score > pool[j].score
		}
		return pool[i].word < pool[j].word
	})

	var list []string
	sounds := map[string]bool{}
	for _, c := range pool {
		if len(list) == o.size {
			break
		}
		if anySound(c.prons, sounds) {
			drop(c.word, "sounds like a word taken")
			continue
		}
		if t := near(c.word, list); t != "" {
			drop(c.word, "one edit from "+t)
			continue
		}
		list = append(list, c.word)
		for _, p := range c.prons {
			sounds[p] = true
		}
	}
	if o.why != "" {
		sort.Strings(why)
		if err := os.WriteFile(o.why, []byte(strings.Join(why, "\n")+"\n"), 0o644); err != nil {
			return err
		}
	}
	if len(list) < o.size {
		return fmt.Errorf("only %d words pass, of %d asked (%d candidates)", len(list), o.size, len(pool))
	}
	fmt.Fprintf(os.Stderr, "mnemo-words: %d candidates; last taken %q\n", len(pool), list[len(list)-1])
	sort.Strings(list)
	if _, err := mnemo.NewWords("check", list); err != nil {
		return err
	}
	out := bufio.NewWriter(os.Stdout)
	for _, w := range list {
		fmt.Fprintln(out, w)
	}
	return out.Flush()
}

// irregular are past forms the suffix rules miss.
var irregular = map[string]bool{
	"awoke": true, "wept": true, "shook": true, "eaten": true, "fallen": true,
	"written": true, "broken": true, "frozen": true, "swollen": true,
	"sewn": true, "burnt": true, "tied": true, "tying": true, "stuck": true,
	"fried": true, "untied": true, "dying": true, "lying": true,
}

// inflected reports whether w is a plural or past form of a word in
// words: "dogs", "boxes", "cherries", "armed", "dragged".
func inflected(w string, words map[string]bool) bool {
	if irregular[w] {
		return true
	}
	for _, suf := range []string{"s", "es", "ed"} {
		if stem, ok := strings.CutSuffix(w, suf); ok && words[stem] {
			return true
		}
	}
	if stem, ok := strings.CutSuffix(w, "ed"); ok && words[stem+"e"] {
		return true
	}
	if stem, ok := strings.CutSuffix(w, "ies"); ok && words[stem+"y"] {
		return true
	}
	if stem, ok := strings.CutSuffix(w, "ied"); ok && words[stem+"y"] {
		return true
	}
	if stem, ok := strings.CutSuffix(w, "ves"); ok && (words[stem+"f"] || words[stem+"fe"]) {
		return true
	}
	if stem, ok := strings.CutSuffix(w, "ed"); ok && len(stem) > 2 && stem[len(stem)-1] == stem[len(stem)-2] && words[stem[:len(stem)-1]] {
		return true
	}
	return false
}

// gerund reports whether w is the -ing form of another candidate:
// "bowling" of "bowl", "skating" of "skate", "digging" of "dig".
func gerund(w string, cands map[string]*cand) bool {
	stem, ok := strings.CutSuffix(w, "ing")
	if !ok {
		return false
	}
	if cands[stem] != nil || cands[stem+"e"] != nil {
		return true
	}
	n := len(stem)
	return n > 2 && stem[n-1] == stem[n-2] && cands[stem[:n-1]] != nil
}

func near(w string, list []string) string {
	for _, t := range list {
		if mnemo.Distance(w, t) < 2 {
			return t
		}
	}
	return ""
}

func anySound(prons []string, sounds map[string]bool) bool {
	for _, p := range prons {
		if sounds[p] {
			return true
		}
	}
	return false
}

func hasRoot(w string, roots []string) bool {
	for _, r := range roots {
		if strings.Contains(w, r) {
			return true
		}
	}
	return false
}

// readCMU reads each word's pronunciations, stress marks dropped.
func readCMU(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string][]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		w := fields[0]
		if i := strings.IndexByte(w, '('); i > 0 {
			w = w[:i]
		}
		ph := make([]string, len(fields)-1)
		for i, p := range fields[1:] {
			ph[i] = strings.TrimRight(p, "012")
		}
		out[w] = append(out[w], strings.Join(ph, " "))
	}
	return out, sc.Err()
}

func readWords(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		out = append(out, strings.ToLower(fields[len(fields)-1]))
	}
	return out, sc.Err()
}
