package app

import "github.com/egoist/mygo/ui"

// colorTheme is a named palette the listener can choose in Appearance
// settings. Theme IDs are stored in settings.json.
type colorTheme struct {
	id   string
	name string
	dark bool
	pal  palette
}

// colorThemes lists the built-in color themes after the default System/Light/Dark
// appearance. Their values come from the upstream palettes.
var colorThemes = []colorTheme{
	{
		id:   "catppuccin-mocha",
		name: "Catppuccin Mocha",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#1e1e2e"),
			sidebar:   ui.Hex("#181825"),
			text:      ui.Hex("#cdd6f4"),
			muted:     ui.Hex("#a6adc8"),
			faint:     ui.Hex("#6c7086"),
			hairline:  ui.RGBA(205, 214, 244, 0.08),
			hover:     ui.RGBA(205, 214, 244, 0.06),
			press:     ui.RGBA(205, 214, 244, 0.12),
			accent:    ui.Hex("#cba6f7"),
			onAccent:  ui.Hex("#11111b"),
			cardShade: ui.RGBA(17, 17, 27, 0.5),
			popFill:   ui.Hex("#313244"),
			popEdge:   ui.RGBA(205, 214, 244, 0.14),
		},
	},
	{
		id:   "catppuccin-macchiato",
		name: "Catppuccin Macchiato",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#24273a"),
			sidebar:   ui.Hex("#1e2030"),
			text:      ui.Hex("#cad3f5"),
			muted:     ui.Hex("#a5adcb"),
			faint:     ui.Hex("#6e738d"),
			hairline:  ui.RGBA(202, 211, 245, 0.08),
			hover:     ui.RGBA(202, 211, 245, 0.06),
			press:     ui.RGBA(202, 211, 245, 0.12),
			accent:    ui.Hex("#c6a0f6"),
			onAccent:  ui.Hex("#181926"),
			cardShade: ui.RGBA(24, 25, 38, 0.5),
			popFill:   ui.Hex("#363a4f"),
			popEdge:   ui.RGBA(202, 211, 245, 0.14),
		},
	},
	{
		id:   "catppuccin-frappe",
		name: "Catppuccin Frappé",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#303446"),
			sidebar:   ui.Hex("#292c3c"),
			text:      ui.Hex("#c6d0f5"),
			muted:     ui.Hex("#a5adce"),
			faint:     ui.Hex("#737994"),
			hairline:  ui.RGBA(198, 208, 245, 0.09),
			hover:     ui.RGBA(198, 208, 245, 0.06),
			press:     ui.RGBA(198, 208, 245, 0.12),
			accent:    ui.Hex("#ca9ee6"),
			onAccent:  ui.Hex("#232634"),
			cardShade: ui.RGBA(35, 38, 52, 0.45),
			popFill:   ui.Hex("#414559"),
			popEdge:   ui.RGBA(198, 208, 245, 0.14),
		},
	},
	{
		id:   "catppuccin-latte",
		name: "Catppuccin Latte",
		dark: false,
		pal: palette{
			bg:        ui.Hex("#eff1f5"),
			sidebar:   ui.Hex("#e6e9ef"),
			text:      ui.Hex("#4c4f69"),
			muted:     ui.Hex("#6c6f85"),
			faint:     ui.Hex("#9ca0b0"),
			hairline:  ui.RGBA(76, 79, 105, 0.1),
			hover:     ui.RGBA(76, 79, 105, 0.06),
			press:     ui.RGBA(76, 79, 105, 0.11),
			accent:    ui.Hex("#8839ef"),
			onAccent:  ui.Hex("#ffffff"),
			cardShade: ui.RGBA(76, 79, 105, 0.16),
			popFill:   ui.Hex("#dce0e8"),
			popEdge:   ui.RGBA(76, 79, 105, 0.15),
		},
	},
	{
		id:   "gruvbox-dark",
		name: "Gruvbox Dark",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#282828"),
			sidebar:   ui.Hex("#1d2021"),
			text:      ui.Hex("#ebdbb2"),
			muted:     ui.Hex("#bdae93"),
			faint:     ui.Hex("#7c6f64"),
			hairline:  ui.RGBA(235, 219, 178, 0.09),
			hover:     ui.RGBA(235, 219, 178, 0.06),
			press:     ui.RGBA(235, 219, 178, 0.12),
			accent:    ui.Hex("#fe8019"),
			onAccent:  ui.Hex("#1d2021"),
			cardShade: ui.RGBA(0, 0, 0, 0.48),
			popFill:   ui.Hex("#3c3836"),
			popEdge:   ui.RGBA(235, 219, 178, 0.14),
		},
	},
	{
		id:   "gruvbox-light",
		name: "Gruvbox Light",
		dark: false,
		pal: palette{
			bg:        ui.Hex("#fbf1c7"),
			sidebar:   ui.Hex("#f2e5bc"),
			text:      ui.Hex("#3c3836"),
			muted:     ui.Hex("#665c54"),
			faint:     ui.Hex("#928374"),
			hairline:  ui.RGBA(60, 56, 54, 0.12),
			hover:     ui.RGBA(60, 56, 54, 0.06),
			press:     ui.RGBA(60, 56, 54, 0.11),
			accent:    ui.Hex("#d65d0e"),
			onAccent:  ui.Hex("#fbf1c7"),
			cardShade: ui.RGBA(60, 56, 54, 0.16),
			popFill:   ui.Hex("#ebdbb2"),
			popEdge:   ui.RGBA(60, 56, 54, 0.16),
		},
	},
	{
		id:   "tokyo-night",
		name: "Tokyo Night",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#1a1b26"),
			sidebar:   ui.Hex("#16161e"),
			text:      ui.Hex("#c0caf5"),
			muted:     ui.Hex("#9aa5ce"),
			faint:     ui.Hex("#565f89"),
			hairline:  ui.RGBA(192, 202, 245, 0.09),
			hover:     ui.RGBA(192, 202, 245, 0.06),
			press:     ui.RGBA(192, 202, 245, 0.12),
			accent:    ui.Hex("#7aa2f7"),
			onAccent:  ui.Hex("#15161e"),
			cardShade: ui.RGBA(0, 0, 0, 0.5),
			popFill:   ui.Hex("#24283b"),
			popEdge:   ui.RGBA(192, 202, 245, 0.14),
		},
	},
	{
		id:   "nord",
		name: "Nord",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#2e3440"),
			sidebar:   ui.Hex("#272c36"),
			text:      ui.Hex("#eceff4"),
			muted:     ui.Hex("#b8c2d1"),
			faint:     ui.Hex("#7b88a1"),
			hairline:  ui.RGBA(236, 239, 244, 0.09),
			hover:     ui.RGBA(236, 239, 244, 0.06),
			press:     ui.RGBA(236, 239, 244, 0.12),
			accent:    ui.Hex("#88c0d0"),
			onAccent:  ui.Hex("#2e3440"),
			cardShade: ui.RGBA(0, 0, 0, 0.42),
			popFill:   ui.Hex("#3b4252"),
			popEdge:   ui.RGBA(236, 239, 244, 0.14),
		},
	},
	{
		id:   "dracula",
		name: "Dracula",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#282a36"),
			sidebar:   ui.Hex("#21222c"),
			text:      ui.Hex("#f8f8f2"),
			muted:     ui.Hex("#bfbfe0"),
			faint:     ui.Hex("#6272a4"),
			hairline:  ui.RGBA(248, 248, 242, 0.09),
			hover:     ui.RGBA(248, 248, 242, 0.06),
			press:     ui.RGBA(98, 114, 164, 0.25),
			accent:    ui.Hex("#bd93f9"),
			onAccent:  ui.Hex("#21222c"),
			cardShade: ui.RGBA(0, 0, 0, 0.48),
			popFill:   ui.Hex("#343746"),
			popEdge:   ui.RGBA(248, 248, 242, 0.14),
		},
	},
	{
		id:   "rose-pine",
		name: "Rosé Pine",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#191724"),
			sidebar:   ui.Hex("#1f1d2e"),
			text:      ui.Hex("#e0def4"),
			muted:     ui.Hex("#908caa"),
			faint:     ui.Hex("#6e6a86"),
			hairline:  ui.RGBA(224, 222, 244, 0.08),
			hover:     ui.RGBA(224, 222, 244, 0.06),
			press:     ui.RGBA(224, 222, 244, 0.12),
			accent:    ui.Hex("#ebbcba"),
			onAccent:  ui.Hex("#191724"),
			cardShade: ui.RGBA(0, 0, 0, 0.52),
			popFill:   ui.Hex("#26233a"),
			popEdge:   ui.RGBA(224, 222, 244, 0.14),
		},
	},
	{
		id:   "solarized-dark",
		name: "Solarized Dark",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#002b36"),
			sidebar:   ui.Hex("#073642"),
			text:      ui.Hex("#eee8d5"),
			muted:     ui.Hex("#93a1a1"),
			faint:     ui.Hex("#586e75"),
			hairline:  ui.RGBA(238, 232, 213, 0.09),
			hover:     ui.RGBA(238, 232, 213, 0.06),
			press:     ui.RGBA(238, 232, 213, 0.12),
			accent:    ui.Hex("#268bd2"),
			onAccent:  ui.Hex("#fdf6e3"),
			cardShade: ui.RGBA(0, 0, 0, 0.48),
			popFill:   ui.Hex("#0b4150"),
			popEdge:   ui.RGBA(238, 232, 213, 0.14),
		},
	},
	{
		id:   "one-dark",
		name: "One Dark",
		dark: true,
		pal: palette{
			dark:      true,
			bg:        ui.Hex("#282c34"),
			sidebar:   ui.Hex("#21252b"),
			text:      ui.Hex("#abb2bf"),
			muted:     ui.Hex("#828997"),
			faint:     ui.Hex("#5c6370"),
			hairline:  ui.RGBA(171, 178, 191, 0.1),
			hover:     ui.RGBA(171, 178, 191, 0.07),
			press:     ui.RGBA(171, 178, 191, 0.13),
			accent:    ui.Hex("#61afef"),
			onAccent:  ui.Hex("#21252b"),
			cardShade: ui.RGBA(0, 0, 0, 0.45),
			popFill:   ui.Hex("#323842"),
			popEdge:   ui.RGBA(171, 178, 191, 0.14),
		},
	},
}

func lookupTheme(id string) (colorTheme, bool) {
	for _, th := range colorThemes {
		if th.id == id {
			return th, true
		}
	}
	return colorTheme{}, false
}

// paletteForTheme returns the chosen custom theme's palette, or falls back to
// paletteFor(t) when no custom theme is selected or the ID is unknown.
func paletteForTheme(id string, t *ui.Theme) palette {
	if th, ok := lookupTheme(id); ok {
		return th.pal
	}
	return paletteFor(t)
}
