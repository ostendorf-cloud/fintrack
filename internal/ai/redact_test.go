// SPDX-License-Identifier: Elastic-2.0

package ai_test

import (
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/ai"
)

func TestClean(t *testing.T) {
	t.Parallel()
	r := ai.NewRedactor([]ai.Person{
		{Name: "Anna-Lena Müller", Email: "anna.m@example.com"},
		{Name: "José Groß", Email: "jose@example.com"},
		{Email: "ben.becker@example.com"},
	})
	for text, want := range map[string]string{
		"Miete DE89 3704 0044 0532 0130 00 Januar": "Miete [number] Januar",
		"GB82 WEST 1234 5698 7654 32 rent":         "[number] rent",
		"NL91ABNA0417164300":                       "[number]",
		"IBAN:DE89370400440532013000BIC:COBADEFF":  "IBAN:[number]BIC:COBADEFF",
		"ref AB12 DE89370400440532013000":          "ref AB12 [number]",
		"DE88370400440532013000 bad check":         "DE[number] bad check",
		"Card 4111 1111 1111 1111 shop":            "Card [number] shop",
		"4111 11** **** 1234":                      "[number]",
		"Karte XXXX XXXX XXXX 1234 Shop":           "Karte [number] Shop",
		"Konto 0532013000 BLZ 37040044":            "Konto [number] BLZ [number]",
		"Invoice 42, order 1234567":                "Invoice 42, order 1234567",
		"ANNA MUELLER Miete":                       "[name] [name] Miete",
		"Muller,Anna":                              "[name],[name]",
		"ANNALENAMUELLER":                          "[name]",
		"MÜLLERANNALENA":                           "[name]",
		"Mu\u0308ller":                             "[name]",
		"GROSS JOSE":                               "[name] [name]",
		"Ben Becker":                               "[name] [name]",
		"Bäckerei Beckerstrasse Rose":              "Bäckerei Beckerstrasse Rose",
		"":                                         "",
	} {
		if got := r.Clean(text); got != want {
			t.Errorf("Clean(%q) = %q, want %q", text, got, want)
		}
	}
}
