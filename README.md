# ChaturbateDownloader

Records Chaturbate live streams. Built on [go-chaturbate](https://github.com/RoyalFlyBy/go-chaturbate) and [go-downloader](https://github.com/BRUHItsABunny/go-downloader).

```
go build ./cmd/chaturbate_downloader
```

| To | Run |
|---|---|
| Record a room | `chaturbate_downloader <url or name>` |
| Record a list, one per line | `chaturbate_downloader --list rooms.txt` |
| Pick a quality | `--quality 720p`, after a look at `--list_formats` |
| Pick a codec | `--codec h264` |
| Choose the names | `--namefmt "{id} {now}"` |
| Record faster | `--segment_threads 8` |
| End a recording | Ctrl+C, or `--cutoff 30` for half an hour |
| Use it from another program | `--progress json` |

`--help` has everything. A room name that starts with a dash goes after `--`.

## Development

Enable the pre-commit hooks once per clone:

```sh
git config core.hooksPath .githooks
```
