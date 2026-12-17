package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func planTestPoeSet(model NetgearModel, poe PoeSetConfigCommand, settings []PoePortSetting) ([]poePlan, error) {
	request, err := poe.canonical()
	if err != nil {
		return nil, err
	}
	return planPoeSet(model, request, settings)
}

func TestPoeSetCanonicalRejectsBadValues(t *testing.T) {
	tests := []struct {
		poe     PoeSetConfigCommand
		message string
	}{
		{PoeSetConfigCommand{PortPwr: "on"}, "port power could not be set. Accepted values are: enable, disable"},
		{PoeSetConfigCommand{LongerDetect: "maybe"}, "longer detection time could not be set. Accepted values are: disable, enable"},
		{PoeSetConfigCommand{LongerDetect: "Get Value Fault"}, "longer detection time could not be set. Accepted values are: disable, enable"},
		{PoeSetConfigCommand{PwrLimit: "lots"}, "invalid power limit value: 'lots'; it must be a number of watts, at least 3.0"},
		{PoeSetConfigCommand{PortPrio: "urgent"}, "port priority could not be set. Accepted values are: critical, high, low"},
	}
	for _, test := range tests {
		_, err := test.poe.canonical()
		then.AssertThat(t, err.Error(), is.EqualTo(test.message))
	}
}

func TestPlanPoeSetGs30x(t *testing.T) {
	settings, _ := findPoePortConfInHtml(GS308EPP, strings.NewReader(loadTestFile("GS308EPP", "PoEPortConfig.cgi.html")))

	plans, err := planTestPoeSet(GS308EPP, PoeSetConfigCommand{Ports: []int{1}, PortPwr: "disable", PortPrio: "LOW", PwrLimit: "30"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(0))

	plans, err = planTestPoeSet(GS308EPP, PoeSetConfigCommand{Ports: []int{1}, PortPwr: "enable", PortPrio: "high"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, describePortChanges(plans[0].Port, plans[0].Changes), is.EqualTo("port 1: power disabled -> enabled, priority low -> high"))

	_, err = planTestPoeSet(GS308EPP, PoeSetConfigCommand{Ports: []int{1}, PwrLimit: "31"}, settings)
	then.AssertThat(t, err.Error(), is.EqualTo("port 1: power limit 31.0 W is out of range for mode 802.3at: 3.0 to 30.0 W"))

	_, err = planTestPoeSet(GS308EPP, PoeSetConfigCommand{Ports: []int{1}, PwrMode: "802.3af", PwrLimit: "20"}, settings)
	then.AssertThat(t, err.Error(), is.EqualTo("port 1: power limit 20.0 W is out of range for mode 802.3af: 3.0 to 15.4 W"))
}

func TestPlanPoeSetGs30xKeepsSwitchDefaultLimit(t *testing.T) {
	settings, _ := findPoePortConfInHtml(GS308EPP, strings.NewReader(loadTestFile("GS308EPP", "PoEPortConfig.cgi.html")))
	settings[0].PwrLimit = "31.2" // the switch's own default, above what its UI lets users set

	plans, err := planTestPoeSet(GS308EPP, PoeSetConfigCommand{Ports: []int{1}, PortPrio: "high"}, settings)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(1))
}

func TestPlanPoeSetGs316ComparesDisplayedNames(t *testing.T) {
	settings, _ := findPoePortConfInHtml(GS316EP, strings.NewReader(loadTestFile("GS316EP", "poePortConf.html")))

	plans, err := planTestPoeSet(GS316EP, PoeSetConfigCommand{Ports: []int{1}, PortPrio: "low", DetecType: "IEEE 802", LongerDetect: "disable", LimitType: "user"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(0))

	plans, err = planTestPoeSet(GS316EP, PoeSetConfigCommand{Ports: []int{1}, PwrLimit: "15"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, describePortChanges(plans[0].Port, plans[0].Changes), is.EqualTo("port 1: limit (W) 30.0 -> 15.0"))
}

func TestPoeSetSendsOnlyChangedPorts(t *testing.T) {
	page := loadTestFile("GS308EPP", "PoEPortConfig.cgi.html")
	var mutex sync.Mutex
	var posts []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			mutex.Lock()
			posts = append(posts, string(body))
			mutex.Unlock()
			fmt.Fprint(w, "SUCCESS")
			return
		}
		fmt.Fprint(w, page)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	args := &GlobalOptions{OutputFormat: JsonFormat, model: GS308EPP, token: "x"}

	err := (&PoeSetConfigCommand{Address: host, Ports: []int{1, 2}, PortPrio: "high", DryRun: true}).Run(args)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(posts), is.EqualTo(0))

	err = (&PoeSetConfigCommand{Address: host, Ports: []int{1, 2}, PortPwr: "disable"}).Run(args)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(posts), is.EqualTo(0))

	err = (&PoeSetConfigCommand{Address: host, Ports: []int{2}, PortPrio: "high"}).Run(args)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(posts), is.EqualTo(1))
	then.AssertThat(t, posts[0], is.StringContaining("PORT_PRIO=2"))
	then.AssertThat(t, posts[0], is.StringContaining("portID=1"))
}
