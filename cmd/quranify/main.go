// Command quranify is a terminal Quran companion: browse reciters, surahs and
// collections, stream or download recitations and read the text.
package main

import (
	"os"

	"github.com/upiksaleh/quranify-go/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:]))
}
