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

func TestFindHashInPortHtml(t *testing.T) {
	hash, err := findHashInHtml(GS308EPP, strings.NewReader(loadTestFile("GS308EPP", "dashboard.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, hash, is.EqualTo("4f11f5d64ef3fd75a92a9f2ad1de3060"))
}

func TestCollectChangedPortConfiguration(t *testing.T) {
	var ports = []int{1, 2}
	var settings = []PortSetting{
		{
			Index:            1,
			Name:             "port 1",
			Speed:            "1",
			IngressRateLimit: "2",
			EgressRateLimit:  "2",
			FlowControl:      "2",
		},
		{
			Index:            2,
			Name:             "port 2",
			Speed:            "3",
			IngressRateLimit: "1",
			EgressRateLimit:  "2",
			FlowControl:      "1",
		},
	}
	changed := collectChangedPortConfiguration(ports, settings)
	then.AssertThat(t, len(changed), is.EqualTo(2))
	then.AssertThat(t, int(changed[1].Index), is.EqualTo(2))
}

func TestCreatePortSettingUpdatePayloadGs316ep(t *testing.T) {
	token := "xyz123"
	newName := "newName"
	portSet := PortSetCommand{
		Name:             &newName,
		Ports:            []int{16},
		Speed:            "10M half",
		IngressRateLimit: "1 Mbit/s",
		EgressRateLimit:  "16 Mbit/s",
		FlowControl:      "On",
	}
	currentSetting := PortSetting{
		Name: "oldName",
	}
	value, err := createPortSettingUpdatePayloadGs316ep(&portSet, currentSetting, token, "16")
	then.AssertThat(t, err, is.Nil())

	then.AssertThat(t, value.Encode(), is.StringContaining("Gambit=xyz123"))

	then.AssertThat(t, value.Encode(), is.StringContaining("PORT_NO=16"))
	then.AssertThat(t, value.Encode(), is.StringContaining("PORT_NAME=newName"))

	then.AssertThat(t, value.Encode(), is.StringContaining("PORT_CTRL_MODE=2"))
	then.AssertThat(t, value.Encode(), is.StringContaining("PORT_CTRL_SPEED=1"))
	then.AssertThat(t, value.Encode(), is.StringContaining("PORT_CTRL_DUPLEX=2"))

	then.AssertThat(t, value.Encode(), is.StringContaining("INGRESS=3"))
	then.AssertThat(t, value.Encode(), is.StringContaining("EGRESS=7"))

	then.AssertThat(t, value.Encode(), is.StringContaining("FLOW_CONTROL=4"))
}

// fakePortSwitch serves the GS308EPP dashboard and records the POSTs
func fakePortSwitch(t *testing.T) (host string, posts *[]string) {
	dashboard := loadTestFile("GS308EPP", "dashboard.cgi.html")
	var mutex sync.Mutex
	posts = &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			mutex.Lock()
			*posts = append(*posts, string(body))
			mutex.Unlock()
			fmt.Fprint(w, "SUCCESS")
			return
		}
		fmt.Fprint(w, dashboard)
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://"), posts
}

func TestPortSetKeepsEachPortsName(t *testing.T) {
	host, posts := fakePortSwitch(t)
	args := &GlobalOptions{OutputFormat: JsonFormat, model: GS308EPP, token: "x"}

	err := (&PortSetCommand{Address: host, Ports: []int{1, 2}, FlowControl: "On"}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(*posts), is.EqualTo(2))
	then.AssertThat(t, (*posts)[0], is.StringContaining("DESCRIPTION=port+name+1"))
	then.AssertThat(t, (*posts)[1], is.StringContaining("DESCRIPTION=&"))
}

func TestPortSetSendsNothingForDryRunOrNoChange(t *testing.T) {
	host, posts := fakePortSwitch(t)
	args := &GlobalOptions{OutputFormat: JsonFormat, model: GS308EPP, token: "x"}

	err := (&PortSetCommand{Address: host, Ports: []int{1}, FlowControl: "On", DryRun: true}).Run(args)
	then.AssertThat(t, err, is.Nil())
	err = (&PortSetCommand{Address: host, Ports: []int{1, 2}, FlowControl: "off", Speed: "auto"}).Run(args)
	then.AssertThat(t, err, is.Nil())

	then.AssertThat(t, len(*posts), is.EqualTo(0))
}

func TestPlanPortSetGs316ComparesDisplayedNames(t *testing.T) {
	settings, _ := findPortSettingsInHtml(GS316EP, strings.NewReader(loadTestFile("GS316EP", "dashboard.html")))

	plans, err := planTestPortSet(GS316EP, PortSetCommand{Ports: []int{2}, Speed: "10M half", FlowControl: "On"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(0))

	plans, err = planTestPortSet(GS316EP, PortSetCommand{Ports: []int{2}, FlowControl: "Off"}, settings)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, describePortChanges(plans[0].Port, plans[0].Changes), is.EqualTo("port 2: flow control ON -> Off"))
}

func TestPortSetCanonicalAcceptsEveryValueInAnyCase(t *testing.T) {
	for _, value := range portSpeedMap {
		request, err := (&PortSetCommand{Speed: strings.ToUpper(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.Speed, is.EqualTo(value))
	}
	for _, value := range portRateLimitMap {
		request, err := (&PortSetCommand{IngressRateLimit: strings.ToLower(value), EgressRateLimit: value}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.IngressRateLimit, is.EqualTo(value))
		then.AssertThat(t, request.EgressRateLimit, is.EqualTo(value))
	}
	for _, value := range portFlowControlMap {
		request, err := (&PortSetCommand{FlowControl: strings.ToLower(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.FlowControl, is.EqualTo(value))
	}
}

func TestPortSetCanonicalRejects(t *testing.T) {
	longName := "Embiggened Port Name"
	tests := []struct {
		portSet PortSetCommand
		message string
	}{
		{PortSetCommand{Speed: "1000M"}, "port speed could not be set. Accepted values are: " + valuesAsString(portSpeedMap)},
		{PortSetCommand{IngressRateLimit: "fast"}, "ingress rate limit could not be set. Accepted values are: " + valuesAsString(portRateLimitMap)},
		{PortSetCommand{EgressRateLimit: "fast"}, "egress rate limit could not be set. Accepted values are: " + valuesAsString(portRateLimitMap)},
		{PortSetCommand{FlowControl: "maybe"}, "flow control could not be set. Accepted values are: Off, On"},
		{PortSetCommand{Name: &longName}, "port name could not be set. PortSetting name must be 16 characters or less"},
	}
	for _, test := range tests {
		_, err := test.portSet.canonical()
		then.AssertThat(t, err.Error(), is.EqualTo(test.message))
	}
}
