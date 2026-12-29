package plan

import (
	"encoding/json"
	"strings"
)

// Prefer a runnable Deno task over package.json in the same folder.
// Keep the task body out of the generated command.
func scanDeno(root, dir string) *Part {
	file := "deno.json"
	if !ExistsIn(root, dir, file) {
		file = "deno.jsonc"
	}
	data := readIn(root, dir, file)
	if data == "" {
		return nil
	}
	if file == "deno.jsonc" {
		data = denoJSON(data)
	}
	var config struct{ Tasks map[string]json.RawMessage }
	if json.Unmarshal([]byte(data), &config) != nil {
		return nil
	}
	for _, name := range []string{"dev", "start"} {
		raw, ok := config.Tasks[name]
		if !ok {
			continue
		}
		var command string
		if json.Unmarshal(raw, &command) != nil {
			var task struct{ Command string }
			if json.Unmarshal(raw, &task) != nil {
				continue
			}
			command = task.Command
		}
		if strings.TrimSpace(command) != "" {
			p := &Part{Name: partName(dir, ""), Folder: dir, Run: "deno task " + name}
			p.guess("run", file+" task "+name)
			return p
		}
	}
	return nil
}

// Blank comments and trailing commas without touching quoted URLs or escapes.
// Leave malformed input for encoding/json to reject.
func denoJSON(s string) string {
	b := []byte(s)
	last := -1
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			for i++; i < len(b); i++ {
				if b[i] == '\\' {
					i++
				} else if b[i] == '"' {
					break
				}
			}
		case '/':
			if i+1 >= len(b) {
				return s
			}
			start := i
			switch b[i+1] {
			case '/':
				for i+1 < len(b) && b[i+1] != '\n' && b[i+1] != '\r' {
					i++
				}
			case '*':
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					return s
				}
				i += end + 3
			default:
				return s
			}
			for j := start; j <= i; j++ {
				b[j] = ' '
			}
			continue
		case ' ', '\t', '\n', '\r':
			continue
		case '}', ']':
			if last >= 0 && b[last] == ',' {
				b[last] = ' '
			}
		}
		last = i
	}
	return string(b)
}
