// worker checks on the api every second. CRASH=1 makes it fail as it starts.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	if os.Getenv("CRASH") == "1" {
		fmt.Fprintln(os.Stderr, "worker: the queue name is missing from its config")
		os.Exit(2)
	}
	fmt.Println("worker running")
	for {
		if r, err := http.Get(os.Getenv("API_URL") + "/hello"); err == nil {
			r.Body.Close()
		}
		time.Sleep(time.Second)
	}
}
