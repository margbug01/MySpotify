package history

import (
	"cmp"
	"slices"
	"time"
)

// SourceOrder is the last displayed position, useful when a row travels
// nested in a different minute. Only OrderAfter records actual evidence
// from an original file. Independent batches never imply an edge.
type instant struct {
	account, source string
	at              time.Time
}

func orderKey(p *Play) instant {
	return instant{p.MySpotify.Account, p.MySpotify.RecordSource, p.OccurredAt().UTC()}
}

type position struct {
	play       *Play
	slot, rank int
	after      []string
}

type sourceOrder map[instant][]position

func (o sourceOrder) note(row, known *Play, slot int) {
	if known != nil {
		slot = -1
	}
	d := &row.MySpotify
	key := orderKey(row)
	o[key] = append(o[key], position{cmp.Or(known, row), slot, d.SourceOrder, d.OrderAfter})
	d.OrderAfter = nil
}

// Restore the order of new rows within their own slots, leaving earlier
// batches in place. A raw file has no ranks, so its order is evidence.
func (c *collection) link(o sourceOrder) {
	for _, group := range o {
		if len(group) < 2 {
			continue
		}
		var slots []int
		for _, pos := range group {
			if pos.slot >= 0 {
				slots = append(slots, pos.slot)
			}
		}
		slices.SortStableFunc(group, func(a, b position) int { return cmp.Compare(a.rank, b.rank) })
		for i, pos := range group {
			if pos.slot >= 0 {
				c.plays[slots[0]] = pos.play
				slots = slots[1:]
			}
			d := &pos.play.MySpotify
			if pos.rank > 0 {
				d.OrderAfter = append(d.OrderAfter, pos.after...)
			} else if i > 0 {
				d.OrderAfter = append(d.OrderAfter, group[i-1].play.MySpotify.ID)
			}
		}
	}
}

// Rank peers within one account, source and instant. This includes
// independent singletons and conflict fallbacks, so a later split after
// restore cannot move a nested row behind its former neighbours.
func (c *collection) rank() {
	slots := make(map[instant][]int)
	for i, p := range c.plays {
		key := orderKey(p)
		slots[key] = append(slots[key], i)
	}
	for _, indices := range slots {
		if len(indices) < 2 {
			continue
		}
		peers := make([]*Play, len(indices))
		for i, idx := range indices {
			peers[i] = c.plays[idx]
		}
		orderPeers(peers)
		for i, idx := range indices {
			c.plays[idx] = peers[i]
			peers[i].MySpotify.SourceOrder = i + 1
		}
	}
}

// Propagate the longest known chain through shared play IDs. Neither
// transitive ranks nor arbitrary tie breaks become new evidence.
func orderPeers(peers []*Play) {
	type node struct {
		next           []int
		incoming, rank int
	}
	nodes := make([]node, len(peers))
	index := make(map[string]int, len(peers))
	for i, p := range peers {
		index[p.MySpotify.ID] = i
	}
	var ready []int
	for i, p := range peers {
		d := &p.MySpotify
		slices.Sort(d.OrderAfter)
		d.OrderAfter = slices.Compact(d.OrderAfter)
		for _, id := range d.OrderAfter {
			if j, ok := index[id]; ok && j != i {
				nodes[j].next = append(nodes[j].next, i)
				nodes[i].incoming++
			}
		}
		if nodes[i].incoming == 0 {
			ready = append(ready, i)
		}
	}
	for k := 0; k < len(ready); k++ {
		n := &nodes[ready[k]]
		for _, j := range n.next {
			next := &nodes[j]
			next.rank = max(next.rank, n.rank+1)
			next.incoming--
			if next.incoming == 0 {
				ready = append(ready, j)
			}
		}
	}
	if len(ready) != len(peers) {
		return // Contradictory files. Keep this group's stable input order.
	}
	slices.SortStableFunc(peers, func(a, b *Play) int {
		return cmp.Compare(nodes[index[a.MySpotify.ID]].rank, nodes[index[b.MySpotify.ID]].rank)
	})
}
