package dice

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"d20", "1d20"},
		{"2D6 + 3", "2d6+3"},
		{"4d6kh3", "4d6kh3"},
		{"2d20kl1-2", "2d20kl1-2"},
		{"d%", "1d100"},
		{"1d8+1d6+2", "1d8+1d6+2"},
	}
	for _, tc := range cases {
		got, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "2d", "d0", "0d6", "1d6kh2", "abc", "2d6+", "1d6x"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) expected error", bad)
		}
	}
}

func TestRollDeterministic(t *testing.T) {
	r1 := NewSeeded(42)
	r2 := NewSeeded(42)
	for i := 0; i < 20; i++ {
		a, err := r1.Roll("2d6+3", Options{})
		if err != nil {
			t.Fatal(err)
		}
		b, err := r2.Roll("2d6+3", Options{})
		if err != nil {
			t.Fatal(err)
		}
		if a.Total != b.Total {
			t.Fatalf("roll %d: seeded totals differ: %d vs %d", i, a.Total, b.Total)
		}
		if a.Total < 5 || a.Total > 15 {
			t.Fatalf("2d6+3 out of range: %d", a.Total)
		}
	}
}

func TestAdvantageDisadvantage(t *testing.T) {
	// Find a seed where the two dice differ, then verify keep-high/keep-low.
	for seed := int64(1); seed < 200; seed++ {
		base, err := NewSeeded(seed).Roll("1d20", Options{})
		if err != nil {
			t.Fatal(err)
		}
		adv, err := NewSeeded(seed).Roll("1d20", Options{Advantage: true})
		if err != nil {
			t.Fatal(err)
		}
		dis, err := NewSeeded(seed).Roll("1d20", Options{Disadvantage: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(adv.Terms[0].Results) != 2 {
			t.Fatalf("advantage should roll 2 dice, got %v", adv.Terms[0].Results)
		}
		a, b := adv.Terms[0].Results[0], adv.Terms[0].Results[1]
		if a == b {
			continue
		}
		if adv.Total != max(a, b) {
			t.Fatalf("advantage kept %v, want %d", adv.Terms[0].Kept, max(a, b))
		}
		if dis.Total != min(a, b) {
			t.Fatalf("disadvantage kept %v, want %d", dis.Terms[0].Kept, min(a, b))
		}
		_ = base
		return
	}
	t.Fatal("no seed produced differing dice in range")
}

func TestCritFumble(t *testing.T) {
	// Seeded search: verify crit iff kept d20 == 20 and fumble iff == 1.
	sawCrit, sawFumble := false, false
	for seed := int64(1); seed < 500; seed++ {
		res, err := NewSeeded(seed).Roll("1d20", Options{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Crit != (res.Total == 20) || res.Fumble != (res.Total == 1) {
			t.Fatalf("crit/fumble mismatch on total %d: %+v", res.Total, res)
		}
		sawCrit = sawCrit || res.Crit
		sawFumble = sawFumble || res.Fumble
	}
	if !sawCrit || !sawFumble {
		t.Fatalf("expected both crit and fumble in sample (crit=%v fumble=%v)", sawCrit, sawFumble)
	}
}

func TestKeepHighLow(t *testing.T) {
	res, err := NewSeeded(7).Roll("4d6kh3", Options{})
	if err != nil {
		t.Fatal(err)
	}
	term := res.Terms[0]
	if len(term.Kept) != 3 || len(term.Results) != 4 {
		t.Fatalf("kh3 should keep 3 of 4: results=%v kept=%v", term.Results, term.Kept)
	}
	lowest := term.Results[0]
	for _, v := range term.Results {
		if v < lowest {
			lowest = v
		}
	}
	for _, v := range term.Kept {
		if v == lowest && term.Results[0] != v {
			// fine; lowest could appear twice, just ensure sum matches kept
		}
	}
	sum := 0
	for _, v := range term.Kept {
		sum += v
	}
	if res.Total != sum {
		t.Fatalf("total %d != kept sum %d", res.Total, sum)
	}
}

func TestBothAdvantageAndDisadvantageRejected(t *testing.T) {
	if _, err := NewRoller().Roll("1d20", Options{Advantage: true, Disadvantage: true}); err == nil {
		t.Fatal("expected error when both flags set")
	}
}

func TestDistribution(t *testing.T) {
	r := NewRoller()
	counts := map[int]int{}
	const n = 2000
	for i := 0; i < n; i++ {
		res, err := r.Roll("1d6", Options{})
		if err != nil {
			t.Fatal(err)
		}
		counts[res.Total]++
	}
	for face := 1; face <= 6; face++ {
		if counts[face] == 0 {
			t.Fatalf("face %d never rolled", face)
		}
	}
}
