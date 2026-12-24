package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
)

// How unbotch looks, in one place. The colours match the website: accent orange #ff8f3f, ok
// mint, error red, warn yellow, dim sage. Each is a mid-tone that reads on a dark and on a light
// background. Normal text is never coloured: it keeps the terminal's own colour.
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

var themeColours = map[role]rgb{
	roleAccent: {0xff, 0x8f, 0x3f},
	roleOK:     {0x3d, 0xb8, 0x7c},
	roleBad:    {0xe0, 0x4b, 0x3c},
	roleWarn:   {0xd8, 0xa2, 0x1c},
	roleDim:    {0x86, 0x9c, 0x89},
}

// classic is each role in the 16 colours every terminal has.
var classic = map[role]string{roleAccent: "33", roleOK: "32", roleBad: "31", roleWarn: "33", roleDim: "2"}

// partColours label the parts of unbotch up: each part keeps one, run after run. None is an
// accent, ok, error or warning colour, so a label never reads as a verdict.
var partColours = []rgb{{0x4f, 0xa8, 0xd8}, {0xb0, 0x8c, 0xe8}, {0x3c, 0xb4, 0xb4}, {0xd8, 0x7a, 0xb4}, {0x9c, 0xae, 0x3c}}
var partClassic = []string{"36", "35", "34", "96", "95"}

type depth int

const (
	depthNone depth = iota
	depth16
	depth256
	depthTrue
)

type themeT struct {
	name    string
	depth   depth
	unicode bool // ✓ and ✕ show; else plain letters
	bg      string
}

// paletteFor is the role colours for a background.
func paletteFor(bg string) map[role]rgb { return themeColours }

// partPaletteFor is the part label colours for a background.
func partPaletteFor(bg string) []rgb { return partColours }

// nearest256For is the 256-colour index shown for c.
func nearest256For(c rgb, on []rgb) int { return nearest256(c) }

var theme = themeFor(os.Getenv, isTTY(os.Stderr) && coloursWork(os.Stderr), runtime.GOOS)

// themeFor works out the theme from the environment, whether stderr is a terminal that shows
// colours, and the system.
func themeFor(env func(string) string, tty bool, goos string) themeT {
	th := themeT{name: strings.ToLower(env("UNBOTCH_THEME")), unicode: unicodeShows(env, goos)}
	if th.name == "" {
		th.name = "caddy"
	}
	switch {
	case !tty, env("NO_COLOR") != "", env("CI") != "", env("TERM") == "dumb", th.name == "none":
		th.depth = depthNone
	case th.name == "basic":
		th.depth = depth16
	case env("COLORTERM") == "truecolor" || env("COLORTERM") == "24bit" || env("WT_SESSION") != "":
		th.depth = depthTrue
	case env("TERM_PROGRAM") == "Apple_Terminal":
		th.depth = depth256
	case env("TERM_PROGRAM") == "iTerm.app" || env("TERM_PROGRAM") == "vscode" || env("TERM_PROGRAM") == "WezTerm":
		th.depth = depthTrue
	case goos == "windows": // the Windows 10 and 11 console shows 24-bit colour once escape codes are on
		th.depth = depthTrue
	case strings.Contains(env("TERM"), "256color"):
		th.depth = depth256
	default:
		th.depth = depth16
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
	return th.colourCode(themeColours[r], classic[r])
}

func (th themeT) colourCode(c rgb, basic string) string {
	switch th.depth {
	case depthTrue:
		return fmt.Sprintf("38;2;%d;%d;%d", c.r, c.g, c.b)
	case depth256:
		return fmt.Sprintf("38;5;%d", nearest256(c))
	case depth16:
		return basic
	}
	return ""
}

func (th themeT) paint(r role, s string) string { return th.wrap(th.code(r), s) }

func (th themeT) wrap(code, s string) string {
	if th.depth == depthNone || code == "" || s == "" {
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

// partLabel is a part's name padded to width, in its colour.
func partLabel(name string, width int) string {
	i := partColour(name)
	return theme.wrap(theme.colourCode(partColours[i], partClassic[i]), fmt.Sprintf("%-*s", width, name))
}

// marks: never colour alone. Plain letters where ✓ and ✕ can't show.
func markOK() string {
	if theme.unicode {
		return theme.paint(roleOK, "✓")
	}
	return theme.paint(roleOK, "+")
}

func markBad() string {
	if theme.unicode {
		return theme.paint(roleBad, "✕")
	}
	return theme.paint(roleBad, "x")
}

// caddy is Caddy, unbotch's small repair robot from the website, in text: at most 6 lines.
func caddy(th themeT) string {
	o, d := func(s string) string { return th.paint(roleAccent, s) }, func(s string) string { return th.paint(roleDim, s) }
	return d("    .----.") + "\n" +
		d("   [ ") + o("o") + d("  ") + o("O") + d(" ]--") + o("o") + "\n" +
		d("   /______\\") + "\n" +
		d("      (o)  \\_") + "\n"
}

// styledOut says whether stdout is a terminal with colour on: only then do -v and -h show Caddy.
// Piped, they print what they always have.
func styledOut() bool { return theme.depth != depthNone && isTTY(os.Stdout) }
