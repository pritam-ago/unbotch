package checks

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
)

// Re is a pattern that costs almost nothing until it might match. The rules hold hundreds of them,
// and an error matches one or two: so each is compiled when it's first needed, and looks for a word
// it can't do without before it reads the whole output.
type Re struct {
	src  string
	once sync.Once
	need []string // one of these is in every match, in lower case; nil when there's no such word
	comp sync.Once
	re   *regexp.Regexp
}

// Rx makes one from a pattern written in the code. A mistake in it is found by TestPatternsCompile
// or at the first use, not at the start.
func Rx(pattern string) *Re { return &Re{src: pattern} }

var kept sync.Map // pattern to *Re

// Pat is Rx for a pattern written where it's used: the same pattern is made once.
func Pat(pattern string) *Re {
	if r, ok := kept.Load(pattern); ok {
		return r.(*Re)
	}
	r, _ := kept.LoadOrStore(pattern, Rx(pattern))
	return r.(*Re)
}

func (r *Re) String() string { return r.src }

// Regexp is the compiled pattern.
func (r *Re) Regexp() *regexp.Regexp {
	r.comp.Do(func() { r.re = regexp.MustCompile(r.src) })
	return r.re
}

// words are the ones May looks for.
func (r *Re) words() []string {
	r.once.Do(func() {
		if p, err := syntax.Parse(r.src, syntax.Perl); err == nil {
			r.need = needed(p)
		}
	})
	return r.need
}

// May says whether s could match: false is certain.
func (r *Re) May(s string) bool {
	need := r.words()
	if need == nil {
		return true
	}
	t := lower(s)
	for _, w := range need {
		if t.has(w) {
			return true
		}
	}
	return false
}

// InFile is May for a file that's read once: it isn't worth remembering.
func (r *Re) InFile(b []byte) bool {
	need := r.words()
	if need == nil {
		return true
	}
	low := bytes.ToLower(b)
	for _, w := range need {
		if bytes.Contains(low, []byte(w)) {
			return true
		}
	}
	return false
}

func (r *Re) MatchString(s string) bool { return r.May(s) && r.Regexp().MatchString(s) }

func (r *Re) FindString(s string) string {
	if !r.May(s) {
		return ""
	}
	return r.Regexp().FindString(s)
}

func (r *Re) FindStringIndex(s string) []int {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindStringIndex(s)
}

func (r *Re) FindStringSubmatch(s string) []string {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindStringSubmatch(s)
}

func (r *Re) FindStringSubmatchIndex(s string) []int {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindStringSubmatchIndex(s)
}

func (r *Re) FindAllString(s string, n int) []string {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindAllString(s, n)
}

func (r *Re) FindAllStringSubmatch(s string, n int) [][]string {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindAllStringSubmatch(s, n)
}

func (r *Re) ReplaceAllString(s, with string) string {
	if !r.May(s) {
		return s
	}
	return r.Regexp().ReplaceAllString(s, with)
}

func (r *Re) FindAllStringIndex(s string, n int) [][]int {
	if !r.May(s) {
		return nil
	}
	return r.Regexp().FindAllStringIndex(s, n)
}

func (r *Re) ReplaceAllStringFunc(s string, f func(string) string) string {
	if !r.May(s) {
		return s
	}
	return r.Regexp().ReplaceAllStringFunc(s, f)
}

// lowText is a text in lower case and, for a long one, which three letters in a row it has. A word
// with three others isn't in it, and that's known without reading the text again: so a thousand more
// rules cost next to nothing on a long log.
type lowText struct {
	src, low string
	threes   []uint64 // a bit for each three letters, or nil. Two can share a bit: then has reads the text
}

const (
	longText   = 4 << 10
	threesBits = 19 // 64 KB
)

func threesBit(a, b, c byte) uint32 {
	return (uint32(a) | uint32(b)<<8 | uint32(c)<<16) * 2654435761 >> (32 - threesBits)
}

func newLowText(s string) *lowText {
	t := &lowText{src: s, low: strings.ToLower(s)}
	if len(t.low) >= longText {
		t.threes = make([]uint64, 1<<threesBits/64)
		for i := 2; i < len(t.low); i++ {
			n := threesBit(t.low[i-2], t.low[i-1], t.low[i])
			t.threes[n/64] |= 1 << (n % 64)
		}
	}
	return t
}

// has says whether the text has w, which is in lower case.
func (t *lowText) has(w string) bool {
	if t.threes != nil {
		for i := 2; i < len(w); i++ {
			if n := threesBit(w[i-2], w[i-1], w[i]); t.threes[n/64]&(1<<(n%64)) == 0 {
				return false
			}
		}
	}
	return strings.Contains(t.low, w)
}

// lower makes a lowText, remembering the last few longer ones: hundreds of patterns are asked
// about the same output, one after the other.
func lower(s string) *lowText {
	if len(s) < 64 {
		return &lowText{low: strings.ToLower(s)}
	}
	lowMu.Lock()
	defer lowMu.Unlock()
	for _, t := range lows {
		if t != nil && len(t.src) == len(s) && t.src == s { // the same string in memory is equal at once
			return t
		}
	}
	t := newLowText(s)
	lows[lowNext] = t
	lowNext = (lowNext + 1) % len(lows)
	return t
}

var (
	lowMu   sync.Mutex
	lows    [4]*lowText
	lowNext int
)

// needed are words of which every match of p has at least one, in lower case: the longest ones p
// offers. It's nil when p has no word of 3 letters or more that a match can't do without.
func needed(p *syntax.Regexp) []string {
	switch p.Op {
	case syntax.OpLiteral:
		w := strings.ToLower(string(p.Rune))
		// Without case, k also matches the Kelvin sign and s the long s: nobody prints those.
		if len(w) < 3 {
			return nil
		}
		return []string{w}
	case syntax.OpCapture, syntax.OpPlus:
		return needed(p.Sub[0])
	case syntax.OpRepeat:
		if p.Min > 0 {
			return needed(p.Sub[0])
		}
	case syntax.OpConcat:
		var best []string
		for _, s := range p.Sub {
			if n := needed(s); n != nil && (best == nil || shortest(n) > shortest(best)) {
				best = n
			}
		}
		return best
	case syntax.OpAlternate:
		var all []string
		for _, s := range p.Sub {
			n := needed(s)
			if n == nil {
				return nil
			}
			all = append(all, n...)
		}
		if len(all) > 24 {
			return nil
		}
		return all
	}
	return nil
}

func shortest(words []string) int {
	n := len(words[0])
	for _, w := range words {
		n = min(n, len(w))
	}
	return n
}
