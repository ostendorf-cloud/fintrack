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
		"Miete DE89 3704 0044 0532 0130 00 Januar":                  "Miete [number] Januar",
		"GB82 WEST 1234 5698 7654 32 rent":                          "[number] rent",
		"NL91ABNA0417164300":                                        "[number]",
		"IBAN:DE89370400440532013000BIC:COBADEFF":                   "IBAN:[number]BIC:COBADEFF",
		"ref AB12 DE89370400440532013000":                           "ref AB12 [number]",
		"DE88370400440532013000 bad check":                          "DE[number] bad check",
		"Card 4111 1111 1111 1111 shop":                             "Card [number] shop",
		"4111 11** **** 1234":                                       "[number]",
		"Karte XXXX XXXX XXXX 1234 Shop":                            "Karte [number] Shop",
		"Konto 0532013000 BLZ 37040044":                             "Konto [number] BLZ [number]",
		"Invoice 42, order 1234567":                                 "Invoice 42, order 1234567",
		"ANNA MUELLER Miete":                                        "[name] [name] Miete",
		"Muller,Anna":                                               "[name],[name]",
		"ANNALENAMUELLER":                                           "[name]",
		"MÜLLERANNALENA":                                            "[name]",
		"Mu\u0308ller":                                              "[name]",
		"GROSS JOSE":                                                "[name] [name]",
		"Ben Becker":                                                "[name] [name]",
		"Bäckerei Beckerstrasse Rose":                               "Bäckerei Beckerstrasse Rose",
		"IBAN DE89\u00a03704\u00a00044\u00a00532\u00a00130\u00a000": "IBAN [number]",
		"IBAN DE89\u202f3704\u202f0044\u202f0532\u202f0130\u202f00": "IBAN [number]",
		"IBAN DE89\n3704\r\n0044\n0532\n0130\n00":                   "IBAN [number]",
		"IBAN DE89\t3704\v0044\f0532\u00850130\u200300":             "IBAN [number]",
		"IBAN DE89   3704   0044   0532   0130   00":                "IBAN [number]",
		"IBAN DE89\u200b3704\u00ad0044\u20600532\u200b0130\u200b00": "IBAN [number]",
		"IBAN DE89\u20133704\u20110044\u20130532\u20130130\u201300": "IBAN [number]",
		"Card 4111\u00a01111\u00a01111\u00a01111 shop":              "Card [number] shop",
		"Card 4111\u202f1111\u202f1111\u202f1111 shop":              "Card [number] shop",
		"Card 4111\t1111\t1111\t1111 shop":                          "Card [number] shop",
		"Card 4111\n1111\r\n1111\n1111 shop":                        "Card [number] shop",
		"Card 4111   1111   1111   1111 shop":                       "Card [number] shop",
		"Card 4111\u200b1111\u200b1111\u200b1111 shop":              "Card [number] shop",
		"Card 4111\u20131111\u20131111\u20131111 shop":              "Card [number] shop",
		"Karte XXXX\u00a0XXXX\u00a0XXXX\u00a01234 Shop":             "Karte [number] Shop",
		"Anna\u00a0 Rose\n\nMiete":                                  "[name] Rose Miete",
		"":                                                          "",
	} {
		if got := r.Clean(text); got != want {
			t.Errorf("Clean(%q) = %q, want %q", text, got, want)
		}
	}
}
