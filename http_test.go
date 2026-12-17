package main

import (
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
