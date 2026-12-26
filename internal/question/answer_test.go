// SPDX-License-Identifier: Elastic-2.0

package question

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRender(t *testing.T) {
	t.Parallel()
	known := values{}
	known.add(Part{Kind: amountPart, Value: "123.45", Currency: "EUR"})
	known.add(Part{Kind: monthPart, Value: "2026-06"})

	got, ok := render(" In {{v2}} it was {{ v1 }}. ", known)
	want := []Part{
		{Kind: textPart, Value: "In "},
		{Kind: monthPart, Value: "2026-06"},
		{Kind: textPart, Value: " it was "},
		{Kind: amountPart, Value: "123.45", Currency: "EUR"},
		{Kind: textPart, Value: "."},
	}
	if diff := cmp.Diff(want, got); !ok || diff != "" {
		t.Fatalf("accepted %t: %s", ok, diff)
	}
	if _, ok := render("Nothing was found.", known); !ok {
		t.Error("a text without a value was refused")
	}

	for _, text := range []string{
		"{{v1}}, {{v2}}", "{{v1}} – {{v2}}", "{{v1}} - {{v2}}", "{{v1}} {{v2}}", "{{v1}}\n{{v2}}", "{{v2}}. {{v1}}",
		"{{v1}} and {{v2}}", "{{v1}}/{{v2}}", "the {{v2}}-figure – {{v1}}", "Total: - {{v1}}", "—{{v1}}—",
	} {
		if _, ok := render(text, known); !ok {
			t.Errorf("%q: refused", text)
		}
	}

	for name, text := range map[string]string{
		"two values side by side":    "It was {{v1}}{{v2}}.",
		"values joined by a point":   "It was {{v1}}.{{v2}}.",
		"values joined by a comma":   "It was {{v1}},{{v2}}.",
		"values joined by a mark":    "It was {{v1}}'{{v2}}.",
		"values joined by a quote":   "It was {{v1}}’{{v2}}.",
		"values with a grouping gap": "It was {{v1}}\u202f{{v2}}.",
		"values with a fixed space":  "It was {{v1}}\u00a0{{v2}}.",
		"values with an unseen one":  "It was {{v1}}\u200b{{v2}}.",
		"values with a soft hyphen":  "It was {{v1}}\u00ad{{v2}}.",
		"values with a mark on them": "It was {{v1}}\u034f{{v2}}.",
		"values with a control":      "It was {{v1}}\x01{{v2}}.",
		"a comma and an unseen one":  "It was {{v1}}\u2060,\u2060{{v2}}.",
		"a minus before a value":     "It was -{{v1}}.",
		"a Unicode minus":            "It was \u2212{{v1}}.",
		"a dash before a value":      "It was –{{v1}}.",
		"a plus before a value":      "It was +{{v1}}.",
		"a minus and an unseen one":  "It was -\u200b{{v1}}.",
		"a minus at the start":       "-{{v1}}",
		"a range without a space":    "{{v2}}–{{v1}}",
		"an unknown name":            "It was {{v9}}.",
		"a broken placeholder":       "It was {{v1}.",
		"an own digit":               "It was 9999.",
		"a digit beside":             "It was {{v1}}0.",
		"a fullwidth digit":          "It was ９ times.",
		"a roman numeral":            "Part Ⅻ.",
		"a fraction":                 "Half is ½.",
		"a percent sign":             "Up by {{v1}} %.",
		"a per mille sign":           "Up ‰.",
		"a currency sign":            "That is {{v1}} €.",
		"a dollar sign":              "In $ it is more.",
		"a number word":              "Over a Thousand.",
		"a German number word":       "Rund zweihundert.",
		"a plural number word":       "Millionen.",
		"a hidden number word":       "A hun\u200bdred.",
		"a direction embedding":      "It was \u202b{{v1}}\u202c.",
		"a direction override":       "It was \u202e{{v1}}.",
		"a left override":            "It was \u202d{{v1}}.",
		"a direction isolate":        "It was \u2067{{v1}}\u2069.",
		"a lone isolate end":         "It was {{v1}}\u2069.",
		"a direction mark":           "It was \u200f{{v1}}.",
		"no text":                    " \n ",
		"too long":                   strings.Repeat("a", maxAnswer+1),
		"a text that is no text":     "a\x00",
	} {
		if parts, ok := render(text, known); ok {
			t.Errorf("%s: accepted as %v", name, parts)
		}
	}
}

func TestDecodeIsStrict(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		`{"view":"person","user_id":"x"}`, `{"view":"person","space_id":"x"}`, `{"view":1}`, `{"view":"person"} {}`, `[]`, ``, `{`,
	} {
		var in contractArguments
		if err := decode(text, &in); err == nil {
			t.Errorf("%s: accepted", text)
		}
	}
}
