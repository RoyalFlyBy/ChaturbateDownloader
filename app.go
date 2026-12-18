// Package chaturbate_downloader is everything about Chaturbate that its downloader needs.
package chaturbate_downloader

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	gokhttp "github.com/BRUHItsABunny/gOkHttp"
	gokhttp_ja3spoof "github.com/BRUHItsABunny/gOkHttp-ja3spoof"
	gokhttp_client "github.com/BRUHItsABunny/gOkHttp/client"
	downloader "github.com/BRUHItsABunny/go-downloader"
	oohttp "github.com/BRUHItsABunny/oohttp"
	chaturbate "github.com/RoyalFlyBy/go-chaturbate"
	utls "github.com/refraction-networking/utls"
)

// updateKeys is what "cmd/release keygen" of go-downloader printed.
var updateKeys = []string{"zGaW/Jc00sEqmWe96BLqxrLQnfKIeui16x/+3nHEd3w="}

// New returns the downloader.
func New(build downloader.Build) downloader.App {
	account := &account{}
	return downloader.App{
		Name:  "chaturbate_downloader",
		Build: build,
		Targets: []downloader.Target{
			{Flag: "room", Usage: "URL or name of a model's room"},
			{Flag: "watch", Usage: "room to record when the site says it is live", Watch: true},
		},
		// The public key of releases. With it, the program has an update command.
		UpdateKeys: updateKeys,
		Choices: []downloader.Choice{
			{Name: downloader.HLSQuality, Usage: "height of the stream", Rule: downloader.AtMost},
			{Name: downloader.HLSCodec, Usage: "video codec", Rule: downloader.Prefer, Values: []string{"h264", "h265", "av1", "vp9"}},
		},
		Flags:      account.flags,
		Commands:   append(account.commands(), watchCommand()),
		HTTPClient: newHTTPClient,
		New: func(_ context.Context, env downloader.Env) (downloader.Source, error) {
			if err := account.attachSession(env.HTTP); err != nil {
				return nil, err
			}
			client, err := chaturbate.NewChaturbateClient(env.HTTP)
			if err != nil {
				return nil, fmt.Errorf("chaturbate.NewChaturbateClient: %w", err)
			}
			result := &source{client: client, env: env}
			result.setupPush = func(ctx context.Context) (pusher, error) {
				return account.setupPush(ctx, client, env)
			}
			return result, nil
		},
	}
}

// watchCommand waits for the site to say that a room went live. Without a room, it records
// every room the site announces.
func watchCommand() downloader.Command {
	return downloader.Command{
		Name:      "watch",
		Usage:     "record rooms when they go live; with no room, record every room the site announces",
		Downloads: true,
		Run: func(_ context.Context, env *downloader.CommandEnv) error {
			return env.Download("watch", strings.Join(env.Args, ","))
		},
	}
}

// newHTTPClient builds a Chrome-impersonating client. Chaturbate sits behind
// Cloudflare, so the TLS and HTTP/2 fingerprint have to match a browser. The
// proxy goes after the spoof option, since that option replaces the transport.
func newHTTPClient(options downloader.Options) (*http.Client, error) {
	preset := utls.HelloChrome_Auto
	clientOptions := []gokhttp_client.Option{
		gokhttp_ja3spoof.NewJa3SpoofingOptionV2(nil, &preset),
		&gokhttp_ja3spoof.HTTP2ParametersOption{
			HeaderTableSize:       65536,
			EnablePush:            0,
			MaxConcurrentStreams:  -1,
			InitialWindowSize:     6291456,
			MaxFrameSize:          -1,
			MaxHeaderListSize:     262144,
			WindowUpdateIncrement: 15663105,
			HTTP2PriorityFrameSettings: &oohttp.HTTP2PriorityFrameSettings{
				PriorityFrames: []*oohttp.HTTP2Priority{},
				HeaderFrame:    &oohttp.HTTP2Priority{StreamDep: 0, Exclusive: true, Weight: 255},
			},
		},
	}
	if options.Proxy != "" {
		clientOptions = append(clientOptions, gokhttp_client.NewProxyOption(options.Proxy))
	}
	client, err := gokhttp.NewHTTPClient(clientOptions...)
	if err != nil {
		return nil, fmt.Errorf("gokhttp.NewHTTPClient: %w", err)
	}
	return client, nil
}
