package chaturbate_downloader

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gokhttp_requests "github.com/BRUHItsABunny/gOkHttp/requests"
	downloader "github.com/BRUHItsABunny/go-downloader"
	chaturbate_api "github.com/RoyalFlyBy/go-chaturbate/api"
	chaturbate_push "github.com/RoyalFlyBy/go-chaturbate/push"
)

// fakeLibrary answers with a manifest per room name. Each call gets its own token in the
// stream URL, as the site does, and the test server lets each token be fetched once.
type fakeLibrary struct {
	manifests map[string]*chaturbate_api.HLSManifestResponse
	mu        sync.Mutex
	tokens    int
}

func (f *fakeLibrary) GetHLSManifest(_ context.Context, model string, _ ...gokhttp_requests.Option) (*chaturbate_api.HLSManifestResponse, error) {
	manifest := f.manifests[model]
	if manifest == nil {
		return nil, errors.New("the room does not exist")
	}
	result := *manifest
	if result.Url != "" {
		f.mu.Lock()
		f.tokens++
		result.Url = fmt.Sprintf("%s?token=%d", result.Url, f.tokens)
		f.mu.Unlock()
	}
	return &result, nil
}

func (f *fakeLibrary) GetPushCSRFToken(_ context.Context, _ ...gokhttp_requests.Option) (string, error) {
	return "csrf", nil
}

// fakePush hands one notification to the handler, then ends like a closed connection.
type fakePush struct {
	payload string
}

func (f fakePush) Listen(_ context.Context, handler func(*chaturbate_push.Notification), _ *chaturbate_push.ListenOptions) error {
	handler(&chaturbate_push.Notification{RawData: []byte(f.payload)})
	return nil
}

const masterPlaylist = `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=6000000,RESOLUTION=1920x1080,CODECS="avc1.64002a,mp4a.40.2"
1080.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360,CODECS="avc1.64001e,mp4a.40.2"
360.m3u8
`

const mediaPlaylist = `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-TARGETDURATION:1
#EXTINF:1.0,
seg.ts
#EXT-X-ENDLIST
`

// segment is a short MPEG-TS clip with video and sound, so the recorder can mux it.
var segment = mustDecode("R0AREABC8CUAAcEAAP8B/wAB/IAUSBIBBkZGbXBlZwlTZXJ2aWNlMDF3fEPK//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////9HQAAQAACwDQABwQAAAAHwACqxBLL//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////0dQABAAArAXAAHBAADhAPAAG+EA8AAP4QHwAC9EuZv/////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////R0EAMAdQAAB/IX4AAAAB4AAAgIAFIQAH6LUAAAABCfAAAAABZ0LACtyWwEQAAAMABAAAAwAKPEieAAAAAWjOD8gAAAEGBf//P9xF6b3m2Ui3lizYINkj7u94MjY0IC0gY29yZSAxNjUgLSBILjI2NC9NUEVHLTQgQVZDIGNvZGVjIC0gQ29weWxlZnQgMjAwMy0yMDI1IC0gaHR0cDovL3d3dy52aWRlb2xhbi5vcmcveDI2NC5odG1sIC1HAQARIG9wdGlvbnM6IGNhYmFjPTAgcmVmPTEgZGVibG9jaz0wOjA6MCBhbmFseXNlPTA6MCBtZT1kaWEgc3VibWU9MCBwc3k9MSBwc3lfcmQ9MS4wMDowLjAwIG1peGVkX3JlZj0wIG1lX3JhbmdlPTE2IGNocm9tYV9tZT0xIHRyZWxsaXM9MCA4eDhkY3Q9MCBjcW09MCBkZWFkem9uZT0yMSwxMSBmYXN0X3Bza2lwPTEgY2hyb21hX0cBABJxcF9vZmZzZXQ9MCB0aHJlYWRzPTEgbG9va2FoZWFkX3RocmVhZHM9MSBzbGljZWRfdGhyZWFkcz0wIG5yPTAgZGVjaW1hdGU9MSBpbnRlcmxhY2VkPTAgYmx1cmF5X2NvbXBhdD0wIGNvbnN0cmFpbmVkX2ludHJhPTAgYmZyYW1lcz0wIHdlaWdodHA9MCBrZXlpbnQ9MSBrZXlpbnRfbWluPTEgc2NlbmVjdXQ9MCBpbnRyYV9yRwEAM00A/////////////////////////////////////////////////////////////////////////////////////////////////////2VmcmVzaD0wIHJjPWNyZiBtYnRyZWU9MCBjcmY9MjMuMCBxY29tcD0wLjYwIHFwbWluPTAgcXBtYXg9NjkgcXBzdGVwPTQgaXBfcmF0aW89MS40MCBhcT0wAIAAAAFliIQ6JigACQLJ115HQQEwAUAAAAHAAnGAgAUhAAfYYf/xUEAJn/zeAgBMYXZjNjIuMjkuMTAxAAKglxXK59Z7da4ucSS1wsfT6fS+/fVVVs+U0xcePH5fKbLFx48eOXLli48eMURESEVRRFz/8VBAC9/8ATiM2sjaJWyVslXP89dcf/Wv3641/x4/nzxr+/v/PnjQb/W0dEYxC6BMsIWfkDcWUcRr+Q1/L5AfSiE2Eu/whVhggqJk8XPPF9J1cYvpzscvENRRRUcBAREG4P/xUEAHX/wBOuuK7xz3+z9/b4tw4aXqruw7n986bs2Y2f3IZPgDP7gZPgwz+8I+PgD39yHx8GT7+5f/8VBABt/8AQQriaKlZ+f/7P8f+v/vd61ZM1z1XfwNdFCMCKiiiiiiihi2yNo2EsxIM64hTDz/8VBABz/8AQYrigJ1V8//37//X9dTWtU43O/LvyPlPOc6innnnnnnnUJ5zqKBvpgHuqn5XgHPFg7/8VBABz/8AQYriaKlRwEBEmfb/+5+f/X/3u74lS+vXfxnfwPl8olnMaKKKKKLLl4qwaoUqvWJS9SqZBRw//FQQAbf/AECK4lixVfb/++/9f/LV3pddZvft3XQS886lsz2l7S9KbWlN9KLEsw2Cz2EYtXA//FQQAb//AEIK5Gior5//q9/+v/vd3qJMLv3+gEhITHapQSEhITMEhITM9UUuk4rLkibkuTRh//xUEAHX/wBSCuK5XP7eP+98TV3IkuSQbZPngcvtd9HAQEzZgD//////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////////zj8Nsm8/2L5m8CkjPtG8fYdhsLkxn2jsHgUnP/xUEAG3/wBUCuK5W8zzrVy7lpJckDuh/4f+De8Pw27oP8D3HwbOT7adAzBZZDOwnzDQMgdLg==")

func mustDecode(text string) []byte {
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		panic(err)
	}
	return data
}

// liveServer serves a master playlist with two qualities, and counts what was requested.
func liveServer(t *testing.T) (string, func(path string) int) {
	t.Helper()
	var mu sync.Mutex
	requested := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/master.m3u8":
			// As on the site, a token can fetch the master playlist only once.
			mu.Lock()
			requested[r.URL.RawQuery]++
			fetches := requested[r.URL.RawQuery]
			mu.Unlock()
			if fetches > 1 {
				http.Error(w, "w3: session_duplicated", http.StatusForbidden)
				return
			}
			_, _ = fmt.Fprint(w, masterPlaylist)
		case "/1080.m3u8", "/360.m3u8":
			_, _ = fmt.Fprint(w, mediaPlaylist)
		case "/seg.ts":
			_, _ = w.Write(segment)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return requested[path]
	}
}

// run runs the whole downloader against a fake library, and returns the files it made.
func run(t *testing.T, lib library, args ...string) (code int, output, files string) {
	t.Helper()
	app := New(downloader.Build{})
	app.New = func(_ context.Context, env downloader.Env) (downloader.Source, error) {
		return &source{client: lib, env: env}, nil
	}
	folder := t.TempDir()
	var out, stderr bytes.Buffer
	args = append(args, "--progress=json", "--output="+folder, "--update_check=false")
	code = app.Run(context.Background(), args, downloader.Streams{Out: &out, Err: &stderr}, nil)
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, filepath.Base(entry.Name()))
	}
	return code, out.String() + stderr.String(), strings.Join(names, ", ")
}

func TestDownloads(t *testing.T) {
	server, requested := liveServer(t)
	lib := &fakeLibrary{manifests: map[string]*chaturbate_api.HLSManifestResponse{
		"alice":   {Success: true, RoomStatus: "public", Url: server + "/master.m3u8"},
		"offline": {Success: true, RoomStatus: "offline"},
		"private": {Success: true, RoomStatus: "private", HiddenMessage: "tokens please"},
	}}

	code, output, files := run(t, lib, "--room=https://chaturbate.com/alice/", "--quality=360p", "--namefmt={id} {quality}")
	if code != downloader.ExitOK || files != "alice 360p.ts" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
	if requested("/360.m3u8") == 0 || requested("/1080.m3u8") != 0 {
		t.Errorf("the 360p playlist was wanted, got requests: 360p %d, 1080p %d", requested("/360.m3u8"), requested("/1080.m3u8"))
	}

	code, output, files = run(t, lib, "--room=offline", "--namefmt={id}")
	if code != downloader.ExitFailed || files != "" || !strings.Contains(output, "not public") || !strings.Contains(output, "offline") {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}

	code, output, files = run(t, lib, "--room=private", "--namefmt={id}")
	if code != downloader.ExitFailed || files != "" || !strings.Contains(output, "tokens please") {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}

	// One room that can't be had doesn't keep the others from being downloaded.
	list := filepath.Join(t.TempDir(), "rooms.txt")
	if err := os.WriteFile(list, []byte("# rooms\noffline\nalice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, output, files = run(t, lib, "--list="+list, "--namefmt={id}")
	if code != downloader.ExitFailed || files != "alice.ts" || !strings.Contains(output, "not public") {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
}

func TestWatch(t *testing.T) {
	server, _ := liveServer(t)
	lib := &fakeLibrary{manifests: map[string]*chaturbate_api.HLSManifestResponse{
		"bob": {Success: true, RoomStatus: "public", Url: server + "/master.m3u8"},
	}}
	notification := func(title, clickURL string) string {
		return fmt.Sprintf(`{"title":%q,"options":{"body":"hello","data":{"clickUrl":%q}}}`, title, clickURL)
	}
	runWatch := func(args ...string) (int, string, string) {
		t.Helper()
		app := New(downloader.Build{})
		app.New = func(_ context.Context, env downloader.Env) (downloader.Source, error) {
			return &source{
				client: lib,
				env:    env,
				setupPush: func(context.Context) (pusher, error) {
					return fakePush{payload: notification("bob is now online!", "/bob/?utm_source=push_notification&utm_medium=browser_push")}, nil
				},
			}, nil
		}
		folder := t.TempDir()
		var out, stderr bytes.Buffer
		args = append(args, "--progress=json", "--output="+folder, "--update_check=false")
		code := app.Run(context.Background(), args, downloader.Streams{Out: &out, Err: &stderr}, nil)
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, filepath.Base(entry.Name()))
		}
		return code, out.String() + stderr.String(), strings.Join(names, ", ")
	}

	code, output, files := runWatch("--watch=bob", "--namefmt={id}")
	if code != downloader.ExitOK || files != "bob.ts" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
	// Without a room, every room the site announces is recorded.
	code, output, files = runWatch("watch", "--namefmt={id}")
	if code != downloader.ExitOK || files != "bob.ts" {
		t.Errorf("watch all: code %d, files %q\n%s", code, files, output)
	}
	// Several rooms can be given to the watch command.
	code, output, files = runWatch("watch", "alice", "bob", "--namefmt={id}")
	if code != downloader.ExitOK || files != "bob.ts" {
		t.Errorf("watch rooms: code %d, files %q\n%s", code, files, output)
	}
	// The same notification for another room, or one that is not about going online,
	// starts nothing.
	code, output, files = runWatch("--watch=alice", "--namefmt={id}")
	if code != downloader.ExitOK || files != "" {
		t.Errorf("code %d, files %q\n%s", code, files, output)
	}
	if room, online := liveRoom(&chaturbate_push.Notification{RawData: []byte(notification("bob sent you a message", "/bob/"))}); room != "" || online {
		t.Errorf("a message is not going online: got %q, %v", room, online)
	}
}

func TestNormalizeArgs(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"--watch", "watch"},
		{"--quality=720p --watch", "watch --quality=720p"},
		{"--watch --quality=720p", "watch --quality=720p"},
		{"-watch", "watch"},
		{"--watch=", "watch"},
		{"--watch=bob", "--watch=bob"},
		{"--watch bob", "--watch bob"},
		{"watch bob", "watch bob"},
		{"bob", "bob"},
		{"-- --watch", "-- --watch"},
	}
	for _, c := range cases {
		if got := strings.Join(NormalizeArgs(strings.Fields(c.in)), " "); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLiveRoom(t *testing.T) {
	const sample = `{
	  "options": {
	    "body": "A room just went online",
	    "data": {
	      "clickUrl": "/bob/?utm_source=push_notification\u0026utm_medium=browser_push\u0026utm_campaign=bob"
	    }
	  },
	  "title": "bob is now online!"
	}`
	if room, online := liveRoom(&chaturbate_push.Notification{RawData: []byte(sample)}); room != "bob" || !online {
		t.Errorf("got %q, %v", room, online)
	}
	if _, online := liveRoom(nil); online {
		t.Error("no notification is not going online")
	}
	if _, online := liveRoom(&chaturbate_push.Notification{RawData: []byte("not json")}); online {
		t.Error("broken JSON is not going online")
	}
	if room, online := liveRoom(&chaturbate_push.Notification{RawData: []byte(`{"title":"x is now online!"}`)}); room != "" || online {
		t.Errorf("no clickUrl: got %q, %v", room, online)
	}
}

func TestCheckManifest(t *testing.T) {
	public := &chaturbate_api.HLSManifestResponse{Success: true, RoomStatus: "public", Url: "https://cdn.example/a.m3u8"}
	if err := checkManifest(public); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		manifest *chaturbate_api.HLSManifestResponse
		want     string
	}{
		"offline": {&chaturbate_api.HLSManifestResponse{Success: true, RoomStatus: "offline"}, "offline"},
		"private": {&chaturbate_api.HLSManifestResponse{Success: true, RoomStatus: "private", HiddenMessage: "tokens"}, "tokens"},
		"no URL":  {&chaturbate_api.HLSManifestResponse{Success: true, RoomStatus: "public"}, "no stream URL"},
		"failed":  {&chaturbate_api.HLSManifestResponse{Success: false, HiddenMessage: "wrong"}, "wrong"},
	}
	for name, c := range cases {
		if err := checkManifest(c.manifest); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}

func TestRoomSlug(t *testing.T) {
	for input, want := range map[string]string{
		"alice": "alice", " alice ": "alice",
		"https://chaturbate.com/alice/":     "alice",
		"https://chaturbate.com/alice/?x=1": "alice",
		"/alice/":                           "alice",
		"":                                  "", "  ": "", "a b": "", "https://chaturbate.com": "",
	} {
		got, err := roomSlug(input)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v, want %q", input, got, err, want)
		}
	}
}

func TestFileName(t *testing.T) {
	started := time.Date(2026, 12, 18, 15, 4, 5, 0, time.UTC)
	if got := fileName("alice", started); got != "alice 2026-12-18 15-04-05.ts" {
		t.Errorf("got %q", got)
	}
	if got := fileName("a/b", started); got != "ab 2026-12-18 15-04-05.ts" {
		t.Errorf("a slash in the name became a folder: %q", got)
	}
}
