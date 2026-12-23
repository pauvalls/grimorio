// Package dice implements a small, auditable dice engine for Grimorio.
//
// It supports standard notation such as 2d6+3, 1d20, 4d6kh3, 2d20kl1 and
// d%. The default source uses crypto/rand; tests can inject a deterministic
// seeded source via NewSeeded.
package dice

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	mrand "math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Source produces uniform integers in [0, n).
type Source interface {
	Intn(n int) (int, error)
}

type cryptoSource struct{}

func (cryptoSource) Intn(n int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("dice: invalid range %d", n)
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

type seededSource struct {
	mu  sync.Mutex
	rng *mrand.Rand
}

func (s *seededSource) Intn(n int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("dice: invalid range %d", n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rng.Intn(n), nil
}

// Roller evaluates dice expressions. It is safe for concurrent use.
type Roller struct {
	src Source
	seq atomic.Int64
}

// NewRoller returns a Roller backed by crypto/rand.
func NewRoller() *Roller {
	return &Roller{src: cryptoSource{}}
}

// NewSeeded returns a Roller backed by a deterministic math/rand source.
// It is intended for tests and reproducible session replays.
func NewSeeded(seed int64) *Roller {
	return &Roller{src: &seededSource{rng: mrand.New(mrand.NewSource(seed))}}
}

// Options controls advantage/disadvantage on a single d20 term.
type Options struct {
	Advantage    bool
	Disadvantage bool
}

// Term is one dice group in an evaluated expression.
type Term struct {
	Count    int    `json:"count"`
	Sides    int    `json:"sides"`
	KeepHigh int    `json:"keep_high,omitempty"`
	KeepLow  int    `json:"keep_low,omitempty"`
	Results  []int  `json:"results"`
	Kept     []int  `json:"kept"`
	Sign     int    `json:"sign"`
	Total    int    `json:"total"`
	Kind     string `json:"kind"` // "dice" or "flat"
}

// Result is the auditable outcome of a roll.
type Result struct {
	ID           string    `json:"id"`
	Expression   string    `json:"expression"`
	Terms        []Term    `json:"terms"`
	Modifier     int       `json:"modifier"`
	Total        int       `json:"total"`
	Crit         bool      `json:"crit"`
	Fumble       bool      `json:"fumble"`
	Advantage    bool      `json:"advantage,omitempty"`
	Disadvantage bool      `json:"disadvantage,omitempty"`
	RolledAt     time.Time `json:"rolled_at"`
}

type parsedTerm struct {
	sign     int
	isFlat   bool
	flat     int
	count    int
	sides    int
	keepHigh int
	keepLow  int
}

var (
	diceRe = regexp.MustCompile(`^(\d*)[dD](\d+|%)(?:(kh|kl)(\d+))?$`)
	flatRe = regexp.MustCompile(`^\d+$`)
)

// Parse validates a dice expression and returns its normalized form.
func Parse(expr string) (string, error) {
	terms, err := parseTerms(expr)
	if err != nil {
		return "", err
	}
	return formatTerms(terms), nil
}

func parseTerms(expr string) ([]parsedTerm, error) {
	clean := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(expr), " ", ""))
	if clean == "" {
		return nil, errors.New("dice: empty expression")
	}
	var tokens []string
	start := 0
	for i := 1; i < len(clean); i++ {
		if clean[i] == '+' || clean[i] == '-' {
			tokens = append(tokens, clean[start:i])
			start = i
		}
	}
	tokens = append(tokens, clean[start:])

	terms := make([]parsedTerm, 0, len(tokens))
	for _, tok := range tokens {
		sign := 1
		if strings.HasPrefix(tok, "+") {
			tok = tok[1:]
		} else if strings.HasPrefix(tok, "-") {
			sign = -1
			tok = tok[1:]
		}
		if tok == "" {
			return nil, fmt.Errorf("dice: invalid expression %q", expr)
		}
		if flatRe.MatchString(tok) {
			n, err := strconv.Atoi(tok)
			if err != nil {
				return nil, fmt.Errorf("dice: invalid constant %q: %w", tok, err)
			}
			terms = append(terms, parsedTerm{sign: sign, isFlat: true, flat: n})
			continue
		}
		m := diceRe.FindStringSubmatch(tok)
		if m == nil {
			return nil, fmt.Errorf("dice: invalid term %q", tok)
		}
		count := 1
		if m[1] != "" {
			var err error
			count, err = strconv.Atoi(m[1])
			if err != nil || count < 1 {
				return nil, fmt.Errorf("dice: invalid dice count %q", tok)
			}
		}
		if count > 1000 {
			return nil, fmt.Errorf("dice: dice count %d exceeds limit 1000", count)
		}
		sidesStr := m[2]
		sides := 100
		if sidesStr != "%" {
			var err error
			sides, err = strconv.Atoi(sidesStr)
			if err != nil || sides < 2 {
				return nil, fmt.Errorf("dice: invalid die sides %q", tok)
			}
		}
		pt := parsedTerm{sign: sign, count: count, sides: sides}
		if m[3] != "" {
			keep, err := strconv.Atoi(m[4])
			if err != nil || keep < 1 {
				return nil, fmt.Errorf("dice: invalid keep count in %q", tok)
			}
			if keep > count {
				return nil, fmt.Errorf("dice: keep %d exceeds dice count %d", keep, count)
			}
			if m[3] == "kh" {
				pt.keepHigh = keep
			} else {
				pt.keepLow = keep
			}
		}
		terms = append(terms, pt)
	}
	return terms, nil
}

func formatTerms(terms []parsedTerm) string {
	var b strings.Builder
	for i, t := range terms {
		if i > 0 {
			if t.sign < 0 {
				b.WriteByte('-')
			} else {
				b.WriteByte('+')
			}
		} else if t.sign < 0 {
			b.WriteByte('-')
		}
		if t.isFlat {
			b.WriteString(strconv.Itoa(t.flat))
			continue
		}
		b.WriteString(strconv.Itoa(t.count))
		b.WriteByte('d')
		b.WriteString(strconv.Itoa(t.sides))
		if t.keepHigh > 0 {
			b.WriteString("kh")
			b.WriteString(strconv.Itoa(t.keepHigh))
		}
		if t.keepLow > 0 {
			b.WriteString("kl")
			b.WriteString(strconv.Itoa(t.keepLow))
		}
	}
	return b.String()
}

// Roll evaluates the expression. Options only affect a single d20 term.
func (r *Roller) Roll(expr string, opts Options) (Result, error) {
	if opts.Advantage && opts.Disadvantage {
		return Result{}, errors.New("dice: advantage and disadvantage cancel out; pick one")
	}
	terms, err := parseTerms(expr)
	if err != nil {
		return Result{}, err
	}

	// Advantage/disadvantage applies when the expression has a single 1d20 term
	// (plus optional flat modifier).
	d20Idx := -1
	for i, t := range terms {
		if !t.isFlat && t.sides == 20 && t.count == 1 && t.keepHigh == 0 && t.keepLow == 0 {
			d20Idx = i
			break
		}
	}
	if (opts.Advantage || opts.Disadvantage) && d20Idx >= 0 {
		terms[d20Idx].count = 2
		if opts.Advantage {
			terms[d20Idx].keepHigh = 1
		} else {
			terms[d20Idx].keepLow = 1
		}
	}

	res := Result{
		ID:           fmt.Sprintf("roll-%d", r.seq.Add(1)),
		Expression:   expr,
		Advantage:    opts.Advantage,
		Disadvantage: opts.Disadvantage,
		RolledAt:     time.Now().UTC(),
	}
	for _, pt := range terms {
		if pt.isFlat {
			res.Modifier += pt.sign * pt.flat
			res.Terms = append(res.Terms, Term{Kind: "flat", Sign: pt.sign, Results: []int{pt.flat}, Kept: []int{pt.flat}, Total: pt.sign * pt.flat})
			continue
		}
		results := make([]int, pt.count)
		for i := 0; i < pt.count; i++ {
			v, err := r.src.Intn(pt.sides)
			if err != nil {
				return Result{}, fmt.Errorf("dice: rng failure: %w", err)
			}
			results[i] = v + 1
		}
		kept := applyKeep(results, pt.keepHigh, pt.keepLow)
		sum := 0
		for _, v := range kept {
			sum += v
		}
		res.Terms = append(res.Terms, Term{
			Count: pt.count, Sides: pt.sides, KeepHigh: pt.keepHigh, KeepLow: pt.keepLow,
			Results: results, Kept: kept, Sign: pt.sign, Total: pt.sign * sum, Kind: "dice",
		})
		res.Total += pt.sign * sum
		if pt.sides == 20 {
			if len(kept) == 1 {
				if kept[0] == 20 {
					res.Crit = true
				}
				if kept[0] == 1 {
					res.Fumble = true
				}
			}
		}
	}
	res.Total += res.Modifier
	return res, nil
}

func applyKeep(results []int, keepHigh, keepLow int) []int {
	idx := make([]int, len(results))
	for i := range idx {
		idx[i] = i
	}
	// stable sort by value
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0; j-- {
			a, b := results[idx[j-1]], results[idx[j]]
			if a > b || (a == b && idx[j-1] < idx[j]) {
				break
			}
			idx[j-1], idx[j] = idx[j], idx[j-1]
		}
	}
	keep := make([]bool, len(results))
	if keepHigh > 0 {
		for i := 0; i < keepHigh && i < len(idx); i++ {
			keep[idx[i]] = true
		}
	} else if keepLow > 0 {
		for i := 0; i < keepLow && i < len(idx); i++ {
			keep[idx[len(idx)-1-i]] = true
		}
	} else {
		for i := range keep {
			keep[i] = true
		}
	}
	out := make([]int, 0, len(results))
	for i, v := range results {
		if keep[i] {
			out = append(out, v)
		}
	}
	return out
}
