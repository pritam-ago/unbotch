package plan

import (
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Ports the public projects of 2026-12-30 opened where the plan said another.
func TestDevServerPorts(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  int
	}{
		{"react-router reads Vite's config", map[string]string{"package.json": `{"name":"a","scripts":{"dev":"react-router dev"},"dependencies":{"react-router":"7"},"devDependencies":{"vite":"8"}}`,
			"vite.config.ts": "export default defineConfig({\n  server: { port: 3001, strictPort: true },\n})\n"}, 3001},
		{"astro 2", map[string]string{"package.json": `{"name":"a","scripts":{"dev":"astro dev"},"dependencies":{"astro":"^2.7.0"}}`}, 3000},
		{"astro 7", map[string]string{"package.json": `{"name":"a","scripts":{"dev":"astro dev"},"dependencies":{"astro":"^7.1.0"}}`}, 4321},
		{"wrangler", map[string]string{"package.json": `{"name":"a","scripts":{"dev":"wrangler dev"},"devDependencies":{"wrangler":"4","vite":"8"}}`}, 8787},
		{"expo", map[string]string{"package.json": `{"name":"a","scripts":{"start":"expo start"},"dependencies":{"expo":"54"}}`, ".env": "PORT=5000\n"}, 8081},
		{"react native", map[string]string{"package.json": `{"name":"a","scripts":{"start":"react-native start"},"dependencies":{"react-native":"0.82"}}`}, 8081},
		{"expo with a port", map[string]string{"package.json": `{"name":"a","scripts":{"start":"expo start --port 8090"},"dependencies":{"expo":"54"}}`}, 8090},
	} {
		pl := ScanProject(testkit.Setup(t, c.files))
		if len(pl.Parts) != 1 || pl.Parts[0].Port != c.want {
			t.Errorf("%s: want port %d:\n%s", c.name, c.want, pl.RunMD())
		}
	}
}
