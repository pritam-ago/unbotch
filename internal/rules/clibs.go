package rules

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// cLib is a C or C++ library: the names CMake, pkg-config and the linker know it by, a folder or
// file its headers start with, and its package with apt, Homebrew and vcpkg ("" when there's none).
type cLib struct{ names, headers, apt, brew, vcpkg string }

var cLibs = []cLib{
	{"openssl ssl crypto libssl libcrypto", "openssl/", "libssl-dev", "openssl", "openssl"},
	{"curl libcurl", "curl/", "libcurl4-openssl-dev", "curl", "curl"},
	{"zlib z", "zlib.h", "zlib1g-dev", "zlib", "zlib"},
	{"zstd libzstd", "zstd.h", "libzstd-dev", "zstd", "zstd"},
	{"bz2 bzip2", "bzlib.h", "libbz2-dev", "bzip2", "bzip2"},
	{"lzma liblzma", "lzma.h", "liblzma-dev", "xz", "liblzma"},
	{"png libpng png16", "png.h libpng", "libpng-dev", "libpng", "libpng"},
	{"jpeg libjpeg", "jpeglib.h", "libjpeg-dev", "jpeg-turbo", "libjpeg-turbo"},
	{"tiff libtiff-4", "tiffio.h", "libtiff-dev", "libtiff", "tiff"},
	{"webp libwebp", "webp/", "libwebp-dev", "webp", "libwebp"},
	{"freetype freetype2", "ft2build.h freetype", "libfreetype-dev", "freetype", "freetype"},
	{"fontconfig", "fontconfig/", "libfontconfig-dev", "fontconfig", "fontconfig"},
	{"harfbuzz", "hb.h harfbuzz/", "libharfbuzz-dev", "harfbuzz", "harfbuzz"},
	{"cairo", "cairo.h cairo/", "libcairo2-dev", "cairo", "cairo"},
	{"pango pangocairo", "pango/", "libpango1.0-dev", "pango", "pango"},
	{"glib-2.0 gio-2.0 gobject-2.0 gthread-2.0", "glib.h glib/ gio/", "libglib2.0-dev", "glib", "glib"},
	{"gtk+-3.0", "gtk/", "libgtk-3-dev", "gtk+3", "gtk3"},
	{"gtk4", "", "libgtk-4-dev", "gtk4", "gtk"},
	{"qt5 qt5core qt5widgets", "", "qtbase5-dev", "qt@5", "qt5-base"},
	{"qt6 qt6core qt6widgets", "QApplication QtWidgets/ QtCore/", "qt6-base-dev", "qt", "qtbase"},
	{"sdl2", "SDL2/ SDL.h", "libsdl2-dev", "sdl2", "sdl2"},
	{"sdl2_image", "SDL_image.h", "libsdl2-image-dev", "sdl2_image", "sdl2-image"},
	{"sdl2_mixer", "SDL_mixer.h", "libsdl2-mixer-dev", "sdl2_mixer", "sdl2-mixer"},
	{"sdl2_ttf", "SDL_ttf.h", "libsdl2-ttf-dev", "sdl2_ttf", "sdl2-ttf"},
	{"sdl2_net", "SDL_net.h", "libsdl2-net-dev", "sdl2_net", "sdl2-net"},
	{"sdl3", "SDL3/", "libsdl3-dev", "sdl3", "sdl3"},
	{"sfml", "SFML/", "libsfml-dev", "sfml", "sfml"},
	{"raylib", "raylib.h raymath.h", "", "raylib", "raylib"},
	{"glfw glfw3", "GLFW/", "libglfw3-dev", "glfw", "glfw3"},
	{"glew", "GL/glew.h", "libglew-dev", "glew", "glew"},
	{"glm", "glm/", "libglm-dev", "glm", "glm"},
	{"heif libheif", "libheif/", "libheif-dev", "libheif", "libheif"},
	{"jemalloc", "jemalloc/", "libjemalloc-dev", "jemalloc", "jemalloc"},
	{"asio", "asio.hpp asio/", "libasio-dev", "asio", "asio"},
	{"gdal", "gdal.h gdal/", "libgdal-dev", "gdal", "gdal"},
	{"opengl gl", "GL/", "libgl-dev", "", "opengl"},
	{"glut freeglut", "GL/glut.h GL/freeglut", "freeglut3-dev", "freeglut", "freeglut"},
	{"vulkan", "vulkan/", "libvulkan-dev", "vulkan-loader", "vulkan"},
	{"assimp", "assimp/", "libassimp-dev", "assimp", "assimp"},
	{"x11", "X11/", "libx11-dev", "libx11", ""},
	{"alsa libasound asound", "alsa/", "libasound2-dev", "", ""},
	{"libpulse pulseaudio", "pulse/", "libpulse-dev", "pulseaudio", ""},
	{"openal", "AL/", "libopenal-dev", "openal-soft", "openal-soft"},
	{"portaudio portaudio-2.0", "portaudio.h", "portaudio19-dev", "portaudio", "portaudio"},
	{"libavcodec libavformat libavutil libswscale libavfilter ffmpeg", "libavcodec/ libavformat/ libavutil/ libswscale/", "libavcodec-dev libavformat-dev libavutil-dev libswscale-dev", "ffmpeg", "ffmpeg"},
	{"opencv opencv4", "opencv2/", "libopencv-dev", "opencv", "opencv4"},
	{"boost", "boost/", "libboost-all-dev", "boost", "boost"},
	{"eigen3", "Eigen/", "libeigen3-dev", "eigen", "eigen3"},
	{"fmt", "fmt/", "libfmt-dev", "fmt", "fmt"},
	{"spdlog", "spdlog/", "libspdlog-dev", "spdlog", "spdlog"},
	{"nlohmann_json", "nlohmann/", "nlohmann-json3-dev", "nlohmann-json", "nlohmann-json"},
	{"gtest googletest", "gtest/ gmock/", "libgtest-dev libgmock-dev", "googletest", "gtest"},
	{"catch2", "catch2/", "catch2", "catch2", "catch2"},
	{"benchmark", "benchmark/", "libbenchmark-dev", "google-benchmark", "benchmark"},
	{"yaml-cpp", "yaml-cpp/", "libyaml-cpp-dev", "yaml-cpp", "yaml-cpp"},
	{"protobuf", "google/protobuf/", "libprotobuf-dev protobuf-compiler", "protobuf", "protobuf"},
	{"grpc", "grpcpp/ grpc/", "libgrpc++-dev protobuf-compiler-grpc", "grpc", "grpc"},
	{"sqlite3 sqlite", "sqlite3.h", "libsqlite3-dev", "sqlite", "sqlite3"},
	{"postgresql libpq pq", "libpq-fe.h", "libpq-dev", "libpq", "libpq"},
	{"mysqlclient mysql", "mysql/ mysql.h", "default-libmysqlclient-dev", "mysql-client", "libmysql"},
	{"hiredis", "hiredis/", "libhiredis-dev", "hiredis", "hiredis"},
	{"libxml2 libxml-2.0", "libxml/", "libxml2-dev", "libxml2", "libxml2"},
	{"expat", "expat.h", "libexpat1-dev", "expat", "expat"},
	{"libevent event", "event2/ event.h", "libevent-dev", "libevent", "libevent"},
	{"libuv uv", "uv.h", "libuv1-dev", "libuv", "libuv"},
	{"zeromq libzmq zmq", "zmq.h zmq.hpp", "libzmq3-dev", "zeromq", "zeromq"},
	{"libsodium sodium", "sodium.h", "libsodium-dev", "libsodium", "libsodium"},
	{"libusb-1.0 usb-1.0", "libusb-1.0/ libusb.h", "libusb-1.0-0-dev", "libusb", "libusb"},
	{"ncurses ncursesw curses", "ncurses.h curses.h", "libncurses-dev", "ncurses", ""},
	{"readline", "readline/", "libreadline-dev", "readline", ""},
	{"libffi ffi", "ffi.h", "libffi-dev", "libffi", "libffi"},
	{"gmp", "gmp.h", "libgmp-dev", "gmp", "gmp"},
	{"libpcre2-8 pcre2", "pcre2.h", "libpcre2-dev", "pcre2", "pcre2"},
	{"libpcap pcap", "pcap.h pcap/", "libpcap-dev", "libpcap", ""},
	{"lua lua5.4", "lua.h lua.hpp", "liblua5.4-dev", "lua", "lua"},
	{"python3 python", "Python.h", "python3-dev", "python", "python3"},
	{"tbb", "tbb/", "libtbb-dev", "tbb", "tbb"},
	{"libsystemd systemd", "systemd/", "libsystemd-dev", "", ""},
	{"dbus-1 dbus", "dbus/", "libdbus-1-dev", "dbus", ""},
	{"wayland-client wayland wayland-scanner wayland-server wayland-cursor wayland-egl", "wayland-client", "libwayland-dev", "", ""},
	{"pkgconfig pkg-config", "", "pkg-config", "pkgconf", "pkgconf"},
}

var libOS = runtime.GOOS // tests replace it

// findLib finds a library by one of its names, in any case, or by a header's path.
func findLib(name string) *cLib {
	low := strings.ToLower(name)
	for i, l := range cLibs {
		for _, n := range strings.Fields(l.names) {
			if low == n {
				return &cLibs[i]
			}
		}
	}
	best, long := -1, 0
	if strings.HasSuffix(name, ".h") || strings.HasSuffix(name, ".hpp") || strings.Contains(name, "/") {
		for i, l := range cLibs {
			for _, h := range strings.Fields(l.headers) { // GL/glew.h is GLEW's, not OpenGL's
				if strings.HasPrefix(name, h) && len(h) > long {
					best, long = i, len(h)
				}
			}
		}
	}
	if best < 0 {
		return nil
	}
	return &cLibs[best]
}

// installLib says how to install a library here, or "" when unbotch doesn't know its package.
func installLib(name, goos string) string {
	l := findLib(name)
	switch {
	case l == nil:
		return ""
	case goos == "linux" && l.apt != "":
		return "install it: sudo apt install " + l.apt + " (Debian and Ubuntu; Fedora's names end in -devel)"
	case goos == "darwin" && l.brew != "":
		return "install it: brew install " + l.brew
	case goos == "windows" && l.vcpkg != "":
		return "install it with vcpkg: vcpkg install " + l.vcpkg + ", and give CMake its toolchain file"
	}
	return ""
}

func noLib(name string) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: "the library " + name + " isn't installed, or its development files aren't"}
	if how := installLib(name, libOS); how != "" {
		d.Advise("%s", how)
	} else {
		d.Advise("the project's README usually says where it comes from. On Debian and Ubuntu, apt search %s lists packages: the one ending in -dev is what a build needs", strings.ToLower(name))
	}
	return d
}

// cBuild explains what stops a C or C++ build before the compiler: CMake, Meson, pkg-config,
// make, and a library that isn't here.
func cBuild(t *Target, r *Result) *checks.Diagnosis {
	for _, re := range []string{`Could not find a package configuration file provided by "([^"]+)"`, `Could NOT find (\w+)[^()]*\((?:missing|Required|found)`, `Package '([^']+)', required by '[^']+', not found`, `configure: error: Package '([^']+)' not found`, `Package (\S+) was not found in the pkg-config search path`,
		`(?s)The following required packages were not found:\s+- (\S+)`, `ERROR: Dependency "([^"]+)" not found`, `ld: (?:cannot find -l|library not found for -l|library ')([\w.+-]+)`} {
		if m := checks.Find(re, r.Out); m != nil {
			d := noLib(m[1])
			if f := checks.Find(`(?m)^\s*(?:CMake Error at )?((?:[\w-]+/)*CMakeLists\.txt):(\d+) \((?:find_package|pkg_check_modules)\)`, r.Out); f != nil && checks.Exists(f[1]) {
				d.File, d.Line = f[1], checks.Atoi(f[2])
			}
			return d
		}
	}
	switch {
	case strings.Contains(r.Out, "No cmake_minimum_required command is present"):
		d := &checks.Diagnosis{Cause: "this CMakeLists.txt is part of a bigger CMake project, and doesn't build by itself"}
		d.Advise("run cmake in the folder of the project's top CMakeLists.txt, the one with project()")
		return d
	case strings.Contains(r.Out, "Compatibility with CMake < 3.5 has been removed"):
		d := &checks.Diagnosis{Cause: "the project, or a library in it, was written for a CMake older than 3.5, which CMake 4 no longer supports"}
		d.Fixes = []checks.Fix{{Desc: "run it with CMAKE_POLICY_VERSION_MINIMUM=3.5", Safe: true, Keep: "raise the version in its cmake_minimum_required, or add -DCMAKE_POLICY_VERSION_MINIMUM=3.5",
			Apply: func() error { t.setEnv("CMAKE_POLICY_VERSION_MINIMUM", "3.5"); return nil }}}
		return d
	}
	if m := checks.Find(`(\w+) language not supported by "([^"]+)" generator`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "CMake can't build " + m[1] + " code through " + m[2]}
		d.Advise("use Ninja: install it, delete the build folder, then cmake -B build -G Ninja")
		return d
	}
	if m := checks.Find(`CMake ([\d.]+) or higher is required\.\s+You are running version ([\d.]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the project needs CMake " + m[1] + ", and this is CMake " + m[2]}
		d.Advise("get a newer one from https://cmake.org/download, or: pipx install cmake")
		return d
	}
	if m := checks.Find(`cannot create target "([^"]+)" because another target with the\s+same name already exists`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "two CMake targets are called " + m[1] + ", and a name can be used once"}
		d.Advise("if the project builds for others, it may want an option set or a clean build folder: see its README. In your own project, rename one")
		return d
	}
	if m := checks.Find(`Unknown CMake command "(\w+)"`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "CMake doesn't know the command " + m[1] + ": a file or package that brings it wasn't loaded"}
		if strings.HasPrefix(m[1], "qt") {
			d.Advise("it's Qt's: it comes with find_package(Qt6 COMPONENTS ...) for the part that has it, in the top CMakeLists.txt")
		}
		d.Advise("run cmake in the project's top folder, not in one of its parts")
		return d
	}
	if m := checks.Find(`CMakeCache\.txt directory (\S+) is different than the directory (\S+) where`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "this build folder was made in another folder (" + m[2] + "), and CMake remembers that"}
		d.Advise("the project was moved or copied: delete its build folder's CMakeCache.txt and CMakeFiles, then run cmake again")
		return d
	}
	if m := checks.Find(`(?s)add_subdirectory given source\s+"([^"]+)"\s+which\s+is\s+not\s+an\s+existing\s+directory|The source directory\s+(\S+)\s+does not contain a CMakeLists\.txt`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the folder " + m[1] + filepath.ToSlash(m[2]) + ", which the build uses, is missing or empty"}
		if checks.Exists(".gitmodules") {
			d.Check("the project has git submodules, which a plain git clone leaves empty")
		}
		d.Advise("if it's a git submodule: git submodule update --init --recursive")
		return d
	}
	if m := checks.Find(`(?m)^CMake Error at ((?:[^\s/:]+/)*CMakeLists\.txt):(\d+) \(message\):\s*\n((?:[ \t]*\S[^\n]*\n?)+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the project's own CMake code stopped the build: " + strings.Join(strings.Fields(m[3]), " ")}
		if checks.Exists(m[1]) {
			d.File, d.Line = m[1], checks.Atoi(m[2])
		}
		return d
	}
	if m := checks.Find(`(?m)^(\S+?):(\d+): \*\*\* missing separator`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "a command in the makefile doesn't start with a Tab", File: m[1], Line: checks.Atoi(m[2])}
		d.Advise("make needs a real Tab there, not spaces: some editors change one into the other")
		return d
	}
	return nil
}
