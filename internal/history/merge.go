package history

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"vinyl/internal/history/spotifyimport"
)

type playKey struct{ account, id string }

type collection struct {
	plays      []*Play
	actions    []Action
	byPlay     map[playKey]*Play
	byAction   map[string]int
	incomplete bool
}

func collect(ctx context.Context, dir, account string, actions bool) (*collection, error) {
	c, err := readSources(ctx, dir, account, actions)
	if err == nil {
		err = c.merge(ctx, len(c.plays), nil)
	}
	return c, err
}

func readSources(ctx context.Context, dir, account string, actions bool) (*collection, error) {
	c := &collection{byPlay: make(map[playKey]*Play), byAction: make(map[string]int)}
	local := make(sourceOrder)
	err := readPlays(dir, account, func(p Play) { c.addPlay(&p, local) })
	if err != nil {
		return nil, err
	}
	c.link(local)
	if actions {
		if err := readActions(dir, account, func(a Action) { c.addAction(a) }); err != nil {
			return nil, err
		}
	}
	batchesMu.RLock()
	defer batchesMu.RUnlock()
	list, err := batches(dir, account)
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		if b.Damaged {
			if actions {
				return nil, errInvalidBatch
			}
			c.incomplete = true
			continue
		}
		positions := make(sourceOrder)
		for i := range b.Parts {
			if err := c.readPart(ctx, filepath.Join(importsDir(dir), b.ID), b, i, actions, nil, positions); err != nil {
				return nil, err
			}
		}
		c.link(positions)
	}
	return c, nil
}

func addRefs(first *string, others *[]string, id string, extra ...string) {
	add := func(ref string) {
		if ref == "" || ref == *first {
			return
		}
		if *first == "" {
			*first = ref
		} else if !slices.Contains(*others, ref) {
			*others = append(*others, ref)
		}
	}
	add(id)
	for _, ref := range extra {
		add(ref)
	}
}

func (c *collection) addPlay(p *Play, positions sourceOrder) bool {
	d := &p.MySpotify
	key := playKey{d.Account, d.ID}
	prior := c.byPlay[key]
	if positions != nil {
		positions.note(p, prior, len(c.plays))
	}
	if prior != nil {
		have := &prior.MySpotify
		addRefs(&have.ImportBatchID, &have.OtherBatches, d.ImportBatchID, d.OtherBatches...)
		have.Separate = have.Separate || d.Separate
		return false
	}
	c.byPlay[key] = p
	c.plays = append(c.plays, p)
	return true
}

func (c *collection) addAction(a Action) bool {
	if i, ok := c.byAction[a.ID]; ok {
		have := &c.actions[i]
		addRefs(&have.ImportBatchID, &have.OtherBatches, a.ImportBatchID, a.OtherBatches...)
		return false
	}
	c.byAction[a.ID] = len(c.actions)
	c.actions = append(c.actions, a)
	return true
}

// Compare each part against the existing history independently. This
// bounds preview memory even for an archive of many original downloads.
func (p *Preview) overlap(ctx context.Context, dir, tmp string) error {
	for i := range p.Parts {
		c, err := readSources(ctx, dir, p.Account, true)
		if err != nil {
			return err
		}
		start := len(c.plays)
		if err := c.readPart(ctx, tmp, p.Batch, i, true, p, nil); err != nil {
			return err
		}
		if err := c.merge(ctx, start, p); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (c *collection) readPart(ctx context.Context, dir string, b Batch, index int, actions bool, preview *Preview, positions sourceOrder) error {
	part := b.Parts[index]
	err := readBatchFile(ctx, partPath(dir, "plays.jsonl", index), part.Plays, func(p *Play) error {
		d := &p.MySpotify
		if !validPlay(p, b.Account) || len(d.Merged) != 0 {
			return errInvalidBatch
		}
		addRefs(&d.ImportBatchID, &d.OtherBatches, b.ID)
		if b.Override {
			d.Separate = b.Separate
		}
		if !c.addPlay(p, positions) && preview != nil {
			preview.Duplicates++
		}
		return nil
	})
	if err != nil || !actions {
		return err
	}
	return readBatchFile(ctx, partPath(dir, "actions.jsonl", index), part.Actions, func(a *Action) error {
		if !validAction(a, b.Account) {
			return errInvalidBatch
		}
		addRefs(&a.ImportBatchID, &a.OtherBatches, b.ID)
		if !c.addAction(*a) && preview != nil {
			preview.Duplicates++
		}
		return nil
	})
}

// Prefer a local play (with its play_id links and actual start), then
// extended history (usually a URI and a more precise end), then account data.
func source(p *Play) int {
	switch p.MySpotify.RecordSource {
	case spotifyimport.Account:
		return 2
	case spotifyimport.Extended:
		return 1
	}
	return 0
}

func precision(p *Play) time.Duration {
	switch p.MySpotify.TimePrecision {
	case "minute":
		return time.Minute
	case "second":
		return time.Second
	}
	if d, err := time.ParseDuration(p.MySpotify.TimePrecision); err == nil && d > 0 && d < time.Second {
		return d
	}
	return time.Nanosecond
}

// A title alone is never enough. If both sources give catalogue IDs,
// conflicting IDs rule out a match even when the credits are identical.
func comparePlays(a, b *Play) (possible, match bool) {
	if source(a) == source(b) {
		return false, false
	}
	x, y := a.Track(), b.Track()
	if x.ID != "" && y.ID != "" {
		if x.ID != y.ID {
			return false, false
		}
	} else {
		if x.Name == "" || x.Name != y.Name {
			return false, false
		}
		if len(x.Artists) == 0 || len(y.Artists) == 0 || x.Artists[0].Name == "" || x.Artists[0].Name != y.Artists[0].Name ||
			a.AlbumName != "" && b.AlbumName != "" && a.AlbumName != b.AlbumName {
			return true, false
		}
	}
	unit := max(precision(a), precision(b))
	return true, a.MSPlayed != nil && b.MSPlayed != nil && *a.MSPlayed == *b.MSPlayed &&
		a.TS.Truncate(unit).Equal(b.TS.Truncate(unit))
}

// Compare original rows, never previously combined representatives. Each
// member must have exactly the same set of candidates (including itself)
// with at most one from each source. An ambiguous minute stays separate.
func (c *collection) merge(ctx context.Context, incoming int, preview *Preview) error {
	if preview == nil {
		c.rank()
	}
	minutes := make(map[int64][]int)
	for i, p := range c.plays {
		if !p.TS.IsZero() && p.MySpotify.Account != "" {
			key := p.TS.Truncate(time.Minute).Unix()
			minutes[key] = append(minutes[key], i)
		}
	}
	for _, group := range minutes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(group) < 2 {
			continue
		}
		// Bound the work for pathological inputs with thousands of
		// zero-duration rows in one minute. Keep all such evidence.
		large := len(group) > 128
		if preview != nil {
			// Count each incoming row once, even when its only candidate
			// arrived in the same part. No merged rows are needed here.
			for _, idx := range group {
				if idx < incoming {
					continue
				}
				if large || slices.ContainsFunc(group, func(other int) bool {
					suspect, _ := comparePlays(c.plays[idx], c.plays[other])
					return suspect
				}) {
					preview.Possible++
				}
			}
			continue
		}
		if large {
			continue
		}
		links := make([][]int, len(group))
		for i, idx := range group {
			links[i] = append(links[i], i)
			for j := i + 1; j < len(group); j++ {
				_, match := comparePlays(c.plays[idx], c.plays[group[j]])
				if match {
					links[i] = append(links[i], j)
					links[j] = append(links[j], i)
				}
			}
		}
		for i, set := range links {
			if len(set) < 2 || len(set) > 3 || i != set[0] {
				continue
			}
			best := i
			for _, j := range set {
				p := c.plays[group[j]]
				if !slices.Equal(set, links[j]) || p.MySpotify.Separate {
					best = -1
					break
				}
				if source(p) < source(c.plays[group[best]]) {
					best = j
				}
			}
			if best < 0 {
				continue
			}
			d := &c.plays[group[best]].MySpotify
			for _, j := range set {
				if j != best {
					d.Merged = append(d.Merged, *c.plays[group[j]])
					c.plays[group[j]] = nil
				}
			}
		}
	}
	if preview == nil {
		c.plays = slices.DeleteFunc(c.plays, func(p *Play) bool { return p == nil })
	}
	return ctx.Err()
}
