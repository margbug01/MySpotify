package mobile

import "sync"

// serial runs what is posted to it one at a time, in order, on a goroutine
// of its own: the player's main thread, which it takes everything it does
// to be on. Posting never blocks, so the player may post from within.
type serial struct {
	mu   sync.Mutex
	jobs []func()
	wake chan struct{}
}

func newSerial() *serial {
	s := &serial{wake: make(chan struct{}, 1)}
	go s.run()
	return s
}

func (s *serial) post(fn func()) {
	s.mu.Lock()
	s.jobs = append(s.jobs, fn)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// do runs fn on the loop and waits for it.
func (s *serial) do(fn func()) {
	done := make(chan struct{})
	s.post(func() { fn(); close(done) })
	<-done
}

func (s *serial) run() {
	for range s.wake {
		for {
			s.mu.Lock()
			if len(s.jobs) == 0 {
				s.mu.Unlock()
				break
			}
			fn := s.jobs[0]
			s.jobs = s.jobs[1:]
			s.mu.Unlock()
			fn()
		}
	}
}
