package main

import (
	"fmt"
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetSeedValueFromLogin(t *testing.T) {
	tests := []struct {
		model        string
		fileName     string
		expectedSeed string
	}{
		{
			model:        "GS305EP",
			fileName:     "login.cgi.html",
			expectedSeed: "1761741982",
		},
		{
			model:        "GS308EPP",
			fileName:     "login.cgi.html",
			expectedSeed: "1387882569",
		},
		{
			model:        "GS308E",
			fileName:     "_root.html",
			expectedSeed: "1878810374",
		},
		{
			model:        "GS316EP",
			fileName:     "login.html",
			expectedSeed: "885340480",
		},
	}
	for _, test := range tests {
		t.Run(test.model, func(t *testing.T) {
			html := loadTestFile(test.model, test.fileName)
			randomVal, err := findSeedValueInLoginHtml(strings.NewReader(html))

			then.AssertThat(t, randomVal, is.EqualTo(test.expectedSeed))
			then.AssertThat(t, err, is.Nil())
		})
	}
}

func TestEncryptPassword(t *testing.T) {
	val := encryptPassword("foobar", "12345678")

	then.AssertThat(t, val, is.EqualTo("d1f4394e3e212ab4f06e08c54477a237"))
}

func TestFindGambitTokenInResponseHtml(t *testing.T) {
	html := loadTestFile(string(GS316EP), "redirect.html")
	gambit := findGambitTokenInResponseHtml(strings.NewReader(html))

	then.AssertThat(t, gambit, is.EqualTo("chpbfghbcadbaamekjof"))
}

func loadTestFile(model string, fileName string) string {
	fullFileName := filepath.Join("test-data", model, fileName)
	bytes, err := os.ReadFile(fullFileName)
	if err != nil {
		panic(err)
	}
	return string(bytes)
}

func TestGetSessionToken(t *testing.T) {
	tests := []struct {
		name       string
		setCookies []string
		expected   string
	}{
		{name: "SID", setCookies: []string{"SID=abc123;path=/;HttpOnly"}, expected: "abc123"},
		{name: "GS108SID", setCookies: []string{"GS108SID=def456; path=/"}, expected: "def456"},
		{name: "session cookie not first", setCookies: []string{"lang=en", "SID=ghi789"}, expected: "ghi789"},
		{name: "value Go's cookie parser rejects", setCookies: []string{`GS108SID=ab\cd; path=/`}, expected: `ab\cd`},
		{name: "no session cookie", setCookies: []string{"lang=en"}, expected: FailedAttempt},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp := &http.Response{Header: http.Header{"Set-Cookie": test.setCookies}}

			then.AssertThat(t, getSessionToken(resp), is.EqualTo(test.expected))
		})
	}
}

func TestFindLoginErrorMessageInHtml(t *testing.T) {
	html := `<input type=hidden name='err_msg' id='err_msg' value='The password is invalid.' disabled>`

	then.AssertThat(t, findLoginErrorMessageInHtml(strings.NewReader(html)), is.EqualTo("The password is invalid."))
	then.AssertThat(t, findLoginErrorMessageInHtml(strings.NewReader(loadTestFile("GS308E", "_root.html"))), is.EqualTo(""))
}

func TestDoLoginFailsWithoutSessionToken(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, "busy")
		}))
		host := strings.TrimPrefix(server.URL, "http://")
		dir := t.TempDir()

		err := doLogin(&GlobalOptions{TokenDir: dir, model: GS308EP}, host, "x")
		server.Close()

		then.AssertThat(t, err, is.Not(is.Nil()))
		_, statErr := os.Stat(tokenFilename(dir, host))
		then.AssertThat(t, os.IsNotExist(statErr), is.True())
	}
}
