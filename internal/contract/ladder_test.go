// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"testing"
)

// A series that was taken and extended gets another amount. The ladder it came from must not see it.
func TestLadderKeepsItsOrderWhenATakenItemChanges(t *testing.T) {
	t.Parallel()
	items := []*int{new(1), new(2), new(3), new(4), new(5)}
	l := newLadder(items, func(p *int) int { return *p }, cmp.Compare[int], func(_, _ *int) int { return 0 })
	l.take(2)
	*items[2] = 0
	if above, below := l.nearest(2, nil); above != 1 || below != 0 {
		t.Errorf("above %d below %d, want 1 and 0", above, below)
	}
	if above, below := l.nearest(3, nil); above != 3 || below != 1 {
		t.Errorf("above %d below %d, want 3 and 1", above, below)
	}
}
