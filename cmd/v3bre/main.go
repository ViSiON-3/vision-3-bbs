// Command v3bre runs BRE and Inter-LORD door sessions and league exchange.
package main

import (
	"fmt"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: v3bre board.json | play | cycle | initialize | lord-play | lord-cycle | lord-sync")
		os.Exit(2)
	}
	os.Exit(interbbs.Run(os.Args[1]))
}
