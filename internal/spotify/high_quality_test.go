package spotify

import (
	"sync"
	"testing"
)

// LicenceGranted locks the session downgrade only for the probing track's
// lowest-bitrate audio licence; unrelated tracks, 256k licences, or empty URIs
// do not lock it, so a double-403 on the probing track still restores 256k.
func TestHighQualityDowngradeStateMachine(t *testing.T) {
	SetHighQuality(true)
	t.Cleanup(func() { SetHighQuality(false) })

	const trackA = "spotify:track:a"
	const trackB = "spotify:track:b"

	if !useHighQuality(trackA) || !useHighQuality(trackB) {
		t.Fatal("initial state: want high quality enabled for all tracks")
	}
	ep0 := HighQualityEpoch()

	// 256k refused on trackA enters probing and bumps epoch.
	if !Downgrade(trackA, 256000) {
		t.Fatal("Downgrade(trackA, 256000) = false, want true")
	}
	if HighQualityEpoch() == ep0 {
		t.Fatal("epoch did not change on Downgrade")
	}
	if useHighQuality(trackA) || useHighQuality(trackB) {
		t.Fatal("during probe: want 128k for both probing and subsequent tracks")
	}

	// Unrelated track, 256k bitrate, or empty URI must not confirm the probe.
	if LicenceGranted(trackB, 128000) {
		t.Fatal("LicenceGranted accepted unrelated track")
	}
	if LicenceGranted(trackA, 256000) {
		t.Fatal("LicenceGranted accepted 256k bitrate")
	}
	if LicenceGranted("", 128000) {
		t.Fatal("LicenceGranted accepted empty URI")
	}

	// Double-403 on trackA restores 256k for other tracks while keeping trackA denied.
	ep1 := HighQualityEpoch()
	if !UndoDowngrade(trackA) {
		t.Fatal("UndoDowngrade(trackA) = false, want true")
	}
	if HighQualityEpoch() == ep1 {
		t.Fatal("epoch did not change on UndoDowngrade")
	}
	if useHighQuality(trackA) {
		t.Fatal("trackA should remain denied at 256k after refusal")
	}
	if !useHighQuality(trackB) {
		t.Fatal("trackB should use 256k after UndoDowngrade")
	}

	// Downgrade on trackB, then confirm with trackB's 128k licence.
	if !Downgrade(trackB, 256000) {
		t.Fatal("Downgrade(trackB, 256000) = false, want true")
	}
	if !LicenceGranted(trackB, 128000) {
		t.Fatal("LicenceGranted(trackB, 128000) = false, want true")
	}
	if UndoDowngrade(trackB) {
		t.Fatal("UndoDowngrade succeeded after LicenceGranted")
	}
	if CancelDowngradeProbe("spotify:track:c") {
		t.Fatal("CancelDowngradeProbe succeeded after LicenceGranted")
	}

	// A late 256k refusal once already downgraded must not bump the epoch and
	// invalidate already-prefetched 128k media.
	epLocked := HighQualityEpoch()
	if !Downgrade("spotify:track:late", 256000) {
		t.Fatal("late Downgrade on unrefused track returned false")
	}
	if HighQualityEpoch() != epLocked {
		t.Fatal("late Downgrade bumped epoch while already downgraded")
	}

	// SignOut and SetIdentity reset the session downgrade.
	SignOut()
	if !useHighQuality(trackA) || !useHighQuality(trackB) {
		t.Fatal("SignOut did not reset high quality refusals")
	}
	if !Downgrade(trackA, 256000) || !LicenceGranted(trackA, 128000) {
		t.Fatal("failed to re-confirm downgrade")
	}
	SetIdentity(Identity{Token: "next"})
	t.Cleanup(func() { SetIdentity(Identity{}) })
	if !useHighQuality(trackA) || !useHighQuality(trackB) {
		t.Fatal("SetIdentity did not reset high quality refusals")
	}
}

// An account granted 256k once is Premium: a track refused it later plays at
// 128k alone, rather than taking the rest of the session down with it.
func TestHighQualityPremiumRefusalIsTheTracksAlone(t *testing.T) {
	SetHighQuality(true)
	t.Cleanup(func() { SetHighQuality(false) })

	LicenceGranted("spotify:track:a", 256000)
	if !Downgrade("spotify:track:b", 256000) {
		t.Fatal("the refused track is not asked for again at 128k")
	}
	LicenceGranted("spotify:track:b", 128000)
	if useHighQuality("spotify:track:b") {
		t.Error("the refused track is asked for at 256k again")
	}
	if !useHighQuality("spotify:track:c") {
		t.Error("one refusal keeps a Premium account at 128k")
	}
}

// CancelDowngradeProbe cancels an incomplete probe when switching to a
// different track, but leaves it intact when retrying the same track.
func TestHighQualityCancelProbe(t *testing.T) {
	SetHighQuality(true)
	t.Cleanup(func() { SetHighQuality(false) })

	const trackA = "spotify:track:a"
	const trackB = "spotify:track:b"

	if !Downgrade(trackA, 256000) {
		t.Fatal("Downgrade(trackA, 256000) = false")
	}
	if CancelDowngradeProbe(trackA) {
		t.Fatal("CancelDowngradeProbe cancelled probe on same track")
	}
	if useHighQuality(trackB) {
		t.Fatal("probe should still be active when retrying same track")
	}
	ep := HighQualityEpoch()
	if !CancelDowngradeProbe(trackB) {
		t.Fatal("CancelDowngradeProbe(trackB) = false, want true")
	}
	if HighQualityEpoch() == ep {
		t.Fatal("epoch did not change on CancelDowngradeProbe")
	}
	if !useHighQuality(trackB) {
		t.Fatal("trackB should use 256k after probe cancellation")
	}
}

// Concurrent reads and transitions of the high-quality state machine are race-free.
func TestHighQualityConcurrentAccess(t *testing.T) {
	SetHighQuality(true)
	t.Cleanup(func() { SetHighQuality(false) })

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			uri := "spotify:track:" + string(rune('a'+id))
			for range 100 {
				_ = HighQualityEpoch()
				_ = useHighQuality(uri)
				Downgrade(uri, 256000)
				LicenceGranted(uri, 128000)
				UndoDowngrade(uri)
				CancelDowngradeProbe("spotify:track:other")
				if id == 0 {
					SetHighQuality(true)
				}
			}
		}(i)
	}
	wg.Wait()
}
