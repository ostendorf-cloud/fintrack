// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package money_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "negative with cents", input: "-12.50", want: "-12.50"},
		{name: "whole number", input: "7", want: "7.00"},
		{name: "plus sign", input: "+3.1", want: "3.10"},
		{name: "leading point", input: ".5", want: "0.50"},
		{name: "small fraction", input: "0.005", want: "0.005"},
		{name: "empty", input: "", wantErr: true},
		{name: "only a sign", input: "-", wantErr: true},
		{name: "trailing point", input: "5.", wantErr: true},
		{name: "exponent", input: "1e3", wantErr: true},
		{name: "thousands separator", input: "1,000.00", wantErr: true},
		{name: "space", input: " 1", wantErr: true},
		{name: "letters", input: "abc", wantErr: true},
		{name: "two points", input: "1.2.3", wantErr: true},
		{name: "too many digits after the point", input: "0.0000000000000000000000000000000001", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := money.Parse(tt.input)
			if tt.wantErr {
				if !errors.Is(err, money.ErrSyntax) {
					t.Fatalf("error = %v, want ErrSyntax", err)
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.input, err)
			}

			if got.String() != tt.want {
				t.Errorf("Parse(%q) = %s, want %s", tt.input, got, tt.want)
			}
		})
	}
}

func TestDecimal_arithmetic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  money.Decimal
		want string
	}{
		{name: "tenth plus two tenths is exact", got: money.MustParse("0.1").Add(money.MustParse("0.2")), want: "0.30"},
		{name: "scales align on add", got: money.MustParse("1.5").Add(money.MustParse("0.25")), want: "1.75"},
		{name: "sub below zero", got: money.MustParse("1.00").Sub(money.MustParse("2.50")), want: "-1.50"},
		{name: "mul adds scales", got: money.MustParse("1.5").Mul(money.MustParse("0.20")), want: "0.30"},
		{name: "neg", got: money.MustParse("4.20").Neg(), want: "-4.20"},
		{name: "abs", got: money.MustParse("-4.20").Abs(), want: "4.20"},
		{name: "zero value adds", got: money.Zero.Add(money.MustParse("3")), want: "3.00"},
		{name: "half of a share", got: money.MustParse("-200.00").Percent(money.MustParse("50.00")), want: "-100.00"},
		{name: "a third of a cent stays exact", got: money.MustParse("0.01").Percent(money.MustParse("33.33")), want: "0.003333"},
		{name: "round half away from zero up", got: money.MustParse("2.345").Round(2), want: "2.35"},
		{name: "round half away from zero down", got: money.MustParse("-2.345").Round(2), want: "-2.35"},
		{name: "round below half", got: money.MustParse("2.344").Round(2), want: "2.34"},
		{name: "round pads", got: money.MustParse("2").Round(2), want: "2.00"},
		{name: "round to whole", got: money.MustParse("-0.5").Round(0), want: "-1.00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.got.String(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDecimal_Fixed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{"5", "5.00"},
		{"-12.5", "-12.50"},
		{"0.005", "0.005"},
		{"100", "100.00"},
		{"-0.07", "-0.07"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			if got := money.MustParse(tt.input).Fixed(2); got != tt.want {
				t.Errorf("Fixed(2) = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDecimal_compare(t *testing.T) {
	t.Parallel()

	a, b := money.MustParse("1.0"), money.MustParse("1.00")

	if !a.Equal(b) {
		t.Error("1.0 is not equal to 1.00")
	}

	if a.Cmp(money.MustParse("1.01")) != -1 {
		t.Error("1.0 is not below 1.01")
	}

	if money.MustParse("-0.00").Sign() != 0 || !money.MustParse("-0.00").IsZero() {
		t.Error("negative zero is not zero")
	}

	if (money.Decimal{}).Cmp(money.Zero) != 0 {
		t.Error("the zero value differs from Zero")
	}
}

func TestDecimal_json(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(map[string]money.Decimal{"amount": money.MustParse("-12.50")})
	if err != nil {
		t.Fatal(err)
	}

	if string(raw) != `{"amount":"-12.50"}` {
		t.Errorf("marshal = %s", raw)
	}

	var back map[string]money.Decimal
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}

	if !back["amount"].Equal(money.MustParse("-12.5")) {
		t.Errorf("round trip = %s", back["amount"])
	}

	if err := json.Unmarshal([]byte(`{"amount":"x"}`), &back); err == nil {
		t.Error("a bad decimal string was accepted")
	}
}

func TestFromParts_roundTrip(t *testing.T) {
	t.Parallel()

	d := money.MustParse("-12.50")
	back := money.FromParts(d.Unscaled(), d.Scale())

	if back.String() != "-12.50" {
		t.Errorf("round trip = %s", back)
	}

	if got := money.FromParts(money.FromInt(15).Unscaled(), -2); got.String() != "1500.00" {
		t.Errorf("negative scale = %s, want 1500.00", got)
	}

	if got := money.New(1250, 2); got.String() != "12.50" {
		t.Errorf("New = %s", got)
	}
}
