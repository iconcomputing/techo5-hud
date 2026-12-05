package main

import (
	"image/color"
	"strings"
)

// Theme is one of the colours a HUD can be drawn in: the accent of its rings and glow, the heart of
// the reply's core, and the colour of the failed frame, which must stand apart from the accent.
type Theme struct {
	Name         string
	Accent, Core color.NRGBA
	Fail         color.NRGBA
}

var failRed = color.NRGBA{0xff, 0x5c, 0x7a, 0xff}

// Cyan is the look the HUD mock-up drew, and the default.
var Cyan = Theme{"Cyan", color.NRGBA{0x38, 0xe1, 0xff, 0xff}, color.NRGBA{0xe8, 0xfb, 0xff, 0xff}, failRed}

// Themes are the colours offered, in the order the setting and the Home Assistant select list them.
var Themes = []Theme{
	Cyan,
	{"Green", color.NRGBA{0x3d, 0xff, 0x8f, 0xff}, color.NRGBA{0xe9, 0xff, 0xf1, 0xff}, failRed},
	{"Amber", color.NRGBA{0xff, 0xb5, 0x2e, 0xff}, color.NRGBA{0xff, 0xf4, 0xe0, 0xff}, failRed},
	{"Red", color.NRGBA{0xff, 0x4d, 0x5e, 0xff}, color.NRGBA{0xff, 0xe9, 0xec, 0xff}, color.NRGBA{0xd8, 0xe2, 0xec, 0xff}},
	{"Purple", color.NRGBA{0xb7, 0x7b, 0xff, 0xff}, color.NRGBA{0xf3, 0xea, 0xff, 0xff}, failRed},
	{"White", color.NRGBA{0xe6, 0xf1, 0xff, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}, failRed},
}

// ThemeNames are the themes' names, as the setting and the select offer them.
func ThemeNames() []string {
	names := make([]string, len(Themes))
	for i, t := range Themes {
		names[i] = t.Name
	}
	return names
}

// ThemeNamed is the theme of this name, any case; false for none.
func ThemeNamed(name string) (Theme, bool) {
	for _, t := range Themes {
		if strings.EqualFold(t.Name, strings.TrimSpace(name)) {
			return t, true
		}
	}
	return Theme{}, false
}
