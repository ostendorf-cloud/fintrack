// SPDX-License-Identifier: Elastic-2.0

package contract

import "slices"

// ladder holds items by amount and finds the free ones nearest to an amount without looking at the
// others. An item that is taken is skipped from then on. An amount is a number or its rank.
type ladder[T, A any] struct {
	items []T
	// amounts are the ones of the items when the ladder was built. A taken item may change.
	amounts []A
	compare func(a, b A) int
	// same[i] is the first item with the amount of item i.
	same []int
	// up[i] leads to the first free item from i on, and len(items) stands for none. down[i+1] leads
	// to the last free item up to i, plus one, and zero stands for none.
	up, down []int
}

// newLadder sorts items by amount, and equal amounts by order: the first of them is preferred.
func newLadder[T, A any](items []T, amount func(T) A, compare func(a, b A) int, order func(a, b T) int) *ladder[T, A] {
	slices.SortFunc(items, func(a, b T) int {
		if c := compare(amount(a), amount(b)); c != 0 {
			return c
		}
		return order(a, b)
	})
	l := &ladder[T, A]{
		items: items, amounts: make([]A, len(items)), compare: compare,
		same: make([]int, len(items)), up: make([]int, len(items)+1), down: make([]int, len(items)+1),
	}
	for i := range l.up {
		l.up[i], l.down[i] = i, i
	}
	for i, item := range items {
		l.amounts[i], l.same[i] = amount(item), i
		if i > 0 && compare(l.amounts[i-1], l.amounts[i]) == 0 {
			l.same[i] = l.same[i-1]
		}
	}
	return l
}

// root follows the links from i to the one that leads to itself, and shortens the way.
func root(links []int, i int) int {
	for links[i] != i {
		links[i] = links[links[i]]
		i = links[i]
	}
	return i
}

func (l *ladder[T, A]) take(i int) { l.up[i], l.down[i+1] = i+1, i }

// free returns the first item from i on that is not taken, or len(items). gone says that an item was
// taken somewhere else.
func (l *ladder[T, A]) free(i int, gone func(T) bool) int {
	for {
		i = root(l.up, i)
		if i == len(l.items) || gone == nil || !gone(l.items[i]) {
			return i
		}
		l.take(i)
	}
}

// nearest returns the free items closest to target: the one from target on and the one below it, or
// -1 for none. Among equal amounts it is the first by order.
func (l *ladder[T, A]) nearest(target A, gone func(T) bool) (above, below int) {
	at, _ := slices.BinarySearchFunc(l.amounts, target, l.compare)
	above, below = l.free(at, gone), -1
	if above == len(l.items) {
		above = -1
	}
	for {
		last := root(l.down, at) - 1
		if last < 0 {
			return above, below
		}
		// The first free one of the same amount. It is below at unless all of them are gone.
		if i := l.free(l.same[last], gone); i <= last {
			return above, i
		}
	}
}
