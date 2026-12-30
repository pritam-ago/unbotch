//go:build !windows

package run

import "time"

// gentle is how long a program asked to end gets before it's killed.
const gentle = 10 * time.Second
