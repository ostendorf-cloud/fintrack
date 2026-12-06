// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package money is exact decimal arithmetic for amounts and percentages. A
// Decimal is an integer and a scale, never a float, so no cent is lost.
//
// The zero value is the number 0. A Decimal is immutable: every operation
// returns a new value.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// ErrSyntax means a string is not a plain decimal number.
var ErrSyntax = errors.New("not a decimal number")

// maxScale bounds the digits after the point, so a hostile input cannot make
// an operation allocate without limit.
const maxScale = 32

// maxDigits bounds the length of a parsed number for the same reason.
const maxDigits = 64

// Decimal is value = unscaled / 10^scale with scale >= 0.
type Decimal struct {
	unscaled *big.Int
	scale    int32
}

// Zero is the number 0 with scale 0.
var Zero = Decimal{}

// New builds unscaled / 10^scale. A negative scale multiplies instead.
func New(unscaled int64, scale int32) Decimal {
	return normalizeScale(big.NewInt(unscaled), scale)
}

// FromInt builds a whole number.
func FromInt(v int64) Decimal {
	return Decimal{unscaled: big.NewInt(v)}
}

// FromParts builds unscaled / 10^scale from a big integer. It copies unscaled.
func FromParts(unscaled *big.Int, scale int32) Decimal {
	if unscaled == nil {
		return Zero
	}

	return normalizeScale(new(big.Int).Set(unscaled), scale)
}

func normalizeScale(unscaled *big.Int, scale int32) Decimal {
	if scale < 0 {
		unscaled = new(big.Int).Mul(unscaled, pow10(-scale))
		scale = 0
	}

	return Decimal{unscaled: unscaled, scale: scale}
}

// Parse reads an optionally signed decimal such as "-12.50", "7" or "0.005".
// It accepts no exponent, no thousands separator and no surrounding space.
func Parse(s string) (Decimal, error) {
	if s == "" || len(s) > maxDigits {
		return Decimal{}, fmt.Errorf("parse %q: %w", clip(s), ErrSyntax)
	}

	body := s
	negative := false

	switch body[0] {
	case '-':
		negative = true
		body = body[1:]
	case '+':
		body = body[1:]
	}

	whole, frac, hasPoint := strings.Cut(body, ".")
	if whole == "" && frac == "" || hasPoint && frac == "" || whole == "" && !hasPoint {
		return Decimal{}, fmt.Errorf("parse %q: %w", clip(s), ErrSyntax)
	}

	if whole == "" {
		whole = "0"
	}

	if !digitsOnly(whole) || !digitsOnly(frac) || len(frac) > maxScale {
		return Decimal{}, fmt.Errorf("parse %q: %w", clip(s), ErrSyntax)
	}

	n, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		return Decimal{}, fmt.Errorf("parse %q: %w", clip(s), ErrSyntax)
	}

	if negative {
		n.Neg(n)
	}

	return Decimal{unscaled: n, scale: int32(len(frac))}, nil //nolint:gosec // len(frac) is at most maxScale
}

// MustParse is Parse for a constant in a test or a fixture. It panics on a bad
// literal, which is a programming error.
func MustParse(s string) Decimal {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}

	return d
}

func clip(s string) string {
	if len(s) > 24 {
		return s[:24] + "..."
	}

	return s
}

func digitsOnly(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}

	return true
}

func pow10(n int32) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

func (d Decimal) value() *big.Int {
	if d.unscaled == nil {
		return new(big.Int)
	}

	return d.unscaled
}

// Unscaled returns a copy of the integer behind the decimal.
func (d Decimal) Unscaled() *big.Int { return new(big.Int).Set(d.value()) }

// Scale is the number of digits after the point.
func (d Decimal) Scale() int32 { return d.scale }

// Sign is -1, 0 or 1.
func (d Decimal) Sign() int { return d.value().Sign() }

// IsZero reports whether the value is 0, whatever its scale.
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// align returns both unscaled values at the larger scale.
func align(a, b Decimal) (x, y *big.Int, scale int32) {
	x, y, scale = a.value(), b.value(), a.scale

	switch {
	case a.scale < b.scale:
		x = new(big.Int).Mul(x, pow10(b.scale-a.scale))
		scale = b.scale
	case a.scale > b.scale:
		y = new(big.Int).Mul(y, pow10(a.scale-b.scale))
	}

	return x, y, scale
}

// Add returns d + o.
func (d Decimal) Add(o Decimal) Decimal {
	x, y, scale := align(d, o)

	return Decimal{unscaled: new(big.Int).Add(x, y), scale: scale}
}

// Sub returns d - o.
func (d Decimal) Sub(o Decimal) Decimal {
	x, y, scale := align(d, o)

	return Decimal{unscaled: new(big.Int).Sub(x, y), scale: scale}
}

// Mul returns d * o, exact. The scale is the sum of both scales.
func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{unscaled: new(big.Int).Mul(d.value(), o.value()), scale: d.scale + o.scale}
}

// Neg returns -d.
func (d Decimal) Neg() Decimal {
	return Decimal{unscaled: new(big.Int).Neg(d.value()), scale: d.scale}
}

// Abs returns |d|.
func (d Decimal) Abs() Decimal {
	return Decimal{unscaled: new(big.Int).Abs(d.value()), scale: d.scale}
}

// Cmp compares d with o and returns -1, 0 or 1.
func (d Decimal) Cmp(o Decimal) int {
	x, y, _ := align(d, o)

	return x.Cmp(y)
}

// Equal reports numeric equality, so "1.0" equals "1.00".
func (d Decimal) Equal(o Decimal) bool { return d.Cmp(o) == 0 }

// Percent returns d * share / 100, exact. A statistic uses it to count only
// the share of a shared account.
func (d Decimal) Percent(share Decimal) Decimal {
	p := d.Mul(share)

	return Decimal{unscaled: p.value(), scale: p.scale + 2}
}

// Round returns d at the given scale, rounding half away from zero. A scale
// above the current one pads with zeros.
func (d Decimal) Round(scale int32) Decimal {
	switch {
	case scale < 0:
		scale = 0
	case scale >= d.scale:
		return Decimal{unscaled: new(big.Int).Mul(d.value(), pow10(scale-d.scale)), scale: scale}
	}

	div := pow10(d.scale - scale)
	quo, rem := new(big.Int).QuoRem(d.value(), div, new(big.Int))

	// Half away from zero: compare twice the remainder with the divisor.
	if new(big.Int).Abs(new(big.Int).Lsh(rem, 1)).Cmp(div) >= 0 {
		if d.Sign() < 0 {
			quo.Sub(quo, big.NewInt(1))
		} else {
			quo.Add(quo, big.NewInt(1))
		}
	}

	return Decimal{unscaled: quo, scale: scale}
}

// String is the plain decimal with at least two places. Trailing zeros past
// the second place are dropped, so "1.500" prints "1.50" and "0.005" keeps
// its third place.
func (d Decimal) String() string {
	u, s := d.value(), d.scale
	ten := big.NewInt(10)
	q, r := new(big.Int), new(big.Int)

	for s > 2 {
		q.QuoRem(u, ten, r)
		if r.Sign() != 0 {
			break
		}

		u = new(big.Int).Set(q)
		s--
	}

	return Decimal{unscaled: u, scale: s}.Fixed(2)
}

// Fixed prints d with at least minScale digits after the point and keeps
// every further digit.
func (d Decimal) Fixed(minScale int32) string {
	if d.scale < minScale {
		d = d.Round(minScale)
	}

	return format(d.value(), d.scale)
}

func format(unscaled *big.Int, scale int32) string {
	digits := new(big.Int).Abs(unscaled).String()

	if scale > 0 {
		if len(digits) <= int(scale) {
			digits = strings.Repeat("0", int(scale)-len(digits)+1) + digits
		}

		cut := len(digits) - int(scale)
		digits = digits[:cut] + "." + digits[cut:]
	}

	if unscaled.Sign() < 0 {
		return "-" + digits
	}

	return digits
}

// MarshalText writes the decimal string, so a Decimal in JSON is a string.
func (d Decimal) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads a decimal string.
func (d *Decimal) UnmarshalText(text []byte) error {
	v, err := Parse(string(text))
	if err != nil {
		return err
	}

	*d = v

	return nil
}
