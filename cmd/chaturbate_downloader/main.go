// Command chaturbate_downloader downloads from Chaturbate.
package main

import (
	"os"

	downloader "github.com/BRUHItsABunny/go-downloader"
	app "github.com/RoyalFlyBy/ChaturbateDownloader"
)

// Set with -ldflags "-X main.version=...". They stay empty in a local build.
var version, commit, ref, buildTime string

func main() {
	os.Args = append([]string{os.Args[0]}, app.NormalizeArgs(os.Args[1:])...)
	app.New(downloader.Build{
		Version: version,
		Commit:  commit,
		Ref:     ref,
		Time:    buildTime,
		Repo:    "https://github.com/RoyalFlyBy/ChaturbateDownloader",
	}).Main()
}
