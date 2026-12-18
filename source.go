package chaturbate_downloader

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	gokhttp_requests "github.com/BRUHItsABunny/gOkHttp/requests"
	downloader "github.com/BRUHItsABunny/go-downloader"
	chaturbate_api "github.com/RoyalFlyBy/go-chaturbate/api"
	chaturbate_constants "github.com/RoyalFlyBy/go-chaturbate/constants"
)

// library is what the downloader uses of the client library, so that tests can replace it.
type library interface {
	GetHLSManifest(ctx context.Context, model string, opts ...gokhttp_requests.Option) (*chaturbate_api.HLSManifestResponse, error)
}

// source implements downloader.Source. Nothing in it changes after it was made, since its
// methods are called from several goroutines.
type source struct {
	client library
	env    downloader.Env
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
