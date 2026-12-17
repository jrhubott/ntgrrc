package main

import (
	"fmt"
)

type DebugReportCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

func (drc *DebugReportCommand) Run(args *GlobalOptions) error {
	args.Verbose = true
	model, _, err := readTokenAndModel2GlobalOptions(args, drc.Address)
	if err != nil {
		fmt.Println("Warning, prior error: " + err.Error())
		printDebugNotLoggedIn(args, drc.Address, err)
	}
	printDebugLoggedIn(args, model, drc.Address)
	return nil
}

func printDebugNotLoggedIn(args *GlobalOptions, host string, err error) {
	fmt.Println("---[DEBUG: not logged in]---")
	fmt.Println(fmt.Sprintf("Not logged in error: %s", err))
	fmt.Println("Please try to login and run `debug-report` command again, in order to detect the model and get even more debug information")
	model, detectErr := detectNetgearModel(args, host)
	if detectErr != nil {
		fmt.Println("Model detection error: " + detectErr.Error())
	}
	for _, reqUrl := range debugReportLoginPages(model, host) {
		body, err := doUnauthenticatedHttpRequestAndReadResponse(args, "GET", reqUrl, "")
		fmt.Println(fmt.Sprintf("---[RESPONSE: %s]---", reqUrl))
		if err != nil {
			fmt.Println("ERROR: " + err.Error())
		} else {
			fmt.Println(body)
		}
		fmt.Println("---[/RESPONSE]---")
	}
	fmt.Println("---[/DEBUG]---")
}

// debugReportLoginPages lists the pages fetched without a session. The GS308E counts a GET of /login.cgi as a
// failed login attempt and locks out after a few, so it is skipped there.
func debugReportLoginPages(model NetgearModel, host string) []string {
	pages := []string{"/"}
	if model != GS308E {
		pages = append(pages, "/login.cgi")
	}
	pages = append(pages, "/wmi/login", "/redirect.html")
	return hostUrls(host, pages)
}

// debugReportPages lists the pages fetched with a session, for the model or, when it is unknown, for all models
func debugReportPages(model NetgearModel, host string) []string {
	if isClassicPlusUI(model) {
		var pages []string
		for _, page := range []string{
			"switch_info.htm", "status.htm", "rateLimit.htm",
			"portBsdBsc.htm", "portBsdAdv.htm", "8021qBasic.htm",
			"8021qCf.htm", "8021qMembe.htm", "portPVID.htm",
		} {
			pages = append(pages, "/"+classicPlusPage(model, page))
		}
		if isClassicCgiUI(model) {
			pages = append(pages, "/portStatistics.cgi", "/igmp.cgi")
		}
		return hostUrls(host, pages)
	}
	var pages []string
	if !isModel30x(model) {
		pages = append(pages,
			// GS316xx
			"/iss/specific/poe.html",
			"/iss/specific/poePortConf.html",
			"/iss/specific/poePortStatus.html",
			"/iss/specific/poePortStatus.html?GetData=TRUE",
			"/iss/specific/getPortRate.html",
			"/iss/specific/dashboard.html",
			"/iss/specific/homepage.html",
		)
	}
	if !isModel316(model) {
		pages = append(pages,
			// GS30xxx
			"/getPoePortStatus.cgi",
			"/PoEPortConfig.cgi",
			"/port_status.cgi",
			"/dashboard.cgi",
			"/vlan.cgi",
			"/ip_dhcp.cgi",
			"/portStatistics.cgi",
			"/multicast.cgi",
		)
	}
	return hostUrls(host, pages)
}

func hostUrls(host string, pages []string) []string {
	urls := make([]string, len(pages))
	for i, page := range pages {
		urls[i] = fmt.Sprintf("http://%s%s", host, page)
	}
	return urls
}

func printDebugLoggedIn(args *GlobalOptions, model NetgearModel, host string) {
	reqUrls := debugReportPages(model, host)
	if len(reqUrls) > 0 {
		fmt.Println(fmt.Sprintf("---[DEBUG: model '%s']---", model))
		for _, reqUrl := range reqUrls {
			body, err := doHttpRequestAndReadResponse(args, "GET", host, reqUrl, "")
			fmt.Println(fmt.Sprintf("---[RESPONSE: %s]---", reqUrl))
			if err != nil {
				fmt.Println("ERROR: " + err.Error())
			} else if checkIsLoginRequired(body) {
				fmt.Println("WARN: it seems the session token expired, please re-login")
			} else {
				fmt.Println(body)
			}
			fmt.Println("---[/RESPONSE]---")
		}
		fmt.Println("---[/DEBUG]---")
	}
}
