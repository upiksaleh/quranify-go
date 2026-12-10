// Command saleh is a terminal Quran companion: browse reciters, surahs and
// collections, stream or download recitations and read the text.
package main

import (
	"os"

	"github.com/ohp1x/saleh-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:]))
}
