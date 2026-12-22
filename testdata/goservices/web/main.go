// web serves on PORT.
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	fmt.Println("web serving")
	if err := http.ListenAndServe("127.0.0.1:"+os.Getenv("PORT"), nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
