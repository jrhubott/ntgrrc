package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestDetectGs105peFromLoginPage(t *testing.T) {
	// its root page is the same redirect as the GS30xEP models' root page
	then.AssertThat(t, detectNetgearModelFromResponse(loadTestFile("GS105PE", "_root.html")), is.EqualTo(GS30xEPx))

	then.AssertThat(t, detectModelFromLoginPage(GS30xEPx, loadTestFile("GS105PE", "login.cgi.html")), is.EqualTo(GS105PE))
	then.AssertThat(t, detectModelFromLoginPage(GS30xEPx, loadTestFile("GS305EP", "login.cgi.html")), is.EqualTo(GS30xEPx))
	then.AssertThat(t, detectModelFromLoginPage(GS308E, loadTestFile("GS105PE", "login.cgi.html")), is.EqualTo(GS308E))
}

func TestGs105peLoginSeed(t *testing.T) {
	seed, err := findSeedValueInLoginHtml(strings.NewReader(loadTestFile("GS105PE", "login.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, seed, is.EqualTo("956433735"))
}

func TestGs105peSession(t *testing.T) {
	then.AssertThat(t, isSupportedModel("GS105PE"), is.True())
	then.AssertThat(t, isModel30x(GS105PE), is.True())
	then.AssertThat(t, sessionCookieHeader(GS105PE, "abc"), is.EqualTo("SID=abc"))
}

func TestFindGs105peSystemInfoInHtml(t *testing.T) {
	info, err := findSwitchInfoInHtml(strings.NewReader(loadTestFile("GS105PE", "switch_info.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, info, is.EqualTo(SystemInfo{
		Name:     "",
		Model:    "GS105PE",
		Firmware: "V1.6.0.4",
		Mac:      "00:11:22:33:44:55",
		Serial:   "4XX0000000001",
		Dhcp:     true,
		Ip:       "192.168.0.239",
		Netmask:  "255.255.255.0",
		Gateway:  "192.168.0.254",
	}))
}

func TestGs105peRejectsPoeCommands(t *testing.T) {
	args := &GlobalOptions{model: GS105PE, token: "x"}

	then.AssertThat(t, (&PoeStatusCommand{Address: "192.0.2.1"}).Run(args).Error(), is.StringContaining("GS105PE's web UI has no PoE"))
}

func TestClassicPlusPageNames(t *testing.T) {
	then.AssertThat(t, classicPlusPage(GS308E, "status.htm"), is.EqualTo("status.htm"))
	then.AssertThat(t, classicPlusPage(GS105PE, "status.htm"), is.EqualTo("status.cgi"))
	then.AssertThat(t, classicPlusPage(GS105PE, "8021qMembe.htm"), is.EqualTo("8021qMembe.cgi"))
	then.AssertThat(t, classicPlusPage(GS105PE, "portBsdBsc.htm"), is.EqualTo("portBasedBasic.cgi"))
	then.AssertThat(t, classicPlusPage(GS105PE, "portBsdAdv.htm"), is.EqualTo("portBasedAdvanced.cgi"))
}

func TestFindGs105pePortSettingsInHtml(t *testing.T) {
	settings, hash, err := findGs308ePortStatusInHtml(loadTestFile("GS105PE", "status.cgi.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, hash, is.EqualTo("1234"))
	err = findGs308eRateLimitsInHtml(loadTestFile("GS105PE", "rateLimit.cgi.html"), settings, &hash)
	then.AssertThat(t, err, is.Nil())

	then.AssertThat(t, len(settings), is.EqualTo(5))
	then.AssertThat(t, displayPortSetting(GS105PE, settings[1]), is.EqualTo(PortSetting{
		Index: 2, Speed: "Auto", IngressRateLimit: "No Limit", EgressRateLimit: "No Limit", FlowControl: "Off",
		LinkSpeed: "100M", PortStatus: "Up",
	}))
}

func TestFindGs105peVlanPagesInHtml(t *testing.T) {
	list, err := findGs308eVlanListInHtml(strings.NewReader(loadTestFile("GS105PE", "8021qCf.cgi.html")))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, list.Enabled, is.False())

	pvids, err := findGs308ePvidsInHtml(loadTestFile("GS105PE", "portPVID.cgi.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, pvids, is.EqualTo([]int{1, 1, 1, 1, 1}))

	for _, page := range []string{"portBasedBasic.cgi.html", "portBasedAdvanced.cgi.html", "8021qBasic.cgi.html"} {
		enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(loadTestFile("GS105PE", page)))
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, enabled, is.False())
	}
}

func TestFindGs105pePortStatisticsInHtml(t *testing.T) {
	page := loadTestFile("GS105PE", "portStatistics.cgi.html")
	// port 2: 1 * 2^32 + 5 bytes received, 7 bytes sent, 3 CRC errors (the capture has all counters at 0)
	port2 := regexp.MustCompile(`(?s)(sel="text">2</td>.*?)` + strings.Repeat(`value="0"(.*?)`, 6))
	page = port2.ReplaceAllString(page, `${1}value="1"${2}value="5"${3}value="0"${4}value="7"${5}value="0"${6}value="3"`)

	statistics, err := findClassicPortStatisticsInHtml(strings.NewReader(page))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(statistics), is.EqualTo(5))
	then.AssertThat(t, statistics[0], is.EqualTo(PortStatistics{Index: 1}))
	then.AssertThat(t, statistics[1], is.EqualTo(PortStatistics{Index: 2, BytesReceived: 1<<32 + 5, BytesSent: 7, CrcErrors: 3}))
}

func TestFindGs105peIgmpPageStateInHtml(t *testing.T) {
	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS105PE", "igmp.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, state.Settings, is.EqualTo(IgmpSettings{Snooping: true, RouterPort: "none"}))
	then.AssertThat(t, state.Hash, is.EqualTo("1234"))
	then.AssertThat(t, routerPortNames(state.RouterPorts), is.EqualTo("none, 1, 2, 3, 4, 5, any"))
}

func TestGs105peIgmpForm(t *testing.T) {
	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS105PE", "igmp.cgi.html")))
	then.AssertThat(t, err, is.Nil())

	target, _, err := (&IgmpSetCommand{RouterPort: "any", BlockUnknownMulticast: "on"}).plan(state)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(classicIgmpForm(state, target)), is.EqualTo("status=1&IP_HEADER=0&BLOCK_UN_MUL_ADDR=1&ROUTER_PORT=any&hash=1234"))

	// with snooping off, the page disables (and doesn't send) the router port
	target, _, err = (&IgmpSetCommand{Snooping: "off"}).plan(state)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(classicIgmpForm(state, target)), is.EqualTo("status=0&IP_HEADER=0&BLOCK_UN_MUL_ADDR=0&hash=1234"))
	_, _, err = (&IgmpSetCommand{Snooping: "off", RouterPort: "2"}).plan(state)
	then.AssertThat(t, err.Error(), is.StringContaining("only be set while IGMP snooping is on"))
}

// fakeGs105pe serves the captured GS105PE pages and records every request
type fakeGs105pe struct {
	mutex    sync.Mutex
	requests []string
	server   *httptest.Server
}

func newFakeGs105pe(t *testing.T) *fakeGs105pe {
	fake := &fakeGs105pe{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mutex.Lock()
		fake.requests = append(fake.requests, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		fake.mutex.Unlock()
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(loadTestFile("GS105PE", strings.TrimPrefix(r.URL.Path, "/")+".html")))
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeGs105pe) host() string {
	return strings.TrimPrefix(fake.server.URL, "http://")
}

func (fake *fakeGs105pe) recorded() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string(nil), fake.requests...)
}

func TestGs105peReadCommandsUseItsPages(t *testing.T) {
	fake := newFakeGs105pe(t)
	host := fake.host()
	commands := []struct {
		run   func(args *GlobalOptions) error
		pages []string
	}{
		{(&PortSettingsCommand{Address: host}).Run, []string{"GET /status.cgi", "GET /rateLimit.cgi"}},
		{(&VlanSettingsCommand{Address: host}).Run, []string{"GET /8021qCf.cgi", "GET /portBasedBasic.cgi", "GET /portBasedAdvanced.cgi", "GET /8021qBasic.cgi"}},
		{(&PortStatisticsCommand{Address: host}).Run, []string{"GET /portStatistics.cgi"}},
		{(&IgmpSettingsCommand{Address: host}).Run, []string{"GET /igmp.cgi"}},
		{(&SystemInfoCommand{Address: host}).Run, []string{"GET /switch_info.cgi"}},
	}
	for _, command := range commands {
		before := len(fake.recorded())

		args := loggedInArgs(t, GS105PE, host)
		args.OutputFormat = MarkdownFormat
		err := command.run(args)

		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, fake.recorded()[before:], is.EqualTo(command.pages))
	}
}

func TestGs105peRebootTicksTheConfirmationBox(t *testing.T) {
	fake := newFakeGs105pe(t)
	args := loggedInArgs(t, GS105PE, fake.host())

	err := (&SystemRebootCommand{Address: fake.host(), Yes: true}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.recorded(), is.EqualTo([]string{"GET /device_reboot.cgi", "POST /device_reboot.cgi CBox=on&hash=1234"}))
	then.AssertThat(t, tokenExists(args, fake.host()), is.False())
}

func TestGs105peDebugReportPages(t *testing.T) {
	then.AssertThat(t, debugReportPages(GS105PE, "sw"), is.EqualTo([]string{
		"http://sw/switch_info.cgi", "http://sw/status.cgi", "http://sw/rateLimit.cgi",
		"http://sw/portBasedBasic.cgi", "http://sw/portBasedAdvanced.cgi", "http://sw/8021qBasic.cgi",
		"http://sw/8021qCf.cgi", "http://sw/8021qMembe.cgi", "http://sw/portPVID.cgi",
		"http://sw/portStatistics.cgi", "http://sw/igmp.cgi",
	}))
}

func TestLogoutEndsGs105peSessionWithGet(t *testing.T) {
	var mutex sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Cookie"))
		mutex.Unlock()
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	args := loggedInArgs(t, GS105PE, host)

	err := (&LogoutCommand{Address: host}).Run(args)

	then.AssertThat(t, err, is.Nil())
	mutex.Lock()
	defer mutex.Unlock()
	then.AssertThat(t, requests, is.EqualTo([]string{"GET /logout.cgi SID=session-1"}))
	then.AssertThat(t, tokenExists(args, host), is.False())
}
