package chaturbate_downloader

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	firebase "github.com/BRUHItsABunny/go-android-firebase"
	firebase_api "github.com/BRUHItsABunny/go-android-firebase/api"
	downloader "github.com/BRUHItsABunny/go-downloader"
	chaturbate "github.com/RoyalFlyBy/go-chaturbate"
	chaturbate_client "github.com/RoyalFlyBy/go-chaturbate/client"
	chaturbate_constants "github.com/RoyalFlyBy/go-chaturbate/constants"
	chaturbate_push "github.com/RoyalFlyBy/go-chaturbate/push"
	"google.golang.org/protobuf/encoding/protojson"
)

// account keeps the login and the push device of one account between runs.
type account struct {
	name string
	// cookies is a Cookie header for a session that was not saved by a login.
	cookies string
	// folder replaces the user's configuration folder in tests.
	folder string
	mu     sync.Mutex
}

// savedAccount is what the file of an account holds. Cookies are the login; Device is the
// virtual phone that receives the push notifications, so that it stays the same one, and
// PushSubscribed says that Chaturbate accepted its subscription.
type savedAccount struct {
	Cookies        []*http.Cookie  `json:"cookies,omitempty"`
	Device         json.RawMessage `json:"device,omitempty"`
	PushSubscribed bool            `json:"push_subscribed,omitempty"`
}

func (a *account) flags(flags *flag.FlagSet) {
	flags.StringVar(&a.name, "account", "default", "which login to use, for more than one")
	flags.StringVar(&a.cookies, "cookies", "", "Cookie header of a logged-in browser session, instead of a saved login")
}

func (a *account) commands() []downloader.Command {
	return []downloader.Command{
		{Name: "login", Usage: "log in, and remember it", Flags: a.flags, Run: a.login},
		{Name: "logout", Usage: "forget a login", Flags: a.flags, Run: func(context.Context, *downloader.CommandEnv) error { return a.saveCookies(nil) }},
	}
}

func (a *account) path() (string, error) {
	folder := a.folder
	if folder == "" {
		var err error
		if folder, err = os.UserConfigDir(); err != nil {
			return "", fmt.Errorf("os.UserConfigDir: %w", err)
		}
	}
	name := downloader.FileName(a.name)
	if name == "" {
		return "", downloader.UsageErrorf("--account needs a name")
	}
	return filepath.Join(folder, "chaturbate_downloader", name+".json"), nil
}

// loadFile returns the saved account, or an empty one when there is none.
func (a *account) loadFile() (*savedAccount, error) {
	path, err := a.path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path) //nolint:gosec // our own file
	if errors.Is(err, os.ErrNotExist) {
		return &savedAccount{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("os.ReadFile: %w", err)
	}
	result := &savedAccount{}
	if err = json.Unmarshal(data, result); err != nil {
		return nil, fmt.Errorf("the saved login can't be read, log in again: %w", err)
	}
	return result, nil
}

func (a *account) saveFile(saved *savedAccount) error {
	path, err := a.path()
	if err != nil {
		return err
	}
	if len(saved.Cookies) == 0 && len(saved.Device) == 0 && !saved.PushSubscribed {
		if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("os.Remove: %w", err)
		}
		return nil
	}
	data, err := json.Marshal(saved) //nolint:gosec // keeping the session is what this is for
	if err != nil {
		return fmt.Errorf("json.Marshal: %w", err)
	}
	return downloader.SaveFile(path, data, 0o600, true)
}

// change loads the account, lets change edit it, and saves it again.
func (a *account) change(edit func(*savedAccount) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	saved, err := a.loadFile()
	if err != nil {
		return err
	}
	if err = edit(saved); err != nil {
		return err
	}
	return a.saveFile(saved)
}

func (a *account) saveCookies(cookies []*http.Cookie) error {
	return a.change(func(saved *savedAccount) error {
		saved.Cookies = cookies
		return nil
	})
}

// loadPush returns the saved push device, or nil when there is none yet, and whether
// Chaturbate accepted its subscription.
func (a *account) loadPush() (*firebase_api.FirebaseDevice, bool, error) {
	saved, err := a.loadFile()
	if err != nil {
		return nil, false, err
	}
	if len(saved.Device) == 0 {
		return nil, false, nil
	}
	device := new(firebase_api.FirebaseDevice)
	if err = protojson.Unmarshal(saved.Device, device); err != nil {
		return nil, false, fmt.Errorf("the saved push device can't be read: %w", err)
	}
	return device, saved.PushSubscribed, nil
}

// savePush saves the device and whether Chaturbate accepted its subscription.
func (a *account) savePush(device *firebase_api.FirebaseDevice, subscribed bool) error {
	data, err := protojson.Marshal(device)
	if err != nil {
		return fmt.Errorf("protojson.Marshal: %w", err)
	}
	return a.change(func(saved *savedAccount) error {
		saved.Device = data
		saved.PushSubscribed = subscribed
		return nil
	})
}

// saveDevice saves the device, keeping the subscription state as it is.
func (a *account) saveDevice(device *firebase_api.FirebaseDevice) error {
	data, err := protojson.Marshal(device)
	if err != nil {
		return fmt.Errorf("protojson.Marshal: %w", err)
	}
	return a.change(func(saved *savedAccount) error {
		saved.Device = data
		return nil
	})
}

// attachSession gives the client a cookie jar, with the cookies of --cookies or of the
// saved login in it.
func (a *account) attachSession(client *http.Client) error {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return fmt.Errorf("cookiejar.New: %w", err)
	}
	baseURL, err := url.Parse(chaturbate_constants.BaseURL)
	if err != nil {
		return fmt.Errorf("url.Parse: %w", err)
	}
	header := strings.TrimSpace(a.cookies)
	if header == "" {
		header = strings.TrimSpace(os.Getenv("CHATURBATE_COOKIES"))
	}
	if header != "" {
		cookies := chaturbate_client.ParseCookieHeader(header)
		jar.SetCookies(baseURL, cookies)
		if err = a.saveCookies(jar.Cookies(baseURL)); err != nil {
			return fmt.Errorf("the cookies could not be saved: %w", err)
		}
	} else {
		saved, err := a.loadFile()
		if err != nil {
			return err
		}
		jar.SetCookies(baseURL, saved.Cookies)
	}
	client.Jar = jar
	return nil
}

// setupPush brings the push registration to the point where MTalk can connect, resuming
// from whatever was saved before: the check-in, the Firebase token, or the subscription
// on Chaturbate. Each one is saved as soon as it succeeds.
func (a *account) setupPush(ctx context.Context, client library, env downloader.Env) (pusher, error) {
	device, subscribed, err := a.loadPush()
	if err != nil {
		return nil, err
	}
	hadPushKeys := hasPushKeys(device)
	pushClient, err := chaturbate_push.NewClient(env.HTTP, device,
		firebase.WithLogger(env.Logger),
		firebase.WithLogContext(ctx),
	)
	if err != nil {
		return nil, fmt.Errorf("chaturbate_push.NewClient: %w", err)
	}
	device = pushClient.Firebase.Device
	// New keys make the subscription on Chaturbate useless, since it holds the old public
	// key. A new device or one without keys starts over.
	if device == nil || !hadPushKeys {
		subscribed = false
		if err = a.savePush(device, false); err != nil {
			env.Logger.Error("the push device could not be saved", "error", err)
		}
	}

	// 1. The check-in is what every Firebase call and MTalk need.
	if !device.HasCheckin() {
		env.Logger.Info("checking the push device in with Google")
		if _, err = pushClient.Firebase.Checkin(ctx, pushClient.AppData, "", ""); err != nil {
			return nil, fmt.Errorf("pushClient.Firebase.Checkin: %w", err)
		}
		env.Logger.Info("push device checked in", "android_id", device.GetCheckinAndroidID())
		if err = a.savePush(device, false); err != nil {
			env.Logger.Error("the push device could not be saved", "error", err)
		}
	} else {
		env.Logger.Debug("reusing the saved push check-in", "android_id", device.GetCheckinAndroidID())
	}

	// 2. The web-push token makes the subscription on Chaturbate. It is saved on the
	// device under the browser's package ID.
	packageID := pushClient.AppData.PackageID
	token, hasToken := device.NotificationToken(packageID)
	if !hasToken {
		env.Logger.Info("registering the push device with Firebase")
		token, err = pushClient.Register(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("pushClient.Register: %w", err)
		}
		env.Logger.Info("push device registered with Firebase", "token", shortToken(token))
		env.Logger.Debug("push token", "token", token)
		// A new token is a new endpoint for Chaturbate.
		subscribed = false
		if err = a.savePush(device, false); err != nil {
			env.Logger.Error("the push device could not be saved", "error", err)
		}
	} else {
		env.Logger.Debug("reusing the saved push token", "token", shortToken(token))
	}

	// 3. The subscription on Chaturbate points its pushes at that token and the device's
	// public key.
	if !subscribed {
		csrf, csrfErr := client.GetPushCSRFToken(ctx)
		if csrfErr != nil {
			return nil, fmt.Errorf("client.GetPushCSRFToken: %w", csrfErr)
		}
		subscription := pushClient.Subscription(token)
		if err = pushClient.Chaturbate.UpdatePush(ctx, csrf, subscription, false); err != nil {
			return nil, fmt.Errorf("pushClient.Chaturbate.UpdatePush: %w", err)
		}
		env.Logger.Info("push notifications registered on Chaturbate", "endpoint", subscription.Endpoint)
		if err = a.savePush(device, true); err != nil {
			env.Logger.Error("the push device could not be saved", "error", err)
		}
	} else {
		env.Logger.Info("using the saved push subscription, resuming MTalk connection")
	}
	return pushClient, nil
}

// hasPushKeys reports whether the device has the key pair and secret that the subscription
// on Chaturbate was made with.
func hasPushKeys(device *firebase_api.FirebaseDevice) bool {
	return device != nil &&
		device.GetMTalkPrivateKey() != "" &&
		device.GetMTalkPublicKey() != "" &&
		device.GetMTalkAuthSecret() != ""
}

// shortToken keeps the beginning of the FCM token so the log says which registration it
// was without writing the whole token.
func shortToken(token string) string {
	if len(token) > 16 {
		return token[:16] + "..."
	}
	return token
}

func (a *account) login(ctx context.Context, env *downloader.CommandEnv) error {
	user, err := env.Ask(ctx, "User name:")
	if err != nil {
		return err
	}
	password, err := env.AskSecret(ctx, "Password:")
	if err != nil {
		return err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return fmt.Errorf("cookiejar.New: %w", err)
	}
	env.HTTP.Jar = jar
	c, err := chaturbate.NewChaturbateClient(env.HTTP)
	if err != nil {
		return fmt.Errorf("chaturbate.NewChaturbateClient: %w", err)
	}
	if err = c.Login(ctx, user, password, "/"); err != nil {
		return fmt.Errorf("client.Login: %w", err)
	}
	baseURL, err := url.Parse(chaturbate_constants.BaseURL)
	if err != nil {
		return fmt.Errorf("url.Parse: %w", err)
	}
	cookies := jar.Cookies(baseURL)
	if len(cookies) == 0 {
		return errors.New("the site gave no session")
	}
	if err = a.saveCookies(cookies); err != nil {
		return err
	}
	return env.Print("Logged in.")
}
