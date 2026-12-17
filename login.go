package main

import (
	"bytes"
	"crypto/md5"
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/term"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"syscall"
)

const FailedAttempt = "no SID cookie found in response header"

type LoginCommand struct {
	Address      string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Password     string `optional:"" help:"the admin console's password; if omitted, it is read from the password file or prompted for" short:"p" env:"NTGRRC_PASSWORD"`
	PasswordFile string `optional:"" help:"file with one 'host=password' line per switch ('*' as host matches any switch); must not be readable by other users (default: ~/.config/ntgrrc/passwords)" env:"NTGRRC_PASSWORD_FILE"`
}

func (login *LoginCommand) Run(args *GlobalOptions) error {
	if len(login.Password) < 1 {
		err := login.readPasswordFile(args)
		if err != nil {
			return err
		}
	}

	if len(login.Password) < 1 {
		pwd, err := promptForPassword(login.Address)
		if err != nil {
			return err
		}
		login.Password = pwd
	}

	if len(login.Password) < 1 {
		return errors.New("no password given")
	}

	model, err := detectNetgearModel(args, login.Address)
	if err != nil {
		return err
	}
	args.model = model

	seedValue, err := getSeedValueFromSwitch(args, login.Address)
	if err != nil {
		return err
	}

	encryptedPwd := encryptPassword(login.Password, seedValue)

	err = doLogin(args, login.Address, encryptedPwd)
	if err != nil {
		return err
	}

	return nil
}

func (login *LoginCommand) readPasswordFile(args *GlobalOptions) error {
	if login.PasswordFile == "" {
		login.PasswordFile = defaultPasswordFile()
	}
	pwd, found, err := lookupPassword(login.PasswordFile, login.Address)
	if err != nil || !found {
		return err
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "using password from "+login.PasswordFile)
	}
	login.Password = pwd
	return nil
}

func promptForPassword(serverName string) (string, error) {
	// the int conversion is required for the windows build to succeed
	if !term.IsTerminal(int(syscall.Stdin)) {
		return "", fmt.Errorf("no password for '%s': pass --password, set NTGRRC_PASSWORD, or add it to the password file "+
			"(there is no terminal to prompt on)", serverName)
	}
	fmt.Fprintf(os.Stderr, "Please enter password for '%s' (input hidden) :> ", serverName)
	password, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Fprintln(os.Stderr)
	return string(password), err
}

func doLogin(args *GlobalOptions, host string, encryptedPwd string) error {
	var url string
	if isModel30x(args.model) {
		url = fmt.Sprintf("http://%s/login.cgi", host)
	} else if isModel316(args.model) {
		url = fmt.Sprintf("http://%s/redirect.html", host)
	} else {
		return errors.New("Unknown model not supported, please contact the developers ")
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "login attempt: "+url)
	}

	var formData string
	if isModel30x(args.model) {
		formData = "password=" + encryptedPwd
	} else if isModel316(args.model) {
		formData = "LoginPassword=" + encryptedPwd
	}

	resp, err := http.Post(url, "application/x-www-form-urlencoded", strings.NewReader(formData))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if args.Verbose {
		fmt.Fprintln(os.Stderr, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var token string
	if isModel30x(args.model) {
		token = getSessionToken(resp)
		if args.Verbose {
			printLoginResponse(resp, string(body), token != FailedAttempt)
		}
		if token == FailedAttempt {
			return loginFailedError(resp.StatusCode, "a session token ('SID' or 'GS108SID' cookie)")
		}
	}
	if isModel316(args.model) {
		token = findGambitTokenInResponseHtml(strings.NewReader(string(body)))
		if token == FailedAttempt {
			return loginFailedError(resp.StatusCode, "a token ('Gambit' value in input field)")
		}
	}

	err = storeToken(args, host, token)
	if err != nil {
		return err
	}

	return nil
}

// loginFailedError explains a login answer without a session token; a stored token would only make later
// commands fail with a misleading "please, (re-)login"
func loginFailedError(statusCode int, expected string) error {
	if statusCode == http.StatusOK {
		return fmt.Errorf("login request returned 200 OK, but the response did not contain %s. "+
			"wrong password? the switch also does this after too many attempts; please, wait some minutes and try again later", expected)
	}
	return fmt.Errorf("login failed: the switch answered %d %s without %s", statusCode, http.StatusText(statusCode), expected)
}

// printLoginResponse shows what the switch answered to a login, without revealing the session token
func printLoginResponse(resp *http.Response, body string, loggedIn bool) {
	for name, values := range resp.Header {
		for _, value := range values {
			if strings.EqualFold(name, "Set-Cookie") {
				value = strings.SplitN(value, "=", 2)[0] + "=<hidden>"
			}
			fmt.Fprintf(os.Stderr, "response header: %s: %s\n", name, value)
		}
	}
	if errMsg := findLoginErrorMessageInHtml(strings.NewReader(body)); errMsg != "" {
		fmt.Fprintln(os.Stderr, "switch reports: "+errMsg)
	}
	if !loggedIn {
		fmt.Fprintln(os.Stderr, "---[LOGIN RESPONSE]---")
		fmt.Fprintln(os.Stderr, body)
		fmt.Fprintln(os.Stderr, "---[/LOGIN RESPONSE]---")
	}
}

func checkIsLoginRequired(httpResponseBody string) bool {
	return len(httpResponseBody) < 10 ||
		strings.Contains(httpResponseBody, "/login.cgi") ||
		strings.Contains(httpResponseBody, "/login.htm") ||
		strings.Contains(httpResponseBody, "/wmi/login") ||
		strings.Contains(httpResponseBody, "/redirect.html")
}

// sessionCookieNames are the cookies the 30x-family switches use for the session token
var sessionCookieNames = []string{
	"SID",      // GS305EPx, GS308EPx
	"GS108SID", // GS308E (older "Plus" web UI)
}

// getSessionToken reads the raw Set-Cookie headers instead of resp.Cookies(), because Go's cookie parser
// silently drops cookies whose value contains characters outside RFC 6265
func getSessionToken(resp *http.Response) string {
	for _, header := range resp.Header.Values("Set-Cookie") {
		nameValue := strings.SplitN(header, ";", 2)[0]
		name, value, found := strings.Cut(nameValue, "=")
		if !found {
			continue
		}
		for _, sessionCookieName := range sessionCookieNames {
			if strings.TrimSpace(name) == sessionCookieName {
				return strings.TrimSpace(value)
			}
		}
	}
	return FailedAttempt
}

func findLoginErrorMessageInHtml(reader io.Reader) string {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return ""
	}
	errMsg, _ := doc.Find("#err_msg").First().Attr("value")
	return errMsg
}

func findGambitTokenInResponseHtml(reader io.Reader) (gambitToken string) {
	gambitToken = FailedAttempt
	doc, err := goquery.NewDocumentFromReader(reader)
	if err == nil {
		doc.Find("form").Each(func(i int, s *goquery.Selection) {
			name, okName := s.Find("input[type=hidden]").Attr("name")
			value, okValue := s.Find("input[type=hidden]").Attr("value")
			if okName && name == "Gambit" && okValue {
				gambitToken = value
			}
		})
	}
	return gambitToken
}

func getSeedValueFromSwitch(args *GlobalOptions, host string) (string, error) {
	var url string
	if args.model == GS308E {
		// a GET of login.cgi counts as a failed login attempt on the GS308E, which locks the login after a few
		// tries; its root page serves the same login form and seed
		url = fmt.Sprintf("http://%s/", host)
	} else if isModel30x(args.model) {
		url = fmt.Sprintf("http://%s/login.cgi", host)
	} else if isModel316(args.model) {
		url = fmt.Sprintf("http://%s/wmi/login", host)
	} else {
		return "", errors.New("Unknown model not supported, please contact the developers ")
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "fetch seed value from: "+url)
	}
	resp, err := httpGet(args, url)
	if err != nil {
		return "", err
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, resp.Status)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	args.model = detectModelFromLoginPage(args.model, string(body))
	if args.Verbose && isClassicCgiUI(args.model) {
		fmt.Fprintf(os.Stderr, "Detected model %s from its login page\n", args.model)
	}
	return findSeedValueInLoginHtml(bytes.NewReader(body))
}

func findSeedValueInLoginHtml(reader io.Reader) (string, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return "", err
	}
	randVal, exists := doc.Find("#rand").First().Attr("value")

	if exists {
		return randVal, nil
	}
	return "", errors.New("random seed value not found in login.cgi response. " +
		"An element with id=rand and an attribute 'value' is expected")
}

// encryptPassword re-implements some logic from Netgear's GS305EP frontend component, see login.js
func encryptPassword(password string, seedValue string) string {
	mergedStr := specialMerge(password, seedValue)
	hash := md5.New()
	_, _ = io.WriteString(hash, mergedStr)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func specialMerge(password string, seedValue string) string {
	result := strings.Builder{}
	maxLen := int(math.Max(float64(len(password)), float64(len(seedValue))))
	for i := 0; i < maxLen; i++ {
		if i < len(password) {
			result.WriteString(string([]rune(password)[i]))
		}
		if i < len(seedValue) {
			result.WriteString(string([]rune(seedValue)[i]))
		}
	}
	return result.String()
}
