package history

import (
	"cmp"
	"slices"
	"time"
)

// A batch constrains the order only of plays with the same instant and
// source. Shared IDs connect these sequences across overlapping downloads.
type instant struct {
	account, source string
	at              time.Time
}

type position struct {
	play *Play
	rank int
}

type sourceOrder map[instant][]position

func orderKey(row *Play) instant {
	return instant{row.MySpotify.Account, row.MySpotify.RecordSource, row.OccurredAt().UTC()}
}

func (o sourceOrder) note(row, known *Play) {
	key := orderKey(row)
	o[key] = append(o[key], position{cmp.Or(known, row), row.MySpotify.SourceOrder})
}

type orderNode struct {
	next           []*orderNode
	incoming, rank int
}

func (c *collection) link(o sourceOrder) {
	for _, group := range o {
		if len(group) < 2 {
			continue
		}
		// Original shards have no ranks. A restored archive can have
		// an earlier row nested in a later play from a different source.
		slices.SortStableFunc(group, func(a, b position) int { return cmp.Compare(a.rank, b.rank) })
		var prev *orderNode
		for _, pos := range group {
			n := c.order[pos.play]
			if n == nil {
				n = &orderNode{rank: 1}
				c.order[pos.play] = n
			}
			if prev != nil && prev != n {
				prev.next = append(prev.next, n)
				n.incoming++
			}
			prev = n
		}
	}
}

// Propagate the longest known chain in topological order. If two files
// contradict each other, fall back to input order at that instant only.
func (c *collection) rank() {
	if len(c.order) == 0 {
		return
	}
	var ready []*orderNode
	for _, n := range c.order {
		if n.incoming == 0 {
			ready = append(ready, n)
		}
	}
	for len(ready) > 0 {
		n := ready[0]
		ready = ready[1:]
		for _, next := range n.next {
			next.rank = max(next.rank, n.rank+1)
			next.incoming--
			if next.incoming == 0 {
				ready = append(ready, next)
			}
		}
	}
	conflicts := make(map[instant]bool)
	for p, n := range c.order {
		if n.incoming != 0 {
			conflicts[orderKey(p)] = true
		}
	}
	// Only reorder slots occupied by peers. A global rank sort would
	// move an assigned play ahead of older, interleaved unassigned rows.
	slots := make(map[instant][]int)
	for i, p := range c.plays {
		n := c.order[p]
		if n == nil {
			continue
		}
		key := orderKey(p)
		if conflicts[key] {
			p.MySpotify.SourceOrder = 0
			continue
		}
		p.MySpotify.SourceOrder = n.rank
		slots[key] = append(slots[key], i)
	}
	for _, indices := range slots {
		peers := make([]*Play, len(indices))
		for i, idx := range indices {
			peers[i] = c.plays[idx]
		}
		slices.SortStableFunc(peers, func(a, b *Play) int { return cmp.Compare(a.MySpotify.SourceOrder, b.MySpotify.SourceOrder) })
		for i, idx := range indices {
			c.plays[idx] = peers[i]
		}
	}
	// Export the resulting order, including independent rows interleaved
	// with these chains. Graph depths alone can tie or omit a singleton.
	ranks := make(map[instant]int, len(slots))
	for _, p := range c.plays {
		key := orderKey(p)
		if len(slots[key]) != 0 {
			ranks[key]++
			p.MySpotify.SourceOrder = ranks[key]
		}
	}
}
