// Command v3interbbs runs Global War, SRE, Falcon’s Eye, The Pit, Iron Ox, BRE and Inter-LORD door sessions and league exchange.
package main

import (
	"fmt"
	"github.com/ViSiON-3/vision-3-bbs/internal/interbbs"
	"os"
)

func main() {
	if len(os.Args) == 3 {
		if mode, ok := interbbs.Operation(os.Args[1], os.Args[2]); ok {
			os.Exit(interbbs.Run(mode))
		}
	}
	fmt.Fprintln(os.Stderr, "usage: v3interbbs pit|sre host|play or v3interbbs globalwar|ironox|bre|fe|interlord play|sync|cycle|status")
	os.Exit(2)
}
