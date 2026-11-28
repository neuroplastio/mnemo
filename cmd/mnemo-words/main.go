// mnemo-words builds a word list from a source list.
//
//	mnemo-words -source eff_large_wordlist.txt -size 1024 > words/v1.txt
//
// The source is one word per line; a leading column of dice digits, as in
// the EFF lists, is skipped. A word is kept if it is 3 to -max letters of a–z,
// not blocked and not reserved. Then one word per 3-letter prefix is kept,
// the cheapest to type, and words are taken cheapest first while each is
// at least 2 edits from every word already taken, until the list has size
// words. The list is written in alphabetical order.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"neuroplast.io/mnemo"
)

func main() {
	source := flag.String("source", "", "source word list")
	block := flag.String("block", "words/blocklist.txt", "blocked words; a line starting with ~ blocks every word containing it")
	reserved := flag.String("reserved", "words/reserved.txt", "reserved words")
	size := flag.Int("size", 1024, "words in the list, a power of two")
	maxLen := flag.Int("max", 8, "longest word")
	flag.Parse()
	if err := run(*source, *block, *reserved, *size, *maxLen); err != nil {
		fmt.Fprintln(os.Stderr, "mnemo-words:", err)
		os.Exit(1)
	}
}

func run(source, blockPath, reservedPath string, size, maxLen int) error {
	src, err := readWords(source)
	if err != nil {
		return err
	}
	block, err := readWords(blockPath)
	if err != nil {
		return err
	}
	reserved, err := readWords(reservedPath)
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
	best := map[string]string{}
	for _, w := range src {
		if len(w) < 3 || len(w) > maxLen || strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") != "" || exact[w] || hasRoot(w, roots) {
			continue
		}
		p := w[:3]
		if b, ok := best[p]; !ok || cost(w) < cost(b) || cost(w) == cost(b) && w < b {
			best[p] = w
		}
	}
	pool := make([]string, 0, len(best))
	for _, w := range best {
		pool = append(pool, w)
	}
	sort.Slice(pool, func(i, j int) bool {
		ci, cj := cost(pool[i]), cost(pool[j])
		return ci < cj || ci == cj && pool[i] < pool[j]
	})
	var list []string
	for _, w := range pool {
		if len(list) == size {
			break
		}
		near := false
		for _, t := range list {
			if editDistance(w, t) < 2 {
				near = true
				break
			}
		}
		if !near {
			list = append(list, w)
		}
	}
	if len(list) < size {
		return fmt.Errorf("only %d words pass, of %d asked", len(list), size)
	}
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

// cost is the word's typing cost, with 3-letter words charged one more
// key for being less distinct.
func cost(w string) float64 {
	c := mnemo.QWERTY.Cost(w)
	if len(w) == 3 {
		c++
	}
	return c
}

func hasRoot(w string, roots []string) bool {
	for _, r := range roots {
		if strings.Contains(w, r) {
			return true
		}
	}
	return false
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

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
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
