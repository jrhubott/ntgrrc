package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

func requestPage(args *GlobalOptions, host string, url string) (string, error) {
	return doHttpRequestAndReadResponse(args, http.MethodGet, host, url, "")
}

func postPage(args *GlobalOptions, host string, url string, requestBody string) (string, error) {
	return doHttpRequestAndReadResponse(args, http.MethodPost, host, url, requestBody)
}

func doHttpRequestAndReadResponse(args *GlobalOptions, httpMethod string, host string, requestUrl string, requestBody string) (string, error) {
	model, token, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return "", err
	}

	if args.Verbose {
		fmt.Fprintln(os.Stderr, fmt.Sprintf("send HTTP %s request to: %s", httpMethod, requestUrl))
	}

	if isModel316(model) {
		if strings.Contains(requestUrl, "?") {
			splits := strings.Split(requestUrl, "?")
			requestUrl = splits[0] + "?Gambit=" + token + "&" + splits[1]
		} else {
			requestUrl = requestUrl + "?Gambit=" + token
		}
	}

	req, err := http.NewRequest(httpMethod, requestUrl, strings.NewReader(requestBody))
	if err != nil {
		return "", err
	}

	req.Header.Set("Cookie", sessionCookieHeader(model, token))
	if httpMethod == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := sendHttpRequest(args, req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if args.Verbose {
		fmt.Fprintln(os.Stderr, resp.Status)
	}
	bytes, err := io.ReadAll(resp.Body)
	return string(bytes), err
}

func doUnauthenticatedHttpRequestAndReadResponse(args *GlobalOptions, httpMethod string, requestUrl string, requestBody string) (string, error) {
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "Fetching data from: "+requestUrl)
	}

	req, err := http.NewRequest(httpMethod, requestUrl, strings.NewReader(requestBody))
	if err != nil {
		return "", err
	}

	resp, err := sendHttpRequest(args, req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if args.Verbose {
		fmt.Fprintln(os.Stderr, resp.Status)
		for name, values := range resp.Header {
			for _, value := range values {
				fmt.Fprintln(os.Stderr, fmt.Sprintf("Response header: '%s' -- '%s'", name, value))
			}
		}
	}
	bytes, err := io.ReadAll(resp.Body)
	return string(bytes), err
}

func sessionCookieHeader(model NetgearModel, token string) string {
	switch {
	case model == GS308E:
		return "GS108SID=" + token
	case isModel30x(model):
		return "SID=" + token
	case isModel316(model):
		return "gambitCookie=" + token
	}
	panic("model not supported")
}

// httpGetRetries is how often a GET is retried after the switch dropped the connection; the GS308E and GS305E do that now
// and then
const httpGetRetries = 2

// httpPostRetries is how often a POST is sent again after a drop, by callers that first check what the switch did with it
const httpPostRetries = 4

var httpRetryDelay = time.Second

func httpGet(args *GlobalOptions, url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return sendHttpRequest(args, req)
}

// sendHttpRequest sends the request, retrying a GET when the switch dropped the connection. Other requests are
// not retried: the switch may have applied a change before dropping the connection.
func sendHttpRequest(args *GlobalOptions, req *http.Request) (*http.Response, error) {
	client := &http.Client{}
	resp, err := client.Do(req)
	for attempt := 1; attempt <= httpGetRetries && req.Method == http.MethodGet && isDroppedConnection(err); attempt++ {
		if args.Verbose {
			fmt.Fprintf(os.Stderr, "the switch dropped the connection (%v); retrying\n", err)
		}
		time.Sleep(httpRetryDelay)
		resp, err = client.Do(req)
	}
	return resp, err
}

// sendChange sends a change to the switch. When the switch drops the connection, it may or may not have applied the
// change: replan reads the switch again and returns whether anything is left to change, and only that is sent again.
func sendChange(args *GlobalOptions, send func() error, replan func() (bool, error)) error {
	err := send()
	for attempt := 1; attempt <= httpPostRetries && isDroppedConnection(err); attempt++ {
		if args.Verbose {
			fmt.Fprintf(os.Stderr, "the switch dropped the connection (%v); reading it again\n", err)
		}
		time.Sleep(httpRetryDelay)
		changesLeft, replanErr := replan()
		if replanErr != nil || !changesLeft {
			return replanErr
		}
		err = send()
	}
	return err
}

func isDroppedConnection(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET)
}
