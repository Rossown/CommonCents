package budget

import (
	"testing"
)

func TestDecimalCents(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{{"1.01", 101}, {"-0.01", -1}, {"25", 2500}, {"0.1", 10}, {"1000000000", maxCents}} {
		got, err := decimalCents(tc.input)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %v, %v", tc.input, got, err)
		}
	}
	for _, s := range []string{"1.001", "1e3", "$1", "1,000", "NaN", "1000000000.01"} {
		if _, e := decimalCents(s); e == nil {
			t.Fatalf("accepted invalid %q", s)
		}
	}
}
func TestAllocate(t *testing.T) {
	for _, tc := range []struct {
		amount  int64
		weights []weight
		want    []int64
	}{
		{10001, []weight{{2, 400000}, {1, 600000}}, []int64{6001, 4000}},
		{1, []weight{{2, 1}, {1, 1}}, []int64{1, 0}},
		{10000, []weight{{1, 3333}, {2, 6667}}, []int64{3333, 6667}},
		{maxCents, []weight{{1, maxCents}, {2, maxCents}}, []int64{maxCents / 2, maxCents / 2}},
	} {
		a, e := allocate(tc.amount, tc.weights)
		if e != nil {
			t.Fatal(e)
		}
		var total int64
		for i, v := range a {
			total += v.Amount
			if v.Amount != tc.want[i] {
				t.Fatalf("allocations %v want %v", a, tc.want)
			}
		}
		if total != tc.amount {
			t.Fatal("cents not conserved")
		}
	}
	for _, weights := range [][]weight{{{1, 0}, {2, 0}}, {{1, 1}, {1, 2}}, {{1, -1}}} {
		if _, e := allocate(100, weights); e == nil {
			t.Fatal("accepted invalid weights")
		}
	}
}
