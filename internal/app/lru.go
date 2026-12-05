package app

// touchEvict records key as most-recently-used in order and evicts the oldest
// entries from m when len(m) exceeds limit, skipping keys for which keep
// returns true.
func touchEvict[K comparable, V any](m map[K]V, order *[]K, key K, limit int, keep func(K) bool) {
	s := *order
	for i, k := range s {
		if k == key {
			copy(s[i:], s[i+1:])
			s[len(s)-1] = key
			*order = s
			goto evict
		}
	}
	*order = append(s, key)
evict:
	if len(m) <= limit {
		return
	}
	s = *order
	w := 0
	for _, k := range s {
		if len(m) > limit && (keep == nil || !keep(k)) {
			delete(m, k)
			continue
		}
		s[w] = k
		w++
	}
	clear(s[w:])
	*order = s[:w]
}
