package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/has"
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFindSystemInfoInHtml(t *testing.T) {
	var tests = []struct {
		model    string
		name     string
		firmware string
	}{
		{"GS305EP", "switch-courtyard", "V1.0.1.4"},
		{"GS308EP", "switch-patio", "V2.0.0.5"},
		{"GS308EPP", "GS308EPP", "V1.0.1.1"},
	}
	for _, test := range tests {
		t.Run(test.model, func(t *testing.T) {
			info, err := findSystemInfoInHtml(strings.NewReader(loadTestFile(test.model, "dashboard.cgi.html")))

			then.AssertThat(t, err, is.Nil())
			then.AssertThat(t, info.Name, is.EqualTo(test.name))
			then.AssertThat(t, info.Model, is.EqualTo(test.model))
			then.AssertThat(t, info.Firmware, is.EqualTo(test.firmware))
			then.AssertThat(t, info.Mac != "", is.True())
			then.AssertThat(t, info.Serial != "", is.True())
		})
	}
}

func TestFindGs308eSystemInfoInHtml(t *testing.T) {
	info, err := findSwitchInfoInHtml(strings.NewReader(loadTestFile("GS308E", "switch_info.htm.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, info, is.EqualTo(SystemInfo{
		Name:     "switch-playroom",
		Model:    "GS308E",
		Firmware: "V1.00.10EN",
		Mac:      "00:11:22:33:44:55",
		Serial:   "4XX0000000001",
		Dhcp:     true,
		Ip:       "192.168.0.24",
		Netmask:  "255.255.255.0",
		Gateway:  "192.168.0.1",
	}))
}

func TestFindGs308eSystemInfoInHtmlRejectsOtherPages(t *testing.T) {
	_, err := findSwitchInfoInHtml(strings.NewReader(loadTestFile("GS308E", "status.htm.html")))

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestFindSystemInfoInHtmlRejectsOtherPages(t *testing.T) {
	_, err := findSystemInfoInHtml(strings.NewReader(loadTestFile("GS308EP", "vlan.cgi.html")))

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestFindIpSettingsInHtml(t *testing.T) {
	var info SystemInfo
	err := findIpSettingsInHtml(strings.NewReader(loadTestFile("GS308EP", "ip_dhcp.cgi.html")), &info)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, info.Dhcp, is.True())
	then.AssertThat(t, info.Ip, is.EqualTo("192.168.0.22"))
	then.AssertThat(t, info.Netmask, is.EqualTo("255.255.255.0"))
	then.AssertThat(t, info.Gateway, is.EqualTo("192.168.0.1"))
}

func TestCheckConfigBackup(t *testing.T) {
	then.AssertThat(t, checkConfigBackup("NG\x00\x00GS308EP\x00"), is.Nil())
	then.AssertThat(t, checkConfigBackup(loadTestFile("GS305EP", "login.cgi.html")).Error(), has.Prefix("no content"))
	then.AssertThat(t, checkConfigBackup("<html><body>error</body></html>").Error(), has.Prefix("the switch answered with a web page"))
	then.AssertThat(t, checkConfigBackup("\r\n").Error(), is.EqualTo("the switch's answer (2 bytes) is not a configuration file"))
}

func TestSystemBackupWritesPrivateFile(t *testing.T) {
	config := "NG\x00\x00GS308EP\x00\x00binary\x01\x02"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		then.AssertThat(t, r.URL.String(), is.EqualTo("/confFile.cgi?cmd=backup_conf"))
		fmt.Fprint(w, config)
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "patio.cfg")
	args := &GlobalOptions{OutputFormat: JsonFormat, model: GS308EP, token: "x"}

	err := (&SystemBackupCommand{Address: strings.TrimPrefix(server.URL, "http://"), File: file}).Run(args)

	then.AssertThat(t, err, is.Nil())
	written, _ := os.ReadFile(file)
	then.AssertThat(t, string(written), is.EqualTo(config))
	if runtime.GOOS != "windows" { // Windows has no Unix permission bits
		stat, _ := os.Stat(file)
		then.AssertThat(t, stat.Mode().Perm(), is.EqualTo(os.FileMode(0600)))
	}
}

func TestSystemRebootNeedsYes(t *testing.T) {
	args := &GlobalOptions{model: GS308EP, token: "x"}

	err := (&SystemRebootCommand{Address: "192.0.2.1"}).Run(args)

	then.AssertThat(t, err.Error(), has.Prefix("rebooting takes everything"))
}

func TestSystemRebootPostsHashAndForgetsSession(t *testing.T) {
	page := loadTestFile("GS308EP", "rebootSwitch.cgi.html")
	var mutex sync.Mutex
	var posts []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fmt.Fprint(w, page)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mutex.Lock()
		posts = append(posts, r.URL.Path+" "+string(body))
		mutex.Unlock()
		// like the switch, drop the connection while rebooting
		connection, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			connection.Close()
		}
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	args := loggedInArgs(t, GS308EP, host)
	args.Quiet = true

	err := (&SystemRebootCommand{Address: host, Yes: true}).Run(args)

	then.AssertThat(t, err, is.Nil())
	mutex.Lock()
	defer mutex.Unlock()
	then.AssertThat(t, posts, is.EqualTo([]string{"/device_reboot.cgi hash=0123456789abcdef0123456789abcdef"}))
	then.AssertThat(t, tokenExists(args, host), is.False())
}

func TestSystemCommandsRejectOtherModels(t *testing.T) {
	args := &GlobalOptions{model: GS316EP, token: "x"}
	err := (&SystemInfoCommand{Address: "192.0.2.1"}).Run(args)
	then.AssertThat(t, err, is.Not(is.Nil()))

	args = &GlobalOptions{model: GS308E, token: "x"}
	err = (&SystemBackupCommand{Address: "192.0.2.1", File: filepath.Join(t.TempDir(), "x.cfg")}).Run(args)
	then.AssertThat(t, err.Error(), is.StringContaining("not supported on the GS308E"))
}
