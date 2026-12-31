package mobile

// SetVideo switches the local player and the tracks after this one.
func SetVideo(on bool) {
	loop.do(func() {
		if !remote() && pl.HasVideo() {
			pl.SetVideo(on)
		}
	})
}

// SetVideoBackground keeps the listener's choice across a screen lock.
func SetVideoBackground(background bool) {
	loop.do(func() {
		if pl != nil {
			pl.SetVideoBackground(background)
		}
	})
}

// VideoError reports a page that failed to load or lost its renderer.
func VideoError() {
	loop.do(func() {
		if pl != nil {
			pl.VideoPageFailed()
		}
	})
}
