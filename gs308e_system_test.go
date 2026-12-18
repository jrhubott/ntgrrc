package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFindGs308ePortStatisticsInHtml(t *testing.T) {
	statistics, err := findGs308ePortStatisticsInHtml(strings.NewReader(loadTestFile("GS308E", "portStats.htm.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(statistics), is.EqualTo(8))
	then.AssertThat(t, statistics[0], is.EqualTo(PortStatistics{Index: 1, BytesReceived: 0x000EF02F, BytesSent: 0x00096996}))
	then.AssertThat(t, statistics[1], is.EqualTo(PortStatistics{Index: 2}))
	then.AssertThat(t, statistics[4], is.EqualTo(PortStatistics{Index: 5, BytesReceived: 0x0004CA70, BytesSent: 0x000F6339}))
}

func TestFindGs308ePortStatisticsInHtmlRejectsBadPages(t *testing.T) {
	_, err := findGs308ePortStatisticsInHtml(strings.NewReader(loadTestFile("GS308E", "switch_info.htm.html")))
	then.AssertThat(t, err.Error(), is.StringContaining("portID"))

	page := strings.Replace(loadTestFile("GS308E", "portStats.htm.html"), "name='crcPkt' value='00000000'", "name='crcPkt' value='x'", 1)
	_, err = findGs308ePortStatisticsInHtml(strings.NewReader(page))
	then.AssertThat(t, err.Error(), is.StringContaining("crcPkt value for port 1"))
}

func TestClassicPlusPageNamesTheStatisticsPage(t *testing.T) {
	then.AssertThat(t, classicPlusPage(GS308E, "portStats.htm"), is.EqualTo("portStats.htm"))
	then.AssertThat(t, classicPlusPage(GS305E, "portStats.htm"), is.EqualTo("portStatistics.cgi"))
}

func TestFindGs308eIgmpPageStateInHtml(t *testing.T) {
	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS308E", "igmp.htm.html")))

	then.AssertThat(t, err, is.Nil())
	// the GS308E has no static router port
	then.AssertThat(t, state.Settings, is.EqualTo(IgmpSettings{Snooping: true, VlanID: "1"}))
	then.AssertThat(t, len(state.RouterPorts), is.EqualTo(0))
	then.AssertThat(t, state.Hash, is.EqualTo("1234"))
}

func TestGs308eIgmpFormMatchesTheBrowsers(t *testing.T) {
	page := loadTestFile("GS308E", "igmp.htm.html")
	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(page))
	then.AssertThat(t, err, is.Nil())

	target, actions, err := (&IgmpSetCommand{BlockUnknownMulticast: "on", Vlan: 2}).plan(state)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, actions, is.EqualTo([]string{"VLAN 1 -> 2", "block unknown multicast off -> on"}))

	browser, err := browserForm(page, map[string]string{"VLAN_ID_ENABLED": "2", "BLOCK_UN_MUL_ADDR": "1"})
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(classicIgmpForm(state, target)), is.EqualTo(encodeForm(browser)))
	then.AssertThat(t, encodeForm(classicIgmpForm(state, target)), is.EqualTo("status=1&VLAN_ID_ENABLED=2&IP_HEADER=0&BLOCK_UN_MUL_ADDR=1&hash=1234"))

	// snooping off: no VLAN, and still no router port
	target, _, err = (&IgmpSetCommand{Snooping: "off"}).plan(state)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(classicIgmpForm(state, target)), is.EqualTo("status=0&IP_HEADER=0&BLOCK_UN_MUL_ADDR=0&hash=1234"))
}

func TestGs308eIgmpSetRejectsRouterPort(t *testing.T) {
	state, err := findClassicIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS308E", "igmp.htm.html")))
	then.AssertThat(t, err, is.Nil())

	_, _, err = (&IgmpSetCommand{RouterPort: "1"}).plan(state)

	then.AssertThat(t, err.Error(), is.StringContaining("no static router port setting"))
}

func TestCheckConfigBackupAcceptsGs308eFiles(t *testing.T) {
	then.AssertThat(t, checkConfigBackup("FMv6\x02\x47qos\x00"), is.Nil())
}

// fakeGs308e serves the captured GS308E pages and records every request. The reboot page wasn't captured from a GS308E,
// so it serves the GS105PE's (the same page as .cgi); the configuration file is a made-up one with the GS308E's header.
type fakeGs308e struct {
	mutex    sync.Mutex
	requests []string
	server   *httptest.Server
}

func newFakeGs308e(t *testing.T) *fakeGs308e {
	fake := &fakeGs308e{}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mutex.Lock()
		fake.requests = append(fake.requests, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		fake.mutex.Unlock()
		if r.Method != http.MethodGet {
			return
		}
		switch r.URL.Path {
		case "/device_reboot.htm":
			_, _ = w.Write([]byte(loadTestFile("GS105PE", "device_reboot.cgi.html")))
		case "/config_data.bin":
			_, _ = w.Write([]byte("FMv6\x02\x47qos\x00"))
		default:
			_, _ = w.Write([]byte(loadTestFile("GS308E", strings.TrimPrefix(r.URL.Path, "/")+".html")))
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeGs308e) host() string {
	return strings.TrimPrefix(fake.server.URL, "http://")
}

func (fake *fakeGs308e) recorded() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string(nil), fake.requests...)
}

func TestGs308eReadCommandsUseItsPages(t *testing.T) {
	fake := newFakeGs308e(t)
	host := fake.host()
	backupFile := filepath.Join(t.TempDir(), "GS308E.cfg")
	commands := []struct {
		run   func(args *GlobalOptions) error
		pages []string
	}{
		{(&PortStatisticsCommand{Address: host}).Run, []string{"GET /portStats.htm"}},
		{(&IgmpSettingsCommand{Address: host}).Run, []string{"GET /igmp.htm"}},
		{(&SystemBackupCommand{Address: host, File: backupFile}).Run, []string{"GET /config_data.bin"}},
	}
	for _, command := range commands {
		before := len(fake.recorded())

		args := loggedInArgs(t, GS308E, host)
		args.OutputFormat = MarkdownFormat
		err := command.run(args)

		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, fake.recorded()[before:], is.EqualTo(command.pages))
	}
	config, err := os.ReadFile(backupFile)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, string(config), is.EqualTo("FMv6\x02\x47qos\x00"))
}

func TestGs308eIgmpSetPostsToIgmpCgi(t *testing.T) {
	fake := newFakeGs308e(t)
	args := loggedInArgs(t, GS308E, fake.host())
	args.OutputFormat = MarkdownFormat

	// the fake switch doesn't change, so the check afterwards fails; the post is what's tested
	_ = (&IgmpSetCommand{Address: fake.host(), BlockUnknownMulticast: "on"}).Run(args)

	then.AssertThat(t, fake.recorded()[:2], is.EqualTo([]string{
		"GET /igmp.htm",
		"POST /igmp.cgi status=1&VLAN_ID_ENABLED=1&IP_HEADER=0&BLOCK_UN_MUL_ADDR=1&hash=1234",
	}))
}

func TestGs308eRebootTicksTheConfirmationBox(t *testing.T) {
	fake := newFakeGs308e(t)
	args := loggedInArgs(t, GS308E, fake.host())
	args.Quiet = true

	err := (&SystemRebootCommand{Address: fake.host(), Yes: true}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.recorded(), is.EqualTo([]string{"GET /device_reboot.htm", "POST /device_reboot.cgi CBox=on&hash=1234"}))
	then.AssertThat(t, tokenExists(args, fake.host()), is.False())
}

func TestGs308eDebugReportPages(t *testing.T) {
	then.AssertThat(t, debugReportPages(GS308E, "sw"), is.EqualTo([]string{
		"http://sw/switch_info.htm", "http://sw/status.htm", "http://sw/rateLimit.htm",
		"http://sw/portBsdBsc.htm", "http://sw/portBsdAdv.htm", "http://sw/8021qBasic.htm",
		"http://sw/8021qCf.htm", "http://sw/8021qMembe.htm", "http://sw/portPVID.htm",
		"http://sw/portStats.htm", "http://sw/igmp.htm",
	}))
}
