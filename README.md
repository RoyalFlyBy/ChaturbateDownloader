# ChaturbateDownloader

Records Chaturbate live streams. Built on [go-chaturbate](https://github.com/RoyalFlyBy/go-chaturbate) and [go-downloader](https://github.com/BRUHItsABunny/go-downloader).

```
go build ./cmd/chaturbate_downloader
```

| To | Run |
|---|---|
| Record a room | `chaturbate_downloader <url or name>` |
| Record a list, one per line | `chaturbate_downloader --list rooms.txt` |
| Record when a room goes live | `chaturbate_downloader --watch <name>` |
| Record every room that goes live | `chaturbate_downloader --watch` or `chaturbate_downloader watch` |
| Use a browser session | `--cookies "sessionid=...; csrftoken=..."` or `chaturbate_downloader login` |
| Pick a quality | `--quality 720p`, after a look at `--list_formats` |
| Pick a codec | `--codec h264` |
| Choose the names | `--namefmt "{id} {now}"` |
| Record faster | `--segment_threads 8` |
| End a recording | Ctrl+C, or `--cutoff 30` for half an hour |
| Use it from another program | `--progress json` |

`--watch` uses Chaturbate's browser push notifications. It needs a logged-in session
(`login`, `--cookies`, or the `CHATURBATE_COOKIES` environment variable) and only
notifies for rooms that account follows. The push device is kept next to the login in
the user's configuration folder, so the same subscription is reused on later runs.

`--help` has everything. A room name that starts with a dash goes after `--`.

## Development

Enable the pre-commit hooks once per clone:

```sh
git config core.hooksPath .githooks
```
chaturbate_downloader candy8998 --namefmt "{id}/[chaturbate.com] {id} at {now}" --quality 720p