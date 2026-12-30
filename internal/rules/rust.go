package rules

import (
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

func rustRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`panicked at ([^\s:]+):(\d+):\d+:\n(.+)`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: "panic: " + m[3], File: m[1], Line: checks.Atoi(m[2])}
	}
	if m := checks.Find(`(?m)^error(?:\[(E\d+)\])?: (.+)$`, r.Out); m != nil {
		if bunError.MatchString(r.Out) || notRust.MatchString(m[2]) {
			return nil // Bun prints a program's own error that way too
		}
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + m[2]}
		if m[1] != "" {
			d.Advise("for the full explanation: rustc --explain %s", m[1])
		}
		return d
	}
	return nil
}

// rustSetup explains what a machine lacks to build a Rust project, before its own code matters.
func rustSetup(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find("(?m)^error: linker `([^`]+)` not found", r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Rust needs a C toolchain to link programs, and it couldn't find " + m[1]}
		if !checks.Has(m[1]) {
			d.Check("%s isn't on your PATH", m[1])
		}
		if m[1] == "link.exe" || runtime.GOOS == "windows" {
			d.Advise("install Visual Studio's C++ build tools (Desktop development with C++), then open a new terminal")
		} else if runtime.GOOS == "darwin" {
			d.Advise("install Apple's command line tools: xcode-select --install")
		} else {
			d.Advise("install one (Debian and Ubuntu: sudo apt install build-essential; Fedora: sudo dnf install gcc)")
		}
		return d
	}
	if strings.Contains(r.Out, "failed to run custom build command for `openssl-sys") {
		d := &checks.Diagnosis{Cause: "the crate openssl-sys needs OpenSSL's development files, and couldn't find them"}
		if runtime.GOOS != "windows" && !checks.Has("pkg-config") {
			d.Check("pkg-config, which it looks with, isn't installed either")
		}
		switch runtime.GOOS {
		case "windows":
			d.Advise("install OpenSSL (vcpkg install openssl, or a full installer) and set OPENSSL_DIR to its folder")
		case "darwin":
			d.Advise("brew install openssl@3 pkg-config")
		default:
			d.Advise("install them (Debian and Ubuntu: sudo apt install libssl-dev pkg-config; Fedora: sudo dnf install openssl-devel)")
		}
		return d
	}
	if m := checks.Find(`(?m)^error: rustc (\S+) is not supported by the following packages?:\n((?:\s+\S+ requires rustc \S+\n?)+)`, r.Out); m != nil {
		n := checks.Find(`(\S+) requires rustc (\S+)`, m[2])
		d := &checks.Diagnosis{Cause: n[1] + " needs Rust " + n[2] + " or newer, and this is Rust " + m[1]}
		if checks.Has("rustup") {
			d.Check("rustup is installed, so it can update Rust")
			d.Advise("rustup update stable")
		} else {
			d.Advise("update Rust with your package manager, or install it with rustup (rustup.rs)")
		}
		return d
	}
	return nil
}
