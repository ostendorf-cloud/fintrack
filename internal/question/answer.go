// SPDX-License-Identifier: Elastic-2.0

package question

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// The kinds of a part of an answer.
const (
	textPart     = "text"
	amountPart   = "amount"
	percentPart  = "percent"
	datePart     = "date"
	monthPart    = "month"
	countPart    = "count"
	categoryPart = "category"
)

// Part is a piece of an answer: plain text, or a value that the client formats.
type Part struct {
	Kind        string      `json:"kind"`
	Value       string      `json:"value"`
	Currency    string      `json:"currency,omitempty"`
	CategoryIDs []uuid.UUID `json:"category_ids,omitempty"`
}

// values are the values of the results of one question, by their short names.
type values map[string]Part

// named is a value in a result towards the model.
type named struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// add names a value. An empty one gets no name.
func (v values) add(part Part) *named {
	if part.Value == "" {
		return nil
	}
	id := "v" + strconv.Itoa(len(v)+1)
	v[id] = part
	value := part.Value
	if part.Currency != "" {
		value += " " + part.Currency
	}
	return &named{ID: id, Value: value}
}

// maxAnswer is how long a text of the model may be, in characters.
const maxAnswer = 2000

var placeholder = regexp.MustCompile(`\{\{\s*(v[0-9]+)\s*\}\}`)

// largeNumbers are words that stand for a figure. A part of a word counts, as in "zweihundert".
var largeNumbers = []string{"hundred", "thousand", "million", "billion", "hundert", "tausend", "milliarde"}

// percentSigns are the percent and per mille signs of Unicode.
const percentSigns = "%٪‰‱﹪％"

// digitSeparators stand between the digits of one number.
const digitSeparators = ".,'’‘ʼ´`·˙_٫٬，．﹐﹒＇"

// signs are plus and minus and what reads as one. The long dash is punctuation.
const signs = "+-±∓−‐‑‒–⁺⁻₊₋﹢﹣＋－➕➖"

// unseen says that a browser shows no width or no sign of its own for a character, so that it cannot
// keep two figures apart.
func unseen(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r':
		return false
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.M, unicode.Other_Default_Ignorable_Code_Point)
}

// joins says that a text between two filled values lets them read as one number: it holds nothing,
// or only separators of digits and spaces that group them. A plain space keeps them apart.
func joins(between string) bool {
	return !strings.ContainsFunc(between, func(r rune) bool {
		grouping := r != ' ' && unicode.Is(unicode.Zs, r)
		return !unseen(r) && !grouping && !strings.ContainsRune(digitSeparators, r)
	})
}

// signed says that a text ends in a sign, which would turn the filled value after it.
func signed(before string) bool {
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(before, unseen))
	return strings.ContainsRune(signs, last)
}

// ownFigure says that a text of the model holds a figure that no query gave it, or a control of the
// writing direction, which can show a filled value back to front.
func ownFigure(text string) bool {
	if strings.ContainsFunc(text, func(r rune) bool {
		return unicode.In(r, unicode.N, unicode.Sc, unicode.Bidi_Control) || strings.ContainsRune(percentSigns, r)
	}) {
		return true
	}
	// A word cannot hide behind an invisible character or another form of a letter.
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKC.String(text))
	for _, word := range largeNumbers {
		if strings.Contains(plain, word) {
			return true
		}
	}
	return false
}

// render turns a text of the model into parts and fills the placeholders. It refuses a text with a
// name of no value, with a figure of its own or a control of the writing direction, one that puts a
// sign before a value or joins two values to one number, an empty one and a long one.
func render(text string, known values) ([]Part, bool) {
	text = strings.TrimSpace(text)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxAnswer || strings.ContainsRune(text, 0) {
		return nil, false
	}
	var parts []Part
	var own strings.Builder
	plain := func(s string) {
		own.WriteString(s)
		// A placeholder separates words, so that two halves do not read as one.
		own.WriteByte(' ')
		if s != "" {
			parts = append(parts, Part{Kind: textPart, Value: s})
		}
	}
	done := 0
	for _, at := range placeholder.FindAllStringSubmatchIndex(text, -1) {
		value, ok := known[text[at[2]:at[3]]]
		before := text[done:at[0]]
		if !ok || signed(before) || (done > 0 && joins(before)) {
			return nil, false
		}
		plain(before)
		parts = append(parts, value)
		done = at[1]
	}
	plain(text[done:])
	if rest := own.String(); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") || ownFigure(rest) {
		return nil, false
	}
	return parts, true
}
