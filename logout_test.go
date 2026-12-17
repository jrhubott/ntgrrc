package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

// fakeLogoutSwitch records requests; like a GS30xEP, it closes the connection on /logout.cgi without answering
type fakeLogoutSwitch struct {
	server   *httptest.Server
	mutex    sync.Mutex
	requests []string
}

func newFakeLogoutSwitch(t *testing.T) *fakeLogoutSwitch {
	fake := &fakeLogoutSwitch{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mutex.Lock()
		fake.requests = append(fake.requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Cookie"))
		fake.mutex.Unlock()
		connection, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			connection.Close()
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeLogoutSwitch) recorded() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string{}, fake.requests...)
}

func (fake *fakeLogoutSwitch) host() string {
	return strings.TrimPrefix(fake.server.URL, "http://")
}

func loggedInArgs(t *testing.T, model NetgearModel, host string) *GlobalOptions {
	args := &GlobalOptions{TokenDir: t.TempDir(), model: model}
	then.AssertThat(t, storeToken(args, host, "session-1"), is.Nil())
	return &GlobalOptions{TokenDir: args.TokenDir} // a fresh run, which reads the stored token
}

func tokenExists(args *GlobalOptions, host string) bool {
	_, err := os.Stat(tokenFilename(args.TokenDir, host))
	return err == nil
}

func TestLogoutEndsGs30xEPSessionAndForgetsIt(t *testing.T) {
	fake := newFakeLogoutSwitch(t)
	args := loggedInArgs(t, GS308EP, fake.host())

	err := (&LogoutCommand{Address: fake.host()}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.recorded(), is.EqualTo([]string{"POST /logout.cgi SID=session-1"}))
	then.AssertThat(t, tokenExists(args, fake.host()), is.False())
}

func TestLogoutWithoutSessionDoesNothing(t *testing.T) {
	fake := newFakeLogoutSwitch(t)
	args := &GlobalOptions{TokenDir: t.TempDir()}

	err := (&LogoutCommand{Address: fake.host()}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(fake.recorded()), is.EqualTo(0))
}

func TestLogoutForgetsSessionOfModelsWithoutKnownLogout(t *testing.T) {
	for _, model := range []NetgearModel{GS316EP, GS308E} {
		fake := newFakeLogoutSwitch(t)
		args := loggedInArgs(t, model, fake.host())
		args.Quiet = true

		err := (&LogoutCommand{Address: fake.host()}).Run(args)

		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, len(fake.recorded()), is.EqualTo(0))
		then.AssertThat(t, tokenExists(args, fake.host()), is.False())
	}
}

func TestLogoutKeepsSessionWhenSwitchIsUnreachable(t *testing.T) {
	fake := newFakeLogoutSwitch(t)
	host := fake.host()
	fake.server.Close()
	args := loggedInArgs(t, GS305EP, host)

	err := (&LogoutCommand{Address: host}).Run(args)

	then.AssertThat(t, err, is.Not(is.Nil()))
	then.AssertThat(t, tokenExists(args, host), is.True())
}
