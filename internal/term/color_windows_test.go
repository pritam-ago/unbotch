package term

import (
	"errors"
	"testing"
)

// Colours only when the console understands them: already on, or switched on. The legacy
// console refuses to switch them on, so they stay off there.
func TestColoursFor(t *testing.T) {
	refused := errors.New("the parameter is incorrect")
	for _, c := range []struct {
		name      string
		mode      uint32
		getErr    error
		setErr    error
		want, set bool
	}{
		{"already on", 0x7, nil, nil, true, false},
		{"off, and switched on", 0x3, nil, nil, true, true},
		{"legacy console refuses", 0x3, nil, refused, false, true},
		{"not a console", 0, refused, nil, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			set := false
			got := coloursFor(func() (uint32, error) { return c.mode, c.getErr }, func(m uint32) error {
				set = true
				if m&vtProcessing == 0 || m&c.mode != c.mode {
					t.Errorf("mode 0x%x: keep the old bits and add 0x4", m)
				}
				return c.setErr
			})
			if got != c.want || set != c.set {
				t.Errorf("colours %v (want %v), tried to switch on %v (want %v)", got, c.want, set, c.set)
			}
		})
	}
}
