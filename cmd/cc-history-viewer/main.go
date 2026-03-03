package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/sshomaaa/cc-history-viewer/internal/web"
)

func main() {
	port := flag.Int("port", 8080, "port to listen on")
	flag.Parse()

	if err := web.Serve(*port); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
