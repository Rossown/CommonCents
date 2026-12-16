package budget

import (
	"errors"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxCents int64 = 100000000000

var decimalPattern = regexp.MustCompile(`^-?[0-9]{1,10}(\.[0-9]{1,2})?$`)

func decimalCents(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !decimalPattern.MatchString(s) {
		return 0, invalid("Use a decimal amount with at most two fractional digits")
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	parts := strings.Split(s, ".")
	n, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil {
		return 0, e
	}
	n *= 100
	if len(parts) == 2 {
		p := parts[1]
		if len(p) == 1 {
			p += "0"
		}
		v, _ := strconv.ParseInt(p, 10, 64)
		n += v
	}
	if n > maxCents {
		return 0, invalid("Amount exceeds limit")
	}
	if neg {
		n = -n
	}
	return n, nil
}
func validDate(s string) bool {
	t, e := time.Parse("2006-01-02", s)
	return e == nil && t.Year() >= 1900 && t.Year() <= 2200
}
func monthDate(s string) (string, error) {
	if len(s) != 7 || !validDate(s+"-01") {
		return "", invalid("Month must be YYYY-MM")
	}
	return s + "-01", nil
}
func validAmount(n int64) bool { return n > 0 && n <= maxCents }

type weight struct {
	UserID int64
	Value  int64
}
type allocation struct {
	UserID    int64 `json:"user_id"`
	Amount    int64 `json:"amount_cents"`
	remainder *big.Int
}

// Largest-remainder allocation keeps every penny. Ties go to the lower user ID.
// Big integers prevent overflow when multiplying cents by income weights.
func allocate(amount int64, weights []weight) ([]allocation, error) {
	if !validAmount(amount) || len(weights) == 0 {
		return nil, errors.New("invalid split")
	}
	sum := big.NewInt(0)
	seen := map[int64]bool{}
	for _, w := range weights {
		if w.UserID <= 0 || w.Value < 0 || seen[w.UserID] {
			return nil, errors.New("invalid split weights")
		}
		seen[w.UserID] = true
		sum.Add(sum, big.NewInt(w.Value))
	}
	if sum.Sign() == 0 {
		return nil, errors.New("split weights must total more than zero")
	}
	allocations := make([]allocation, 0, len(weights))
	left := amount
	for _, w := range weights {
		product := new(big.Int).Mul(big.NewInt(amount), big.NewInt(w.Value))
		q, r := new(big.Int), new(big.Int)
		q.QuoRem(product, sum, r)
		a := q.Int64()
		left -= a
		allocations = append(allocations, allocation{UserID: w.UserID, Amount: a, remainder: r})
	}
	sort.Slice(allocations, func(i, j int) bool {
		c := allocations[i].remainder.Cmp(allocations[j].remainder)
		if c == 0 {
			return allocations[i].UserID < allocations[j].UserID
		}
		return c > 0
	})
	for i := int64(0); i < left; i++ {
		allocations[i].Amount++
	}
	sort.Slice(allocations, func(i, j int) bool { return allocations[i].UserID < allocations[j].UserID })
	return allocations, nil
}
