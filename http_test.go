package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestSessionCookieHeader(t *testing.T) {
	then.AssertThat(t, sessionCookieHeader(GS30xEPx, "abc"), is.EqualTo("SID=abc"))
	then.AssertThat(t, sessionCookieHeader(GS308EP, "abc"), is.EqualTo("SID=abc"))
	then.AssertThat(t, sessionCookieHeader(GS308E, "abc"), is.EqualTo("GS108SID=abc"))
	then.AssertThat(t, sessionCookieHeader(GS316EP, "abc"), is.EqualTo("gambitCookie=abc"))
}

func TestSendHttpRequestRetriesDroppedGet(t *testing.T) {
	httpRetryDelay = 0
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if attempts.Load() < 3 {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close() // drop the connection without an answer, like the GS308E does
			return
		}
		fmt.Fprint(w, "ok")
	}))
	defer server.Close()

	resp, err := httpGet(&GlobalOptions{}, server.URL)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, resp.StatusCode, is.EqualTo(200))
	then.AssertThat(t, attempts.Load(), is.EqualTo(int32(3)))
}

func TestSendHttpRequestDoesNotRetryPost(t *testing.T) {
	httpRetryDelay = 0
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer server.Close()

	req, _ := http.NewRequest(http.MethodPost, server.URL, strings.NewReader("a=1"))
	_, err := sendHttpRequest(&GlobalOptions{}, req)

	then.AssertThat(t, err, is.Not(is.Nil()))
	then.AssertThat(t, attempts.Load(), is.EqualTo(int32(1)))
}
