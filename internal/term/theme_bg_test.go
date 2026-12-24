package term

import (
	"fmt"
	"math"
	"testing"
)

// Readable on light terminals too: every colour reaches 4.5:1 against the backgrounds its
// palette is for, at full colour and at the nearest of 256.

func relLum(c rgb) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

func contrast(a, b rgb) float64 {
	x, y := relLum(a), relLum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// xterm256 is the colour of one of the 256 xterm colours, from 16 up.
func xterm256(i int) rgb {
	if i >= 232 {
		v := uint8(8 + 10*(i-232))
		return rgb{v, v, v}
	}
	levels := []uint8{0, 95, 135, 175, 215, 255}
	i -= 16
	return rgb{levels[i/36], levels[i/6%6], levels[i%6]}
}

func TestPalettesReadable(t *testing.T) {
	white, light, black := rgb{0xff, 0xff, 0xff}, rgb{0xf5, 0xf5, 0xf5}, rgb{0, 0, 0}
	dark := []rgb{black, {0x0c, 0x0c, 0x0c}, {0x1e, 0x1e, 0x1e}, {0x28, 0x2c, 0x34}}
	for _, c := range []struct {
		bg  string
		on  []rgb
		why string
	}{
		{"dark", dark, "a dark background: black, Windows Terminal's, VS Code's, One Dark's"},
		{"light", []rgb{white, light}, "a light background"},
		{"", []rgb{white, black}, "unknown: white and black alike"},
	} {
		colours := []rgb{}
		for _, r := range []role{roleAccent, roleOK, roleBad, roleWarn, roleDim} {
			colours = append(colours, paletteFor(c.bg)[r])
		}
		colours = append(colours, partPaletteFor(c.bg)...)
		for _, col := range colours {
			for _, bg := range c.on {
				for _, shown := range []rgb{col, xterm256(nearest256For(col, c.on))} {
					if r := contrast(shown, bg); r < 4.5 {
						t.Errorf("%s: #%02x%02x%02x (shown as #%02x%02x%02x) on #%02x%02x%02x is %.2f:1, under 4.5",
							c.why, col.r, col.g, col.b, shown.r, shown.g, shown.b, bg.r, bg.g, bg.b, r)
					}
				}
			}
		}
	}
}

// The background is known only where the terminal says it: COLORFGBG, or the user's own
// UNBOTCH_BACKGROUND. Otherwise it's unknown.
func TestBackgroundFromEnv(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{nil, ""},
		{map[string]string{"COLORFGBG": "15;0"}, "dark"},
		{map[string]string{"COLORFGBG": "0;15"}, "light"},
		{map[string]string{"COLORFGBG": "0;default;15"}, "light"},
		{map[string]string{"COLORFGBG": "default;default"}, ""},
		{map[string]string{"COLORFGBG": "15;0", "UNBOTCH_BACKGROUND": "light"}, "light"},
		{map[string]string{"UNBOTCH_BACKGROUND": "dark"}, "dark"},
	} {
		env := map[string]string{"COLORTERM": "truecolor"}
		for k, v := range c.env {
			env[k] = v
		}
		if got := themeFor(func(k string) string { return env[k] }, true, "linux").bg; got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
	th := themeT{name: "caddy", Depth: depthTrue, bg: "light"}
	l := paletteFor("light")[roleAccent]
	if got, want := th.code(roleAccent), fmt.Sprintf("38;2;%d;%d;%d", l.r, l.g, l.b); got != want {
		t.Errorf("a light background uses the light palette: %q, want %q", got, want)
	}
}
