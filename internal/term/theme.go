// Package term is what unbotch shows and asks in a terminal: the colour theme, yes/no questions,
// and what a Windows console needs.
package term

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// How unbotch looks, in one place. The colours match the website: accent orange #ff8f3f, ok
// mint, error red, warn yellow, dim sage, in shades that reach 4.5:1 against the background
// (see paletteFor). Normal text is never coloured: it keeps the terminal's own colour.
//
// UNBOTCH_THEME=caddy (the default), basic (the 16 classic colours) or none. Colour is off in a
// pipe or a file, in CI, with NO_COLOR, and for TERM=dumb; unbotch report never has any.

type role int

const (
	roleAccent role = iota // what to do next
	roleOK                 // what was checked, what's ready
	roleBad                // what failed
	roleWarn               // what needs a look
	roleDim                // details
)

type rgb struct{ r, g, b uint8 }

// classic is each role in the 16 colours every terminal has.
var classic = map[role]string{roleAccent: "33", roleOK: "32", roleBad: "31", roleWarn: "33", roleDim: "2"}

// partColours label the parts of unbotch up: each part keeps one, run after run. None is an
// accent, ok, error or warning colour, so a label never reads as a verdict.
var partColours = []rgb{{0x4f, 0xa8, 0xd8}, {0xb0, 0x8c, 0xe8}, {0x3c, 0xb4, 0xb4}, {0xd8, 0x7a, 0xb4}, {0x9c, 0xae, 0x3c}}
var partClassic = []string{"36", "35", "34", "96", "95"}

type depth int

const (
	DepthNone depth = iota
	depth16
	depth256
	depthTrue
)

type themeT struct {
	name    string
	Depth   depth
	unicode bool // ✓ and ✕ show; else plain letters
	bg      string
}

// No colour reaches 4.5:1 both on white and on the dark greys terminals use (#0c0c0c,
// #1e1e1e), so there are three palettes. A dark or light background is known only when the
// terminal says it (COLORFGBG) or the user does (UNBOTCH_BACKGROUND=dark or light). Unknown,
// the mid palette reaches 4.5:1 on white and on black.

// darkColours: the website's colours, for a dark background; error red is lighter than the
// site's, to reach 4.5:1 on dark grey.
var darkColours = map[role]rgb{
	roleAccent: {0xff, 0x8f, 0x3f},
	roleOK:     {0x3d, 0xb8, 0x7c},
	roleBad:    {0xe8, 0x7a, 0x6e},
	roleWarn:   {0xd8, 0xa2, 0x1c},
	roleDim:    {0x86, 0x9c, 0x89},
}

// lightColours: the same hues, darker, for a light background.
var lightColours = map[role]rgb{
	roleAccent: {0xa4, 0x44, 0x00},
	roleOK:     {0x24, 0x6e, 0x4a},
	roleBad:    {0xb8, 0x2b, 0x1d},
	roleWarn:   {0x7b, 0x5d, 0x10},
	roleDim:    {0x53, 0x66, 0x56},
}

// midColours: the same hues, as near the middle as they go, for a background not known.
var midColours = map[role]rgb{
	roleAccent: {0xc5, 0x52, 0x00},
	roleOK:     {0x2c, 0x85, 0x59},
	roleBad:    {0xdc, 0x35, 0x25},
	roleWarn:   {0x95, 0x6f, 0x13},
	roleDim:    {0x65, 0x7b, 0x68},
}

var (
	lightParts = []rgb{{0x20, 0x68, 0x8e}, {0x78, 0x3b, 0xd8}, {0x24, 0x6c, 0x6c}, {0xa9, 0x31, 0x7b}, {0x5c, 0x67, 0x23}}
	midParts   = []rgb{{0x26, 0x7d, 0xab}, {0x8d, 0x58, 0xde}, {0x2b, 0x81, 0x81}, {0xc7, 0x40, 0x93}, {0x6f, 0x7c, 0x2b}}
)

// paletteFor is the role colours for a background: "dark", "light", or "" (unknown).
func paletteFor(bg string) map[role]rgb {
	switch bg {
	case "dark":
		return darkColours
	case "light":
		return lightColours
	}
	return midColours
}

// partPaletteFor is the part label colours for a background.
func partPaletteFor(bg string) []rgb {
	switch bg {
	case "dark":
		return partColours
	case "light":
		return lightParts
	}
	return midParts
}

// backgroundsFor are the backgrounds a palette must read on.
func backgroundsFor(bg string) []rgb {
	switch bg {
	case "dark":
		return []rgb{{0, 0, 0}, {0x0c, 0x0c, 0x0c}, {0x1e, 0x1e, 0x1e}, {0x28, 0x2c, 0x34}}
	case "light":
		return []rgb{{0xff, 0xff, 0xff}, {0xf5, 0xf5, 0xf5}}
	}
	return []rgb{{0xff, 0xff, 0xff}, {0, 0, 0}}
}

// background is what the terminal or the user says it is: "dark", "light", or "".
func background(env func(string) string) string {
	switch b := strings.ToLower(env("UNBOTCH_BACKGROUND")); b {
	case "dark", "light":
		return b
	}
	// COLORFGBG is "fg;bg" or "fg;default;bg", set by rxvt, Konsole, iTerm2 and others. A
	// background of 0 to 6 or 8 is dark; 7 or 9 to 15 is light.
	f := strings.Split(env("COLORFGBG"), ";")
	n, err := strconv.Atoi(f[len(f)-1])
	switch {
	case err != nil || n < 0 || n > 15:
		return ""
	case n <= 6 || n == 8:
		return "dark"
	}
	return "light"
}

// lum is a colour's relative luminance, as WCAG works out contrast.
func lum(c rgb) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

func contrastRatio(a, b rgb) float64 {
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// xtermColour is one of the 256 xterm colours, from 16 up.
func xtermColour(i int) rgb {
	if i >= 232 {
		v := uint8(8 + 10*(i-232))
		return rgb{v, v, v}
	}
	levels := []uint8{0, 95, 135, 175, 215, 255}
	i -= 16
	return rgb{levels[i/36], levels[i/6%6], levels[i%6]}
}

// nearest256For is the nearest of the 256 colours to c that still reaches 4.5:1 on each of on;
// the nearest, if none does.
func nearest256For(c rgb, on []rgb) int {
	dist := func(x rgb) int {
		d := func(a, b uint8) int { return (int(a) - int(b)) * (int(a) - int(b)) }
		return d(c.r, x.r) + d(c.g, x.g) + d(c.b, x.b)
	}
	best, bestD := nearest256(c), -1
	for i := 16; i < 256; i++ {
		x := xtermColour(i)
		ok := true
		for _, bg := range on {
			if contrastRatio(x, bg) < 4.5 {
				ok = false
				break
			}
		}
		if ok && (bestD < 0 || dist(x) < bestD) {
			best, bestD = i, dist(x)
		}
	}
	return best
}

var Theme = themeFor(os.Getenv, IsTTY(os.Stderr) && coloursWork(os.Stderr), runtime.GOOS)

// themeFor works out the theme from the environment, whether stderr is a terminal that shows
// colours, and the system.
func themeFor(env func(string) string, tty bool, goos string) themeT {
	th := themeT{name: strings.ToLower(env("UNBOTCH_THEME")), unicode: unicodeShows(env, goos), bg: background(env)}
	if th.name == "" {
		th.name = "caddy"
	}
	switch {
	case !tty, env("NO_COLOR") != "", env("CI") != "", env("TERM") == "dumb", th.name == "none":
		th.Depth = DepthNone
	case th.name == "basic":
		th.Depth = depth16
	case env("COLORTERM") == "truecolor" || env("COLORTERM") == "24bit" || env("WT_SESSION") != "":
		th.Depth = depthTrue
	case env("TERM_PROGRAM") == "Apple_Terminal":
		th.Depth = depth256
	case env("TERM_PROGRAM") == "iTerm.app" || env("TERM_PROGRAM") == "vscode" || env("TERM_PROGRAM") == "WezTerm":
		th.Depth = depthTrue
	case goos == "windows": // the Windows 10 and 11 console shows 24-bit colour once escape codes are on
		th.Depth = depthTrue
	case strings.Contains(env("TERM"), "256color"):
		th.Depth = depth256
	default:
		th.Depth = depth16
	}
	return th
}

// unicodeShows says whether ✓ and ✕ will show: a UTF-8 locale, or a Windows console set to
// UTF-8. When it can't tell elsewhere, it assumes so, except on the Linux text console.
func unicodeShows(env func(string) string, goos string) bool {
	if goos == "windows" {
		return consoleUTF8()
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.ToLower(env(k)); v != "" {
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return env("TERM") != "linux"
}

// code is the escape code for a role at the theme's depth, without "\x1b[" and "m".
func (th themeT) code(r role) string {
	return th.colourCode(paletteFor(th.bg)[r], classic[r])
}

func (th themeT) colourCode(c rgb, basic string) string {
	switch th.Depth {
	case depthTrue:
		return fmt.Sprintf("38;2;%d;%d;%d", c.r, c.g, c.b)
	case depth256:
		return fmt.Sprintf("38;5;%d", nearest256For(c, backgroundsFor(th.bg)))
	case depth16:
		return basic
	}
	return ""
}

func (th themeT) paint(r role, s string) string { return th.wrap(th.code(r), s) }

func (th themeT) wrap(code, s string) string {
	if th.Depth == DepthNone || code == "" || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// nearest256 is the closest of the 256 xterm colours: its 6x6x6 cube, or its grey ramp.
func nearest256(c rgb) int {
	levels := []int{0, 95, 135, 175, 215, 255}
	near := func(v uint8) int {
		best := 0
		for i, l := range levels {
			if abs(int(v)-l) < abs(int(v)-levels[best]) {
				best = i
			}
		}
		return best
	}
	r, g, b := near(c.r), near(c.g), near(c.b)
	cube := 16 + 36*r + 6*g + b
	dist := func(x, y, z int) int {
		return (int(c.r)-x)*(int(c.r)-x) + (int(c.g)-y)*(int(c.g)-y) + (int(c.b)-z)*(int(c.b)-z)
	}
	best, bestD := cube, dist(levels[r], levels[g], levels[b])
	for i := 0; i < 24; i++ {
		v := 8 + 10*i
		if d := dist(v, v, v); d < bestD {
			best, bestD = 232+i, d
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// partColour is a part's label colour: the next one, in the order unbotch first shows the
// parts, which is RUN.md's order. So each keeps its colour run after run, and up to five parts
// all differ.
func partColour(name string) int {
	partSeen.Lock()
	defer partSeen.Unlock()
	if i, ok := partSeen.m[name]; ok {
		return i
	}
	i := len(partSeen.m) % len(partColours)
	partSeen.m[name] = i
	return i
}

var partSeen = struct {
	sync.Mutex
	m map[string]int
}{m: map[string]int{}}

// PartLabel is a part's name padded to width, in its colour.
func PartLabel(name string, width int) string {
	i := partColour(name)
	return Theme.wrap(Theme.colourCode(partPaletteFor(Theme.bg)[i], partClassic[i]), fmt.Sprintf("%-*s", width, name))
}

// marks: never colour alone. Plain letters where ✓ and ✕ can't show.
func MarkOK() string {
	if Theme.unicode {
		return Theme.paint(roleOK, "✓")
	}
	return Theme.paint(roleOK, "+")
}

func MarkBad() string {
	if Theme.unicode {
		return Theme.paint(roleBad, "✕")
	}
	return Theme.paint(roleBad, "x")
}

// Caddy is Caddy, unbotch's small repair robot from the website, in text: at most 6 lines.
func Caddy(th themeT) string {
	o, d := func(s string) string { return th.paint(roleAccent, s) }, func(s string) string { return th.paint(roleDim, s) }
	return d("    .----.") + "\n" +
		d("   [ ") + o("o") + d("  ") + o("O") + d(" ]--") + o("o") + "\n" +
		d("   /______\\") + "\n" +
		d("      (o)  \\_") + "\n"
}

// StyledOut says whether stdout is a terminal with colour on: only then do -v and -h show Caddy.
// Piped, they print what they always have.
func StyledOut() bool { return Theme.Depth != DepthNone && IsTTY(os.Stdout) }
