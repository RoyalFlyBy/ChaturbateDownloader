// Command chaturbate_downloader downloads from Chaturbate.
package main

import (
	downloader "github.com/BRUHItsABunny/go-downloader"
	app "github.com/RoyalFlyBy/ChaturbateDownloader"
)

// Set with -ldflags "-X main.version=...". They stay empty in a local build.
var version, commit, ref, buildTime string

func main() {
	app.New(downloader.Build{
		Version: version,
		Commit:  commit,
		Ref:     ref,
		Time:    buildTime,
		Repo:    "https://github.com/RoyalFlyBy/ChaturbateDownloader",
	}).Main()
}
