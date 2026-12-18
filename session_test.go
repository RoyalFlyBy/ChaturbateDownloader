package chaturbate_downloader

import (
	"net/http"
	"net/url"
	"testing"

	firebase_api "github.com/BRUHItsABunny/go-android-firebase/api"
	chaturbate_constants "github.com/RoyalFlyBy/go-chaturbate/constants"
)

func TestAttachSession(t *testing.T) {
	baseURL, err := url.Parse(chaturbate_constants.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	// A cookie header becomes the client's cookies for Chaturbate, and is saved.
	folder := t.TempDir()
	header := &account{name: "test", folder: folder, cookies: "sessionid=secret; csrftoken=token"}
	client := &http.Client{}
	if err = header.attachSession(client); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, cookie := range client.Jar.Cookies(baseURL) {
		got[cookie.Name] = cookie.Value
	}
	if got["sessionid"] != "secret" || got["csrftoken"] != "token" {
		t.Errorf("jar holds %v", got)
	}
	later := &account{name: "test", folder: folder}
	client = &http.Client{}
	if err = later.attachSession(client); err != nil {
		t.Fatal(err)
	}
	got = map[string]string{}
	for _, cookie := range client.Jar.Cookies(baseURL) {
		got[cookie.Name] = cookie.Value
	}
	if got["sessionid"] != "secret" || got["csrftoken"] != "token" {
		t.Errorf("saved CLI cookies: jar holds %v", got)
	}

	// A login is saved and loaded again, and logout forgets it but keeps the push device.
	account := &account{name: "test", folder: t.TempDir()}
	device := &firebase_api.FirebaseDevice{
		CheckinAndroidID:     42,
		CheckinSecurityToken: 7,
		MTalkPrivateKey:      "private",
		MTalkPublicKey:       "key",
		MTalkAuthSecret:      "secret",
	}
	if err = account.saveDevice(device); err != nil {
		t.Fatal(err)
	}
	if err = account.saveCookies(client.Jar.Cookies(baseURL)); err != nil {
		t.Fatal(err)
	}
	if pushRegistered(nil) || pushRegistered(&firebase_api.FirebaseDevice{CheckinAndroidID: 42}) {
		t.Error("an incomplete device is not registered")
	}
	if !pushRegistered(device) {
		t.Error("a checked-in device with push keys is registered")
	}
	loaded, err := account.loadDevice()
	if err != nil || loaded.GetCheckinAndroidID() != 42 || loaded.GetMTalkPublicKey() != "key" {
		t.Fatalf("device: %v, %v", loaded, err)
	}
	client = &http.Client{}
	if err = account.attachSession(client); err != nil {
		t.Fatal(err)
	}
	got = map[string]string{}
	for _, cookie := range client.Jar.Cookies(baseURL) {
		got[cookie.Name] = cookie.Value
	}
	if got["sessionid"] != "secret" {
		t.Errorf("saved cookies: jar holds %v", got)
	}
	if err = account.saveCookies(nil); err != nil {
		t.Fatal(err)
	}
	client = &http.Client{}
	if err = account.attachSession(client); err != nil {
		t.Fatal(err)
	}
	if len(client.Jar.Cookies(baseURL)) != 0 {
		t.Error("logout kept the cookies")
	}
	if loaded, err = account.loadDevice(); err != nil || loaded.GetCheckinAndroidID() != 42 {
		t.Errorf("logout lost the push device: %v, %v", loaded, err)
	}
}
