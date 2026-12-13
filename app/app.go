package app

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/BRUHItsABunny/bunnlog"
	gokhttp "github.com/BRUHItsABunny/gOkHttp"
	gokhttp_download "github.com/BRUHItsABunny/gOkHttp-download"
	gokhttp_ja3spoof "github.com/BRUHItsABunny/gOkHttp-ja3spoof"
	chaturbate_api "github.com/BRUHItsABunny/go-chaturbate/api"
	chaturbate_constants "github.com/BRUHItsABunny/go-chaturbate/constants"
	oohttp "github.com/BRUHItsABunny/oohttp"
	"github.com/BRUHItsABunny/stringvarformatter"
	browserutil "github.com/RoyalFlyBy/go-browser-util"
	utls "github.com/refraction-networking/utls"
)

var FMTVars = []string{
	":SITE",
	":MODEL_NAME", // name of the model
	// DATE will be yyyy-mm-dd
	":DATE_STREAM_STARTED",
	":DATE_DOWNLOAD_STARTED",
	// TIME hh.mm.ss
	":TIME_STREAM_STARTED",
	":TIME_DOWNLOAD_STARTED",
	// TS is a timestamp with maximum accuracy
	":TS_STREAM_STARTED",
	":TS_DOWNLOAD_STARTED",
}

// browserHeaderOrder is the order a Chrome fetch/XHR request sends its headers
// in. Headers absent from a request are skipped; unlisted ones follow.
var browserHeaderOrder = []string{
	"sec-ch-ua",
	"sec-ch-ua-mobile",
	"sec-ch-ua-platform",
	"user-agent",
	"content-type",
	"accept",
	"origin",
	"sec-fetch-site",
	"sec-fetch-mode",
	"sec-fetch-dest",
	"referer",
	"accept-encoding",
	"accept-language",
	"cookie",
}

// pseudoHeaderOrder is Chrome's HTTP/2 pseudo-header order.
var pseudoHeaderOrder = []string{":method", ":authority", ":scheme", ":path"}

type App struct {
	Cfg            *Config
	BLog           *bunnlog.BunnyLog
	DownloadClient *http.Client
	SessionFile    *os.File
	Stats          *gokhttp_download.GlobalDownloadTracker
	NameFormatter  *stringvarformatter.Formatter
}

func NewApp() (*App, error) {
	result := &App{}

	result.ParseCfg()
	err := result.SetupLogger()
	if err != nil {
		return nil, err
	}

	err = result.SetupHTTPClient()
	if err != nil {
		return nil, err
	}

	result.Stats = gokhttp_download.NewGlobalDownloadTracker(time.Duration(15) * time.Second)
	return result, nil
}

func (a *App) ParseCfg() {
	if a.Cfg == nil {
		a.Cfg = &Config{}
	}

	flag.StringVar(&a.Cfg.URL, "url", "", "A model URL or the model ID")
	flag.IntVar(&a.Cfg.TimeOut, "timeout", 15, "How many seconds the downloader will idle for before exiting")
	flag.IntVar(&a.Cfg.CutOff, "cutoff", 0, "How many minutes to record for and then exit.")
	flag.StringVar(&a.Cfg.NameFMT, "namefmt", fmt.Sprintf("[%s] %s at %s-%s", FMTVars[0], FMTVars[1], FMTVars[3], FMTVars[5]), "This can be used to format the final file name using the variables: "+strings.Join(FMTVars, ", "))

	flag.IntVar(&a.Cfg.VideoQuality, "video-quality", 0, "Video quality index (0 = highest quality, sorted by bandwidth descending)")
	flag.IntVar(&a.Cfg.AudioQuality, "audio-quality", 0, "Audio quality index (0 = first matching audio rendition)")

	flag.BoolVar(&a.Cfg.Debug, "debug", false, "This argument is for how verbose the logger will be")
	flag.BoolVar(&a.Cfg.Daemon, "daemon", false, "This argument is for how the UI feedback will be, if set to true it will print JSON")
	flag.BoolVar(&a.Cfg.Version, "version", false, "This argument will print the current version data and exit")
	flag.Parse()

	a.NameFormatter = stringvarformatter.NewFormatter(a.Cfg.NameFMT+".ts", FMTVars...)
}

func (a *App) SetupLogger() error {
	logFile, err := os.Create("ChaturbateDownloader.log")
	if err != nil {
		return err
	}
	var bLog bunnlog.BunnyLog
	if a.Cfg.Debug {
		bLog = bunnlog.GetBunnLog(true, bunnlog.VerbosityDEBUG, log.Ldate|log.Ltime)
	} else {
		bLog = bunnlog.GetBunnLog(false, bunnlog.VerbosityWARNING, log.Ldate|log.Ltime)
	}
	bLog.SetOutputFile(logFile)
	a.BLog = &bLog
	return nil
}

func (a *App) SetupHTTPClient() error {
	var err error
	a.DownloadClient, err = NewSpoofedHTTPClient()
	if err != nil {
		return fmt.Errorf("NewSpoofedHTTPClient: %w", err)
	}
	return nil
}

// NewSpoofedHTTPClient builds a Chrome-impersonating client, following the
// setup gOkHttp-ja3spoof's tests use. HelloChrome_Auto picks the newest preset
// the utls fork ships, so the TLS fingerprint advances with the dependency.
func NewSpoofedHTTPClient() (*http.Client, error) {
	return gokhttp.NewHTTPClient(
		gokhttp_ja3spoof.NewJa3SpoofingOptionV2(nil, &utls.HelloChrome_Auto),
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
	)
}

// DefaultHeaders is the replacement for chaturbate_api.DefaultHeaders: it
// keeps the same shape (browser headers plus the XHR headers when a referrer
// is given) but takes the browser part from go-browser-util's embedded Chrome
// release data, so it tracks the latest stable version.
func DefaultHeaders(referrer string) http.Header {
	h := browserutil.GetBrowserHeaders(nil)
	h.Set("accept", "*/*")
	h.Set("accept-language", "en-US,en;q=0.9")
	h.Set("sec-gpc", "1")
	if len(referrer) > 0 {
		h.Set("referer", referrer)
		h.Set("sec-fetch-site", "same-origin")
		h.Set("sec-fetch-mode", "cors")
		h.Set("sec-fetch-dest", "empty")
		h.Set("x-requested-with", "XMLHttpRequest")
	}

	h[oohttp.HeaderOrderKey] = browserHeaderOrder
	h[oohttp.PHeaderOrderKey] = pseudoHeaderOrder
	return h
}

// GetHLSManifest requests the stream manifest. The chaturbate client library
// builds its headers internally, so the request is built here where they can
// use DefaultHeaders.
func (a *App) GetHLSManifest(ctx context.Context, model string) (*chaturbate_api.HLSManifestResponse, error) {
	req, err := chaturbate_api.RequestGetHLSManifest(ctx, model)
	if err != nil {
		return nil, fmt.Errorf("chaturbate_api.RequestGetHLSManifest: %w", err)
	}
	// Keep the multipart Content-Type the request was built with; only the
	// browser headers are replaced.
	contentType := req.Header.Get("Content-Type")
	req.Header = DefaultHeaders(chaturbate_constants.BaseURL)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := a.DownloadClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("a.DownloadClient.Do: %w", err)
	}
	return chaturbate_api.ObjectParser(chaturbate_api.HLSManifestResponse{}, resp)
}

const versionCacheFile = "version_check.cache"

func checkedVersionToday() bool {
	data, err := os.ReadFile(versionCacheFile)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) == time.Now().Format("2006-01-02")
}

func markVersionChecked() {
	_ = os.WriteFile(versionCacheFile, []byte(time.Now().Format("2006-01-02")), 0666)
}

func (a *App) VersionRoutine() string {
	result := strings.Builder{}
	currentPrompt := CurrentCodeBase.PromptCurrentVersion(CurrentVersion)
	result.WriteString(currentPrompt.Output)

	if checkedVersionToday() {
		return result.String()
	}

	latestVersion, err := CurrentCodeBase.GetLatestVersion(context.Background(), nil)
	if err != nil {
		// A failed version check must not stop the download.
		if a.BLog != nil {
			a.BLog.Debug(fmt.Sprintf("VersionRoutine: CurrentCodeBase.GetLatestVersion: %s", err.Error()))
		}
		return result.String()
	}
	markVersionChecked()

	isOutdated, latestPrompt := CurrentCodeBase.PromptLatestVersion(CurrentVersion, latestVersion)
	if isOutdated {
		result.WriteString("\n")
		result.WriteString(latestPrompt.Output)
		result.WriteString(fmt.Sprintf("You can find more here:\n%s\n", latestPrompt.UpdateURL))
	}
	return result.String()
}
