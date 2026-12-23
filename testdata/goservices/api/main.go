// api serves on PORT. NEED_TOKEN=1 makes it require API_TOKEN, from the environment or a .env
// file next to it; DELAY makes it slow to start.
package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	if b, err := os.ReadFile(".env"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
				os.Setenv(k, v)
			}
		}
	}
	if os.Getenv("NEED_TOKEN") == "1" && os.Getenv("API_TOKEN") == "" {
		fmt.Fprintln(os.Stderr, "API_TOKEN isn't set")
		os.Exit(1)
	}
	if d, err := time.ParseDuration(os.Getenv("DELAY")); err == nil {
		fmt.Println("api warming up for", d)
		time.Sleep(d)
	}
	fmt.Println("api serving")
	http.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "hello from api") })
	if err := http.ListenAndServe("127.0.0.1:"+os.Getenv("PORT"), nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
