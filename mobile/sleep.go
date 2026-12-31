package mobile

import "time"

// Only the player loop reads or changes the timer. Wall time includes time
// spent suspended on platforms whose monotonic clock stops during sleep.
var sleepDeadline time.Time
var sleepTick *time.Timer

// SetSleep selects minutes, zero to cancel or -1 for the end of the track.
func SetSleep(minutes int64) {
	loop.do(func() {
		switch minutes {
		case -1:
			if remote() || pl.Current() == nil {
				return
			}
		case 0, 15, 30, 45, 60:
		default:
			return
		}
		cancelSleep()
		pl.StopAfterTrack = minutes == -1
		if minutes > 0 {
			sleepDeadline = time.Now().Round(0).Add(time.Duration(minutes) * time.Minute)
			tickSleep()
		}
		phone.host.Changed(state())
	})
}

func cancelSleep() {
	if sleepTick != nil {
		sleepTick.Stop()
		sleepTick = nil
	}
	sleepDeadline = time.Time{}
	pl.StopAfterTrack = false
}

func sleepSeconds() int64 {
	if pl.StopAfterTrack {
		return -1
	}
	if sleepDeadline.IsZero() {
		return 0
	}
	return int64((max(0, time.Until(sleepDeadline)) + time.Second - 1) / time.Second)
}

func tickSleep() {
	deadline := sleepDeadline
	if left := time.Until(deadline); left > 0 {
		sleepTick = time.AfterFunc(min(left, time.Second), func() {
			loop.post(func() {
				if deadline == sleepDeadline {
					tickSleep()
				}
			})
		})
		return
	}
	cancelSleep()
	if phone.current != nil && !remote() {
		// Fade locally even if Connect is reconnecting. Changed reports the pause.
		phone.controller.Here(func() { pl.SetPlaying(false) })
	} else {
		pl.SetPlaying(false)
	}
	phone.host.Changed(state())
}
