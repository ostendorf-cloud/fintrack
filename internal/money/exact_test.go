// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package money_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

func dec(t *testing.T, s string) money.Decimal {
	t.Helper()

	d, err := money.Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}

	return d
}

func TestParse_places(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "integer", input: "12", want: "12.00"},
		{name: "negative with cents", input: "-12.50", want: "-12.50"},
		{name: "explicit plus", input: "+3.1", want: "3.10"},
		{name: "keeps a third place", input: "0.005", want: "0.005"},
		{name: "negative keeps a third place", input: "-0.005", want: "-0.005"},
		{name: "tiny negative keeps its digits", input: "-0.001", want: "-0.001"},
		{name: "many places lose nothing", input: "12.3456789", want: "12.3456789"},
		{name: "trailing zeros reduce to two places", input: "1.500", want: "1.50"},
		{name: "negative zero prints no minus", input: "-0.000", want: "0.00"},
		{name: "empty", input: "", wantErr: money.ErrSyntax},
		{name: "exponent", input: "1e3", wantErr: money.ErrSyntax},
		{name: "fraction", input: "1/3", wantErr: money.ErrSyntax},
		{name: "comma separator", input: "1,5", wantErr: money.ErrSyntax},
		{name: "trailing dot", input: "1.", wantErr: money.ErrSyntax},
		{name: "too long", input: "1" + string(make([]byte, 80)), wantErr: money.ErrSyntax},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := money.Parse(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Parse(%q) error = %v, want %v", tc.input, err, tc.wantErr)
			}

			if tc.wantErr == nil && got.String() != tc.want {
				t.Errorf("Parse(%q) = %s, want %s", tc.input, got, tc.want)
			}
		})
	}
}

func TestDecimal_arithmeticIsExact(t *testing.T) {
	t.Parallel()

	// Ten times 0.10 is exactly 1.00, which a float cannot promise.
	sum := money.Decimal{}
	for range 10 {
		sum = sum.Add(dec(t, "0.10"))
	}

	if got := sum.String(); got != "1.00" {
		t.Errorf("ten times 0.10 = %s, want 1.00", got)
	}

	tests := []struct {
		name string
		got  money.Decimal
		want string
	}{
		{name: "sub", got: dec(t, "10.00").Sub(dec(t, "12.50")), want: "-2.50"},
		{name: "mul", got: dec(t, "-3").Mul(dec(t, "1.5")), want: "-4.50"},
		{name: "half share", got: dec(t, "-25.00").Percent(dec(t, "50")), want: "-12.50"},
		{name: "third share keeps the remainder", got: dec(t, "10").Percent(dec(t, "33.33")).Add(dec(t, "0.0003").Neg()), want: "3.3327"},
		{name: "third share prints exactly", got: dec(t, "10").Percent(dec(t, "33.33")), want: "3.333"},
		{name: "neg", got: dec(t, "2").Neg(), want: "-2.00"},
		{name: "abs", got: dec(t, "-2").Abs(), want: "2.00"},
		{name: "zero value", got: money.Decimal{}.Add(dec(t, "1")), want: "1.00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got.String() != tc.want {
				t.Errorf("got %s, want %s", tc.got, tc.want)
			}
		})
	}
}

func TestDecimal_compareAndSign(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		a, b     string
		wantCmp  int
		wantSign int
	}{
		{name: "less", a: "-1", b: "1", wantCmp: -1, wantSign: -1},
		{name: "equal across scale", a: "1.0", b: "1.00", wantCmp: 0, wantSign: 1},
		{name: "greater", a: "2", b: "1.99", wantCmp: 1, wantSign: 1},
		{name: "zero", a: "0.00", b: "0", wantCmp: 0, wantSign: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a, b := dec(t, tc.a), dec(t, tc.b)

			if got := a.Cmp(b); got != tc.wantCmp {
				t.Errorf("Cmp = %d, want %d", got, tc.wantCmp)
			}

			if got := a.Sign(); got != tc.wantSign {
				t.Errorf("Sign = %d, want %d", got, tc.wantSign)
			}

			if a.IsZero() != (tc.wantSign == 0) {
				t.Errorf("IsZero = %v", a.IsZero())
			}
		})
	}
}

func TestDecimal_jsonPointerField(t *testing.T) {
	t.Parallel()

	type body struct {
		Amount money.Decimal  `json:"amount"`
		Max    *money.Decimal `json:"max,omitempty"`
	}

	raw, err := json.Marshal(body{Amount: dec(t, "-12.5")})
	if err != nil {
		t.Fatal(err)
	}

	if string(raw) != `{"amount":"-12.50"}` {
		t.Errorf("Marshal = %s", raw)
	}

	var got body
	if err := json.Unmarshal([]byte(`{"amount":"7.25","max":"1"}`), &got); err != nil {
		t.Fatal(err)
	}

	if got.Amount.String() != "7.25" || got.Max == nil || got.Max.String() != "1.00" {
		t.Errorf("Unmarshal = %+v", got)
	}

	for _, bad := range []string{`{"amount":7.25}`, `{"amount":"x"}`} {
		if err := json.Unmarshal([]byte(bad), &got); err == nil {
			t.Errorf("Unmarshal(%s) accepted a bad amount", bad)
		}
	}
}
