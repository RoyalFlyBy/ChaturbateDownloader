package chaturbate_downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	gokhttp_requests "github.com/BRUHItsABunny/gOkHttp/requests"
	downloader "github.com/BRUHItsABunny/go-downloader"
	chaturbate_api "github.com/RoyalFlyBy/go-chaturbate/api"
	chaturbate_constants "github.com/RoyalFlyBy/go-chaturbate/constants"
	chaturbate_push "github.com/RoyalFlyBy/go-chaturbate/push"
)

// library is what the downloader uses of the client library, so that tests can replace it.
type library interface {
	GetHLSManifest(ctx context.Context, model string, opts ...gokhttp_requests.Option) (*chaturbate_api.HLSManifestResponse, error)
	GetPushCSRFToken(ctx context.Context, opts ...gokhttp_requests.Option) (string, error)
}

// pusher receives the site's push notifications until ctx ends.
type pusher interface {
	Listen(ctx context.Context, handler func(*chaturbate_push.Notification), opts *chaturbate_push.ListenOptions) error
}

// source implements downloader.Source, and downloader.Watcher. Nothing in it changes after
// it was made, since its methods are called from several goroutines.
type source struct {
	client    library
	env       downloader.Env
	setupPush func(ctx context.Context) (pusher, error)
}

// Items implements downloader.Source. A room is one item, so no request is needed here.
func (s *source) Items(_ context.Context, _ downloader.Target, input, _ string) (downloader.Page, error) {
	room, err := roomSlug(input)
	if err != nil {
		return downloader.Page{}, err
	}
	return downloader.Page{Items: []downloader.Item{{ID: room, Title: room}}}, nil
}

// Plan implements downloader.Source. A room that is public is a live stream.
func (s *source) Plan(ctx context.Context, item downloader.Item) (*downloader.Plan, error) {
	manifest, err := s.manifest(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	choice, err := (downloader.HLS{URL: manifest.Url, Headers: streamHeaders()}).Choose(ctx, s.env)
	if err != nil {
		return nil, fmt.Errorf("HLS.Choose: %w", err)
	}
	// The site's master playlist URL can be fetched only once, or the edge answers
	// "w3: session_duplicated". Choose has used this URL to list the qualities, so ask
	// for a fresh one for the recording itself.
	record, err := s.manifest(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	choice.Stream.URL = record.Url
	plan := downloader.LivePlan(item.Title, fileName(item.ID, time.Now()), choice.Stream)
	return choice.Apply(plan), nil
}

// Watch implements downloader.Watcher. It waits for the site to say that a room is online,
// and adds an item then, which starts recording right away. input is a room, or several
// separated by commas, or empty for every room.
func (s *source) Watch(ctx context.Context, _ downloader.Target, input string, add func(downloader.Item)) error {
	var rooms map[string]bool
	if strings.TrimSpace(input) != "" {
		rooms = map[string]bool{}
		for _, part := range strings.Split(input, ",") {
			room, err := roomSlug(part)
			if err != nil {
				return err
			}
			rooms[room] = true
		}
	}
	if s.setupPush == nil {
		return errors.New("push notifications are not set up")
	}
	push, err := s.setupPush(ctx)
	if err != nil {
		return fmt.Errorf("the push notifications: %w", err)
	}
	if rooms == nil {
		s.env.Logger.Info("listening for push notifications of every room going online")
	} else {
		s.env.Logger.Info("listening for push notifications", "rooms", input)
	}
	s.env.Logger.Debug("connecting to MTalk for push notifications")
	var mu sync.Mutex
	seen := map[string]bool{}
	err = push.Listen(ctx, func(notification *chaturbate_push.Notification) {
		notified, online := liveRoom(notification)
		id := notification.GetPersistentId()
		s.env.Logger.Debug("push notification received", "room", notified, "online", online, "persistent_id", id)
		if !online {
			s.env.Logger.Debug("push notification is not a room going online", "persistent_id", id)
			return
		}
		if rooms != nil && !rooms[notified] {
			s.env.Logger.Debug("push notification is for another room", "room", notified, "persistent_id", id)
			return
		}
		// The same push can arrive twice; it is one room going live.
		mu.Lock()
		duplicate := id != "" && seen[id]
		if id != "" {
			seen[id] = true
		}
		mu.Unlock()
		if duplicate {
			s.env.Logger.Debug("push notification arrived twice", "room", notified, "persistent_id", id)
			return
		}
		s.env.Logger.Info("room is online", "room", notified, "persistent_id", id)
		add(downloader.Item{ID: notified, Title: notified, Live: true})
	}, nil)
	if err != nil {
		s.env.Logger.Debug("MTalk connection ended", "error", err)
		return fmt.Errorf("push.Listen: %w", err)
	}
	s.env.Logger.Debug("MTalk connection ended")
	return nil
}

// liveRoom reads which room a push notification is about, when it says that the room went
// online. The notification is the browser one Chaturbate sends: its title ends with
// "is now online!" and its clickUrl is the room's path, with tracking parameters.
func liveRoom(notification *chaturbate_push.Notification) (room string, online bool) {
	if notification == nil || len(notification.RawData) == 0 {
		return "", false
	}
	var payload struct {
		Title   string `json:"title"`
		Options struct {
			Data struct {
				ClickURL string `json:"clickUrl"`
			} `json:"data"`
		} `json:"options"`
	}
	if err := json.Unmarshal(notification.RawData, &payload); err != nil {
		return "", false
	}
	if !strings.Contains(strings.ToLower(payload.Title), "is now online") {
		return "", false
	}
	link, err := url.Parse(payload.Options.Data.ClickURL)
	if err != nil {
		return "", false
	}
	room, err = roomSlug(link.Path)
	if err != nil {
		return "", false
	}
	return room, true
}

func (s *source) manifest(ctx context.Context, room string) (*chaturbate_api.HLSManifestResponse, error) {
	manifest, err := s.client.GetHLSManifest(ctx, room, gokhttp_requests.NewHeaderOption(requestHeaders()))
	if err != nil {
		return nil, fmt.Errorf("client.GetHLSManifest: %w", err)
	}
	if err = checkManifest(manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}

// requestHeaders are the XHR headers the site's AJAX endpoint expects, in Chrome's order.
func requestHeaders() http.Header {
	return chaturbate_api.WithHeaderOrder(chaturbate_api.Headers("", chaturbate_constants.BaseURL))
}

// streamHeaders are what the player sends for the HLS playlist and its segments.
func streamHeaders() http.Header {
	return chaturbate_api.WithHeaderOrder(chaturbate_api.StreamHeaders("", chaturbate_constants.BaseURL))
}

// checkManifest says why a room has nothing to record, if it doesn't.
func checkManifest(manifest *chaturbate_api.HLSManifestResponse) error {
	if !manifest.Success {
		reason := manifest.HiddenMessage
		if reason == "" {
			reason = manifest.RoomStatus
		}
		if reason == "" {
			reason = "no reason given"
		}
		return fmt.Errorf("the site gave no stream: %s", reason)
	}
	if !strings.EqualFold(manifest.RoomStatus, "public") {
		reason := manifest.RoomStatus
		if reason == "" {
			reason = "unknown"
		}
		if manifest.HiddenMessage != "" {
			reason += ": " + manifest.HiddenMessage
		}
		return fmt.Errorf("the room is not public: %s", reason)
	}
	if manifest.Url == "" {
		return errors.New("the room is public but the site gave no stream URL")
	}
	return nil
}

// fileName is the recording's name. The start time keeps a room that goes live again
// from overwriting an earlier recording.
func fileName(room string, started time.Time) string {
	return downloader.FileName(room+" "+started.Format("2006-01-02 15-04-05")) + ".ts"
}

// roomSlug takes a room name, or a URL or path that ends in one.
func roomSlug(input string) (string, error) {
	room, err := chaturbate_api.NormalizeModel(input)
	if err != nil {
		return "", fmt.Errorf("the room: %w", err)
	}
	if strings.ContainsAny(room, "/. ") {
		return "", fmt.Errorf("%q is not a room URL or name", input)
	}
	return room, nil
}
