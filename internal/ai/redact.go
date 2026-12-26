// SPDX-License-Identifier: Elastic-2.0

package ai

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The placeholders for what is removed.
const (
	namePlaceholder   = "[name]"
	numberPlaceholder = "[number]"
)

var (
	ibanStart  = regexp.MustCompile(`(?i)\b[a-z]{2}[0-9]{2}(?:[ .-]?[a-z0-9]){11,30}`)
	maskedCard = regexp.MustCompile(`(?i)(?:[0-9][0-9 -]{0,7})?(?:[x*•]{2,}[ -]?)+[0-9]{2,6}\b`)
	longNumber = regexp.MustCompile(`[0-9](?:[ ./-]{0,2}[0-9]){7,}`)
	word       = regexp.MustCompile(`[\p{L}\p{M}]+`)

	// space is every run of white space as Unicode defines it, dash every Unicode dash, and hidden
	// every character that shows nothing, such as a zero width space or a soft hyphen.
	space  = regexp.MustCompile(`[\s\v\x{0085}\p{Z}]+`)
	dash   = regexp.MustCompile(`\p{Pd}`)
	hidden = regexp.MustCompile(`\p{Cf}`)

	// spelledOut is how a name is written without umlauts.
	spelledOut = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
)

// Person is a person whose name no model gets.
type Person struct {
	Name  string
	Email string
}

// Redactor removes IBANs, card numbers, long numbers and the names of people from a text.
type Redactor struct {
	known map[string]bool
}

// spellings are the two forms in which words are compared: without marks, and with umlauts written
// out.
func spellings(w string) [2]string {
	lower := strings.ToLower(norm.NFC.String(w))
	return [2]string{unmarked(lower), unmarked(spelledOut.Replace(lower))}
}

func unmarked(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(s))
}

// NewRedactor builds a Redactor that knows these people.
func NewRedactor(people []Person) *Redactor {
	r := &Redactor{known: map[string]bool{}}
	add := func(w string, letters int) {
		if utf8.RuneCountInString(w) < letters {
			return
		}
		for _, s := range spellings(w) {
			r.known[s] = true
		}
	}
	for _, p := range people {
		words := word.FindAllString(norm.NFC.String(p.Name), -1)
		for _, w := range words {
			add(w, 2)
		}
		// Banks also write a name without spaces, sometimes with the last name first.
		if n := len(words); n > 1 {
			add(strings.Join(words, ""), 2)
			add(words[n-1]+strings.Join(words[:n-1], ""), 2)
		}
		local, _, _ := strings.Cut(p.Email, "@")
		for _, w := range word.FindAllString(norm.NFC.String(local), -1) {
			add(w, 3)
		}
	}
	return r
}

// Clean returns the text without IBANs, card numbers, long numbers and known names. Cut a text only
// after Clean: a cut number would slip through.
func (r *Redactor) Clean(text string) string {
	text = norm.NFC.String(text)
	// The expressions for numbers know only plain separators, so no other one may keep them apart.
	text = hidden.ReplaceAllString(text, "")
	text = space.ReplaceAllString(text, " ")
	text = dash.ReplaceAllString(text, "-")
	text = removeIBANs(text)
	text = maskedCard.ReplaceAllString(text, numberPlaceholder)
	text = longNumber.ReplaceAllString(text, numberPlaceholder)
	return word.ReplaceAllStringFunc(text, func(w string) string {
		for _, s := range spellings(w) {
			if r.known[s] {
				return namePlaceholder
			}
		}
		return w
	})
}

func alphanumeric(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// removeIBANs replaces every start of a match of ibanStart that has a valid check number, the
// longest one, and keeps what follows it.
func removeIBANs(text string) string {
	var out strings.Builder
	done, from := 0, 0
	for from < len(text) {
		at := ibanStart.FindStringIndex(text[from:])
		if at == nil {
			break
		}
		start, end := from+at[0], from+at[1]
		// The search begins inside the text, so the start of a word is checked here.
		if start > 0 && (alphanumeric(text[start-1]) || text[start-1] == '_') {
			from = start + 1
			continue
		}
		for end > start && (!alphanumeric(text[end-1]) || !validIBAN(text[start:end])) {
			end--
		}
		if end == start {
			from = start + 1
			continue
		}
		out.WriteString(text[done:start])
		out.WriteString(numberPlaceholder)
		done, from = end, end
	}
	out.WriteString(text[done:])
	return out.String()
}

// validIBAN checks the length and the check number (ISO 13616, mod 97) of an IBAN that may have
// separators.
func validIBAN(s string) bool {
	compact := make([]byte, 0, len(s))
	for i := range len(s) {
		if alphanumeric(s[i]) {
			compact = append(compact, s[i])
		}
	}
	if len(compact) < 15 || len(compact) > 34 {
		return false
	}
	rest := 0
	for i := range len(compact) {
		c := compact[(i+4)%len(compact)]
		if c <= '9' {
			rest = (rest*10 + int(c-'0')) % 97
		} else {
			rest = (rest*100 + int(c|0x20-'a') + 10) % 97
		}
	}
	return rest == 1
}
