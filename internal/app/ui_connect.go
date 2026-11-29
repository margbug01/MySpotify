package app

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

type remoteConnectEntry struct {
	key        string
	sortName   string
	title      string
	subtitle   string
	label      string
	active     bool
	deviceType string
	clusterID  string
	speaker    *spotify.CastSpeaker
}

// connectSurface holds the adaptive colors for the Connect device button and
// its popover, matching either the light/dark main bar or Now Playing's dark
// Liquid Glass over the album-tinted canvas.
type connectSurface struct {
	material  ui.Material
	fill      ui.Color
	edge      ui.Color
	text      ui.Color
	muted     ui.Color
	hover     ui.Color
	activeBg  ui.Color
	accent    ui.Color
	divider   ui.Color
	shadow    ui.Color
	iconColor ui.Color
}

func connectSurfaceForBar(p palette) connectSurface {
	pop := popoverColors(p.dark)
	activeBg := p.accent.Alpha(0.10)
	shadow := ui.RGBA(0, 0, 0, 0.22)
	if p.dark {
		activeBg = p.accent.Alpha(0.16)
		shadow = ui.RGBA(0, 0, 0, 0.42)
	}
	return connectSurface{
		fill:      pop.fill,
		edge:      pop.edge,
		text:      p.text,
		muted:     p.muted,
		hover:     p.press,
		activeBg:  activeBg,
		accent:    p.accent,
		divider:   pop.edge,
		shadow:    shadow,
		iconColor: p.muted,
	}
}

func connectSurfaceForNowPlaying(tint ui.Color) connectSurface {
	// Now Playing always sits on a dark album-tinted backdrop regardless of the
	// system theme, so render dark Liquid Glass with the dark palette's accent.
	accent := paletteFor(ui.DarkTheme()).accent
	return connectSurface{
		material:  glass.Glass{Tint: tint.Mix(ui.Hex("#101014"), 0.72).Alpha(0.16), Clarity: 0.3},
		text:      white.Alpha(0.96),
		muted:     white.Alpha(0.62),
		hover:     white.Alpha(0.12),
		activeBg:  accent.Alpha(0.22),
		accent:    accent,
		divider:   white.Alpha(0.14),
		iconColor: white.Alpha(0.7),
	}
}

func connectDeviceIcon(deviceType string, isCast bool, model string) *ui.SVG {
	switch strings.ToUpper(strings.TrimSpace(deviceType)) {
	case "COMPUTER":
		return iconComputer
	case "SMARTPHONE":
		return iconPhone
	case "TABLET":
		return iconTablet
	case "SPEAKER", "CAST_AUDIO", "AVR", "AUDIO_DONGLE":
		return iconSpeaker
	case "TV", "CAST_VIDEO", "STB", "GAME_CONSOLE":
		return iconTV
	}
	if isCast {
		if strings.Contains(strings.ToLower(model), "tv") {
			return iconTV
		}
		return iconSpeaker
	}
	return iconDevice
}

func buildRemoteConnectEntries(cluster spotify.ConnectCluster, speakers []*spotify.CastSpeaker, selfID string) []remoteConnectEntry {
	matchedClusterIDs := make(map[string]bool)
	var entries []remoteConnectEntry

	for _, spk := range speakers {
		matchedID := matchCastClusterDevice(cluster.Devices, spk.SpotifyDeviceID, selfID, spk.Name, true)
		var devType string
		if matchedID != "" {
			matchedClusterIDs[matchedID] = true
			devType = cluster.Devices[matchedID].Type
		}
		label := spk.Name
		if spk.Model != "" {
			label = spk.Name + " · " + spk.Model
		}
		entries = append(entries, remoteConnectEntry{
			key:        "cast-" + spk.ID,
			sortName:   spk.Name,
			title:      spk.Name,
			subtitle:   spk.Model,
			label:      label,
			active:     matchedID != "" && matchedID == cluster.Active,
			deviceType: devType,
			clusterID:  matchedID,
			speaker:    spk,
		})
	}

	for id, device := range cluster.Devices {
		if matchedClusterIDs[id] || !isPlayableClusterDevice(id, selfID, device) {
			continue
		}
		name := device.Name
		if name == "" {
			name = l10n.T("Spotify 设备")
		}
		entries = append(entries, remoteConnectEntry{
			key:        id,
			sortName:   name,
			title:      name,
			label:      name,
			active:     id == cluster.Active,
			deviceType: device.Type,
			clusterID:  id,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].sortName != entries[j].sortName {
			return entries[i].sortName < entries[j].sortName
		}
		return entries[i].key < entries[j].key
	})

	return entries
}

type connectRow struct {
	key       string
	icon      *ui.SVG
	title     string
	subtitle  string
	label     string
	active    bool
	autoFocus bool
	onClick   func()
}

func renderConnectRow(c *ui.Context, surf connectSurface, item connectRow) {
	row := ui.ButtonBase(c.Key(item.key)).Role(ui.RoleMenuItemRadio).Checked(item.active).Label(item.label).
		Padding(8, 10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if item.autoFocus {
		row.AutoFocus()
	}
	hot := row.Hovered() || row.FocusVisible()
	bg := ui.Transparent
	switch {
	case item.active && hot:
		bg = surf.activeBg.Mix(surf.hover, 0.4)
	case item.active:
		bg = surf.activeBg
	case hot:
		bg = surf.hover
	}
	row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))

	iconColor := surf.muted
	if item.active {
		iconColor = surf.accent
	} else if hot {
		iconColor = surf.text
	}
	weight := 500
	if item.active {
		weight = 600
	}

	row.Children(func() {
		ui.Icon(c, item.icon).Size(16, 16).TextColor(iconColor).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, item.title).FontSize(13).FontWeight(weight).TextColor(surf.text).SingleLine()
			if item.subtitle != "" {
				ui.Text(c, item.subtitle).FontSize(11.5).TextColor(surf.muted).SingleLine()
			}
		})
		if item.active {
			ui.Icon(c, iconCheck).Size(15, 15).TextColor(surf.accent).Shrink(0)
		}
	})
	if row.Clicked() && item.onClick != nil {
		item.onClick()
	}
}

func renderLocalConnectRow(c *ui.Context, a *app, surf connectSurface, state *connectState, cluster spotify.ConnectCluster) {
	title := l10n.T("此电脑")
	renderConnectRow(c, surf, connectRow{
		key:       state.client.ID,
		icon:      iconComputer,
		title:     title,
		subtitle:  appName,
		label:     title + " · " + appName,
		active:    cluster.Active == state.client.ID,
		autoFocus: true,
		onClick: func() {
			target := state.client.ID
			a.connectJob(func() error { return a.transferToDevice(state, target) })
			state.open = false
		},
	})
}

func renderRemoteConnectRow(c *ui.Context, a *app, surf connectSurface, state *connectState, entry remoteConnectEntry) {
	renderConnectRow(c, surf, connectRow{
		key:      entry.key,
		icon:     connectDeviceIcon(entry.deviceType, entry.speaker != nil, entry.subtitle),
		title:    entry.title,
		subtitle: entry.subtitle,
		label:    entry.label,
		active:   entry.active,
		onClick:  func() { activateRemoteConnectEntry(a, state, entry) },
	})
}

func activateRemoteConnectEntry(a *app, state *connectState, entry remoteConnectEntry) {
	if entry.speaker != nil {
		speaker := entry.speaker
		clusterID := entry.clusterID
		a.connectJob(func() error {
			if clusterID != "" {
				if err := a.transferToDevice(state, clusterID); err == nil {
					return nil
				}
			}
			return a.wakeAndTransferCast(state, speaker)
		})
	} else {
		target := entry.clusterID
		a.connectJob(func() error { return a.transferToDevice(state, target) })
	}
	state.open = false
}

// connectButton is the monitor speaker standing for the device the music
// plays on, which opens the picker of the devices in a panel above it; the
// popover, not the bar, is where the device playing names itself. The
// speaker wears the accent while the music plays somewhere other than here.
func (a *app) connectButton(c *ui.Context) {
	a.renderConnectButton(c, "bar", connectSurfaceForBar(a.pal), !a.nowPlaying)
}

// nowPlayingConnectButton places the same device picker beside the volume
// slider in Now Playing, wearing a dark Liquid Glass popover surface.
func (a *app) nowPlayingConnectButton(c *ui.Context, tint ui.Color) {
	// Keep Now Playing's Liquid Glass dark in light mode while preserving appFont.
	theme := *ui.DarkTheme()
	theme.Font = appFont()
	ui.Themed(c.Key("connect-np-theme"), &theme).Background(ui.Transparent).Children(func() {
		a.renderConnectButton(c, "np", connectSurfaceForNowPlaying(tint), a.nowPlaying)
	})
}

func (a *app) renderConnectButton(c *ui.Context, scope string, surf connectSurface, ownPopover bool) {
	state := a.connect
	if state == nil {
		return
	}
	state.mu.RLock()
	cluster := state.cluster
	state.mu.RUnlock()

	color := surf.iconColor
	if state.isRemoteActive() {
		color = surf.accent
	}
	button := iconButton(c.Key("connect-"+scope), iconDevice, 16, color, l10n.T("播放设备"))
	if button.Clicked() {
		state.open = !state.open
		if state.open {
			a.speakersRegistry().Start()
		}
	}
	if !ownPopover {
		return
	}
	const (
		panelW = float32(276)
		arrow  = float32(7)
	)
	btnBounds := button.LayoutBounds()
	btnCX := btnBounds.X + btnBounds.W/2
	hasBtnCX := btnBounds.W > 0
	winW, _ := c.Size()

	ui.PopoverBase(c.Key("connect-menu-"+scope), button, &state.open, func(panel ui.Element) {
		panel.AttachTo(button, ui.AnchorTop, ui.AnchorBottom).
			Width(panelW).Padding(10, 8, 8, 8).TextColor(surf.text).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(l10n.T("选择播放设备")).
			TransformOrigin(0.5, 1).
			Transition(popoverTransition)

		if surf.material != nil {
			panel.Margin(0, 0, 8, 0).Radius(16).Material(surf.material)
		} else {
			panel.Margin(0, 0, arrow+4, 0).Radius(12).
				Background(surf.fill).Border(0.5, surf.edge).Shadow(0, 10, 28, -4, surf.shadow)

			// Compute arrow center relative to the panel's untransformed left edge.
			offsetX := panelW / 2
			if hasBtnCX {
				panelBounds := panel.LayoutBounds()
				if panelBounds.W > 0 {
					offsetX = btnCX - panelBounds.X
				} else if winW > 0 {
					const edge = float32(4)
					expectedLeft := min(max(btnCX-panelW/2, edge), max(edge, winW-edge-panelW))
					offsetX = btnCX - expectedLeft
				}
			}

			panel.Draw(func(p *ui.Painter, r ui.Rect) {
				cx := min(max(r.X+offsetX, r.X+18+arrow), r.X+r.W-18-arrow)
				drawPopoverArrow(p, cx, r.Y+r.H, arrow, surf.fill, surf.edge)
			})
		}
		panel.Children(func() {
			ui.Column(c).Gap(0).Children(func() {
				ui.Row(c).Padding(2, 8, 7, 8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, l10n.T("选择播放设备")).FontSize(13.5).FontWeight(600).TextColor(surf.text)
				})
				ui.Divider(c).Background(surf.divider).Margin(0, 4, 6, 4)

				if state.err != "" {
					ui.Text(c, state.err).FontSize(12).TextColor(surf.accent).Padding(2, 8, 6, 8)
				}
				if !state.receiver || !state.observer {
					ui.Row(c).Padding(8, 8).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconDevice).Size(15, 15).TextColor(surf.muted).Shrink(0)
						ui.Text(c, l10n.T("正在连接 Spotify…")).FontSize(12.5).TextColor(surf.muted)
					})
					return
				}

				ui.Column(c).Gap(2).Children(func() {
					renderLocalConnectRow(c, a, surf, state, cluster)
					entries := buildRemoteConnectEntries(cluster, a.speakersRegistry().Speakers(), state.client.ID)
					for _, entry := range entries {
						renderRemoteConnectRow(c, a, surf, state, entry)
					}
					if len(entries) == 0 {
						ui.Divider(c).Background(surf.divider).Margin(6, 4, 4, 4)
						ui.Text(c, l10n.T("在同账号的手机或网页打开 Spotify")).FontSize(11.5).TextColor(surf.muted).Padding(2, 8, 2, 8)
					}
				})
			})
		})
	})
}
