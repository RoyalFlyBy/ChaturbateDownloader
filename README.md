# ChaturbateDownloader

A CLI Chaturbate.com downloader that records live streams in the best quality the room offers, without the overlays (DMCA notices, stickers and other layers the player puts on top). Built on [go-chaturbate](https://github.com/RoyalFlyBy/go-chaturbate) and [go-downloader](https://github.com/BRUHItsABunny/go-downloader).

## Features

- Records live streams as MPEG-TS without the player overlays, and writes them straight to disk (no FFmpeg needed for `.ts`).
- Stops with the broadcast, after `--cutoff` minutes, or on Ctrl+C.
- Picks the best quality automatically, or lets you choose with `--quality` / `--codec`.
- Watches rooms through Chaturbate's browser push notifications: one room, several, or every room the site announces as going online.
- Uses an imported browser session (`--cookies`) or a saved `login`; the session and push device are stored in the user's config folder.
- Downloads a list of rooms, supports `--proxy`, parallel segments (`--segment_threads`), retries, custom file names and JSON output.
- Checks for newer releases and can update itself with the `update` command.

## Installation

Download the program for your OS from [releases](https://github.com/RoyalFlyBy/ChaturbateDownloader/releases), or build it:

```
go build ./cmd/chaturbate_downloader
```

## Examples

Suppose the stream link is `https://chaturbate.com/mykinkydope/`.

Record indefinitely (until the stream stops, goes private, or you press Ctrl+C):

```sh
chaturbate_downloader "https://chaturbate.com/mykinkydope/"
```

Just the username works too, as it appears in the Chaturbate URL:

```sh
chaturbate_downloader mykinkydope
```

Record only the next 5 minutes of the stream:

```sh
chaturbate_downloader --cutoff 5 "https://chaturbate.com/mykinkydope/"
```

Choose the file name and folder:

```sh
chaturbate_downloader mykinkydope --namefmt "{id}/[chaturbate.com] {id} at {now}"
```

Results in:

```
mykinkydope/[chaturbate.com] mykinkydope at 2023-05-29 02-11-39.ts
```

Pick a quality or codec (see `--list_formats` for what the room offers):

```sh
chaturbate_downloader mykinkydope --quality 720p
chaturbate_downloader mykinkydope --codec h264
```

Record a list of rooms from a text file, one per line:

```sh
chaturbate_downloader --list rooms.txt
```

### Watching for rooms to go live

Log in once (the login and push device are saved in your config folder), or import a browser session:

```sh
chaturbate_downloader login
# or
chaturbate_downloader --cookies "sessionid=...; csrftoken=..."
```

`CHATURBATE_COOKIES` is also accepted if `--cookies` is empty; cookies supplied that way are saved too.

Watch one room, several rooms, or every room the site announces:

```sh
chaturbate_downloader --watch mykinkydope
chaturbate_downloader watch room_one room_two
chaturbate_downloader --watch                 # watch every room going online
```

`--watch` uses Chaturbate's browser push notifications, so the logged-in account must follow the rooms (with browser notifications enabled on the site). The same push device is reused on later runs, so later runs resume the MTalk connection without registering again. Each recording gets its own `--cutoff` and `--timeout`.

### Other flags

| To | Run |
|---|---|
| Put files in a folder | `--output recordings` |
| Pick a quality | `--quality 720p`, after a look at `--list_formats` |
| Pick a codec | `--codec h264` |
| Choose the names | `--namefmt "{id} {now}"` |
| Record faster | `--segment_threads 8` |
| End a recording | Ctrl+C, or `--cutoff 30` for half an hour |
| Stop a live recording after silence | `--timeout 60` (seconds, default 60) |
| Use it from another program | `--progress json` |
| Debug logging | `--debug` (writes `chaturbate_downloader.log`) |
| Get a newer version | `chaturbate_downloader update` (check only: `update --check`) |
| Show the version | `chaturbate_downloader version` |

`--help` has everything. A room name that starts with a dash goes after `--`.

## For developers

Program-friendly output is available with `--progress json`: stdout gets one JSON object per line (`run_started`, `job_planned`, `progress`, `job_finished`, `run_finished`, ...) and warnings go to stderr. Exit codes: `0` OK, `1` failed, `2` wrong command line, `130` canceled. In JSON mode the program also reads commands from stdin, such as `{"cmd":"stop"}`.

The client library, `go-chaturbate`, handles the site; `go-downloader` handles flags, output, resuming, recording and merging. The downloader itself is in `app.go`, `source.go`, `session.go` and `args.go`.

## Notes

- FFmpeg is not needed for `.ts` recordings. It is only used if a merge/convert needs it (and `--ffmpeg_path` can point at it).
- If a `.ts` file doesn't play or seek cleanly, remux it with FFmpeg without re-encoding:

```shell
ffmpeg -i "filename.ts" -c copy "filename_fixed.ts"
```

- Private, password-protected and token/paid shows are not downloaded; the account session is used for the site's push notifications.

## Development

Enable the pre-commit hooks once per clone:

```sh
git config core.hooksPath .githooks
```

## Disclaimer

Use at your own risk.
