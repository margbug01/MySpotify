//go:build !darwin

package app

import "vinyl/internal/player"

func configureNativeAudio(*player.Player) {}
