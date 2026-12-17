package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestDetectGs305eFromLoginPage(t *testing.T) {
	then.AssertThat(t, detectNetgearModelFromResponse(loadTestFile("GS305E", "_root.html")), is.EqualTo(GS30xEPx))
	then.AssertThat(t, detectModelFromLoginPage(GS30xEPx, loadTestFile("GS305E", "login.cgi.html")), is.EqualTo(GS305E))
	then.AssertThat(t, isModel30x(GS305E), is.True())
	then.AssertThat(t, isClassicCgiUI(GS305E), is.True())
	then.AssertThat(t, sessionCookieHeader(GS305E, "abc"), is.EqualTo("SID=abc"))
}

func TestFindGs305eSystemInfoInHtml(t *testing.T) {
	info, err := findSwitchInfoInHtml(strings.NewReader(loadTestFile("GS305E", "switch_info.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, info, is.EqualTo(SystemInfo{
		Name:     "switch-lounge",
		Model:    "GS305E",
		Firmware: "V1.0.0.16",
		Mac:      "00:11:22:33:44:55",
		Serial:   "4XX0000000001",
		Dhcp:     true,
		Ip:       "192.168.0.27",
		Netmask:  "255.255.255.0",
		Gateway:  "192.168.0.1",
	}))
}

func TestFindGs305ePortSettingsInHtml(t *testing.T) {
	page := withGs305ePortName(loadTestFile("GS305E", "status.cgi.html"), 2, "TV &amp; AV")
	settings, hash, err := findGs308ePortStatusInHtml(page)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, hash, is.EqualTo("1234"))
	err = findGs308eRateLimitsInHtml(loadTestFile("GS305E", "rateLimit.cgi.html"), settings, &hash)
	then.AssertThat(t, err, is.Nil())

	then.AssertThat(t, len(settings), is.EqualTo(5))
	then.AssertThat(t, settings[0].Name, is.EqualTo(""))
	then.AssertThat(t, displayPortSetting(GS305E, settings[1]), is.EqualTo(PortSetting{
		Index: 2, Name: "TV & AV", Speed: "Auto", IngressRateLimit: "No Limit", EgressRateLimit: "No Limit",
		FlowControl: "Off", LinkSpeed: "100M", PortStatus: "Up",
	}))
}

func TestFindGs305eOtherPagesInHtml(t *testing.T) {
	list, err := findGs308eVlanListInHtml(strings.NewReader(loadTestFile("GS305E", "8021qCf.cgi.html")))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, list.Enabled, is.False())

	// VLANs are off in the capture: neither Advanced 802.1Q nor any other mode's page is enabled
	for _, page := range []string{"portBasedBasic.cgi.html", "portBasedAdvanced.cgi.html", "8021qBasic.cgi.html"} {
		enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(loadTestFile("GS305E", page)))
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, enabled, is.False())
	}

	pvids, err := findGs308ePvidsInHtml(loadTestFile("GS305E", "portPVID.cgi.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(pvids), is.EqualTo(5))

	statistics, err := findClassicPortStatisticsInHtml(strings.NewReader(loadTestFile("GS305E", "portStatistics.cgi.html")))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(statistics), is.EqualTo(5))

	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS305E", "igmp.cgi.html")))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, state.Hash, is.EqualTo("1234"))
}

func TestGs305eAllowsPortNamesButNotPoe(t *testing.T) {
	name := "printer"
	_, err := planPortSet(GS305E, PortSetCommand{Ports: []int{1}, Name: &name}, make([]PortSetting, 5))
	then.AssertThat(t, err, is.Nil())

	_, err = planPortSet(GS105PE, PortSetCommand{Ports: []int{1}, Name: &name}, make([]PortSetting, 5))
	then.AssertThat(t, err.Error(), is.StringContaining("the GS105PE has no port names"))

	then.AssertThat(t, checkPoeCommandsSupported(GS305E).Error(), is.EqualTo("the GS305E's web UI has no PoE settings"))
}

// withGs305ePortName puts a name (as HTML) in the port's name cell of status.cgi
func withGs305ePortName(page string, port int, name string) string {
	row := regexp.MustCompile(fmt.Sprintf(`(?s)(name="port%d".*?<td class="def" sel="input">)[^<]*(</td>)`, port))
	return row.ReplaceAllString(page, "${1}"+name+"${2}")
}

// fakeGs305e serves the captured GS305E pages and applies posted port names and speeds to status.cgi
type fakeGs305e struct {
	mutex  sync.Mutex
	status string
	posts  []string
	server *httptest.Server
}

func newFakeGs305e(t *testing.T) *fakeGs305e {
	fake := &fakeGs305e{status: loadTestFile("GS305E", "status.cgi.html")}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		page := strings.TrimPrefix(r.URL.Path, "/")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			fake.posts = append(fake.posts, page+" "+string(body))
			form, _ := url.ParseQuery(string(body))
			for port := 1; port <= 5; port++ {
				if form.Get(fmt.Sprintf("port%d", port)) == "checked" {
					fake.status = withGs305ePortName(fake.status, port, form.Get("DESCRIPTION"))
				}
			}
		}
		if page == "status.cgi" {
			_, _ = w.Write([]byte(fake.status))
			return
		}
		_, _ = w.Write([]byte(loadTestFile("GS305E", page+".html")))
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func TestGs305ePortSetSendsTheName(t *testing.T) {
	fake := newFakeGs305e(t)
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat
	name := "TV"

	err := (&PortSetCommand{Address: host, Ports: []int{2}, Name: &name}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.posts, is.EqualTo([]string{"status.cgi DESCRIPTION=TV&SPEED=1&FLOW_CONTROL=2&port2=checked&hash=1234"}))
}

func TestGs305ePortSetKeepsTheNameWhenChangingTheSpeed(t *testing.T) {
	fake := newFakeGs305e(t)
	fake.status = withGs305ePortName(fake.status, 2, "TV")
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat

	_ = (&PortSetCommand{Address: host, Ports: []int{2}, FlowControl: "On"}).Run(args)

	then.AssertThat(t, len(fake.posts), is.EqualTo(1))
	then.AssertThat(t, fake.posts[0], is.EqualTo("status.cgi DESCRIPTION=TV&SPEED=1&FLOW_CONTROL=1&port2=checked&hash=1234"))
}
