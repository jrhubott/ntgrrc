package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type NetgearModel string

const (
	GS30xEPx NetgearModel = "GS30xEPx"
	GS308E   NetgearModel = "GS308E"
	GS105PE  NetgearModel = "GS105PE"
	GS305E   NetgearModel = "GS305E"
	GS305EP  NetgearModel = "GS305EP"
	GS305EPP NetgearModel = "GS305EPP"
	GS308EP  NetgearModel = "GS308EP"
	GS308EPP NetgearModel = "GS308EPP"
	GS316EP  NetgearModel = "GS316EP"
	GS316EPP NetgearModel = "GS316EPP"
)

func isModel30x(nm NetgearModel) bool {
	return nm == GS305EP || nm == GS305EPP || nm == GS308EP || nm == GS308EPP || nm == GS30xEPx || nm == GS308E || isClassicCgiUI(nm)
}

// isClassicPlusUI is true for the 30x-family models with the older "Plus" web UI (frames, one page per setting):
// the GS308E (.htm pages), the GS105PE and the GS305E (.cgi pages)
func isClassicPlusUI(nm NetgearModel) bool {
	return nm == GS308E || isClassicCgiUI(nm)
}

// isClassicCgiUI is true for the models that serve the older "Plus" web UI as .cgi pages: the GS105PE and GS305E.
// They log in like the GS30xEP, and their root page is the same, so they are told apart by the login page's title.
func isClassicCgiUI(nm NetgearModel) bool {
	return nm == GS105PE || nm == GS305E
}

// hasClassicPortNames is true for the older-UI models whose port status page has a port description: the GS305E
func hasClassicPortNames(nm NetgearModel) bool {
	return nm == GS305E
}

// isGs30xEP is true for the GS305EP(P) and GS308EP(P) with the newer web UI
func isGs30xEP(nm NetgearModel) bool {
	return isModel30x(nm) && !isClassicPlusUI(nm)
}

func isModel316(nm NetgearModel) bool {
	return nm == GS316EP || nm == GS316EPP
}

func isSupportedModel(modelName string) bool {
	return isModel30x(NetgearModel(modelName)) || isModel316(NetgearModel(modelName))
}

// detectModelFromLoginPage refines the model from the login page's title: the GS105PE's and GS305E's root page is
// the same "Redirect to Login" page as the GS30xEP models'
func detectModelFromLoginPage(model NetgearModel, loginPage string) NetgearModel {
	if model != GS30xEPx {
		return model
	}
	for _, classic := range []NetgearModel{GS105PE, GS305E} {
		if strings.Contains(loginPage, "<title>NETGEAR "+string(classic)+"</title>") {
			return classic
		}
	}
	return model
}

func detectNetgearModel(args *GlobalOptions, host string) (NetgearModel, error) {
	url := fmt.Sprintf("http://%s/", host)
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "detecting Netgear switch model: "+url)
	}
	resp, err := httpGet(args, url)
	if err != nil {
		return "", err
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, fmt.Sprintf("HTTP response code %d", resp.StatusCode))
	}
	if resp.StatusCode != 200 {
		fmt.Fprintln(os.Stderr, fmt.Sprintf("Warning: response code was not 200; unusual, but will attempt detection anyway"))
	}
	responseBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return "", err
	}
	model := detectNetgearModelFromResponse(string(responseBody))
	if model == "" {
		return "", errors.New("Can't auto-detect Netgear model from response. You may try using --model parameter ")
	}
	if args.Verbose {
		fmt.Fprintln(os.Stderr, fmt.Sprintf("Detected model %s", model))
	}
	return model, nil
}

func detectNetgearModelFromResponse(body string) NetgearModel {
	if strings.Contains(strings.ToLower(body), "<title>") && strings.Contains(body, "GS316EPP") {
		return GS316EPP
	}
	if strings.Contains(strings.ToLower(body), "<title>") && strings.Contains(body, "GS316EP") {
		return GS316EP
	}
	// the GS308E serves its login form directly at "/" with the model in the title
	if strings.Contains(body, "<title>NETGEAR GS308E</title>") {
		return GS308E
	}
	if strings.Contains(strings.ToLower(body), "<title>") && strings.Contains(body, "Redirect to Login") {
		return GS30xEPx
	}
	return ""
}
