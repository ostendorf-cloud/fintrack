// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package money is exact decimal arithmetic for amounts and percentages.
// It never touches a float. A Decimal is a rational number, so a sum or a
// percent share loses nothing, and String prints every place it holds.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
)

// maxLen bounds the text Parse accepts.
const maxLen = 64

// ErrSyntax means the text is not a plain decimal number such as "-12.50".
var ErrSyntax = errors.New("not a decimal number")

var pattern = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)

var hundred = big.NewRat(100, 1)

// Decimal is an exact decimal value. The zero value is 0.
type Decimal struct {
	r *big.Rat
}

// Parse reads a plain decimal such as "12", "-12.50" or "0.005". It accepts
// no exponent, no thousands separator and no fraction such as "1/3".
func Parse(s string) (Decimal, error) {
	if len(s) > maxLen || !pattern.MatchString(s) {
		return Decimal{}, fmt.Errorf("parse %q: %w", s, ErrSyntax)
	}

	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return Decimal{}, fmt.Errorf("parse %q: %w", s, ErrSyntax)
	}

	return Decimal{r: r}, nil
}

func (d Decimal) rat() *big.Rat {
	if d.r == nil {
		return new(big.Rat)
	}

	return d.r
}

// Add returns d + o.
func (d Decimal) Add(o Decimal) Decimal {
	return Decimal{r: new(big.Rat).Add(d.rat(), o.rat())}
}

// Sub returns d - o.
func (d Decimal) Sub(o Decimal) Decimal {
	return Decimal{r: new(big.Rat).Sub(d.rat(), o.rat())}
}

// Mul returns d * o.
func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{r: new(big.Rat).Mul(d.rat(), o.rat())}
}

// Percent returns p percent of d, so "50" halves d.
func (d Decimal) Percent(p Decimal) Decimal {
	return Decimal{r: new(big.Rat).Quo(new(big.Rat).Mul(d.rat(), p.rat()), hundred)}
}

// Neg returns -d.
func (d Decimal) Neg() Decimal {
	return Decimal{r: new(big.Rat).Neg(d.rat())}
}

// Abs returns |d|.
func (d Decimal) Abs() Decimal {
	return Decimal{r: new(big.Rat).Abs(d.rat())}
}

// Sign returns -1, 0 or 1.
func (d Decimal) Sign() int { return d.rat().Sign() }

// IsZero reports whether d is 0.
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// Cmp compares d with o and returns -1, 0 or 1.
func (d Decimal) Cmp(o Decimal) int { return d.rat().Cmp(o.rat()) }

// String prints the exact value with at least two places, "-12.50". A value
// with more places, such as a share of an amount, keeps all of them so no
// digit is lost. Only a value without a finite decimal form, which no
// operation here produces, rounds half away from zero to two places.
func (d Decimal) String() string {
	s := d.rat().FloatString(decimalPlaces(d.rat()))

	// A value that rounds to zero prints as "0.00", never "-0.00".
	if s == "-0.00" {
		return "0.00"
	}

	return s
}

// decimalPlaces is the number of places that print r exactly, at least two.
// A denominator with another prime factor than 2 and 5 has no finite form.
func decimalPlaces(r *big.Rat) int {
	den := new(big.Int).Set(r.Denom())
	twos := strip(den, 2)
	fives := strip(den, 5)

	if den.Cmp(big.NewInt(1)) != 0 {
		return 2
	}

	return max(2, twos, fives)
}

// strip divides f out of n as often as it fits and returns how often.
func strip(n *big.Int, f int64) int {
	factor, rem, count := big.NewInt(f), new(big.Int), 0

	for {
		q, m := new(big.Int).QuoRem(n, factor, rem)
		if m.Sign() != 0 {
			return count
		}

		n.Set(q)

		count++
	}
}

// MarshalText writes the String form, so JSON carries a decimal string.
func (d Decimal) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText reads what Parse reads. A JSON number is refused, because
// encoding/json hands only a string to this method.
func (d *Decimal) UnmarshalText(text []byte) error {
	v, err := Parse(string(text))
	if err != nil {
		return err
	}

	*d = v

	return nil
}
