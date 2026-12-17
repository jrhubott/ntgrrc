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

func TestFindIgmpPageStateInHtml(t *testing.T) {
	for _, model := range []string{"GS305EP", "GS308EP"} {
		t.Run(model, func(t *testing.T) {
			state, err := findIgmpPageStateInHtml(strings.NewReader(loadTestFile(model, "multicast.cgi.html")))

			then.AssertThat(t, err, is.Nil())
			then.AssertThat(t, state.Settings, is.EqualTo(IgmpSettings{
				Snooping:   true,
				VlanID:     "1",
				RouterPort: "none",
			}))
			then.AssertThat(t, state.Hash, is.EqualTo("0123456789abcdef0123456789abcdef"))
			then.AssertThat(t, state.RouterPorts["none"], is.EqualTo("0"))
			then.AssertThat(t, state.RouterPorts["1"], is.EqualTo("1"))
		})
	}
}

func TestFindIgmpPageStateInHtmlReadsRouterPortsOfModel(t *testing.T) {
	gs305, _ := findIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS305EP", "multicast.cgi.html")))
	gs308, _ := findIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS308EP", "multicast.cgi.html")))

	then.AssertThat(t, routerPortNames(gs305.RouterPorts), is.EqualTo("none, 1, 2, 3, 4, 5, any"))
	then.AssertThat(t, routerPortNames(gs308.RouterPorts), is.EqualTo("none, 1, 2, 3, 4, 5, 6, 7, 8, any"))
}

func TestFindIgmpPageStateInHtmlRejectsOtherPages(t *testing.T) {
	_, err := findIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS308EP", "vlan.cgi.html")))

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func gs308epIgmpState(t *testing.T) igmpPageState {
	state, err := findIgmpPageStateInHtml(strings.NewReader(loadTestFile("GS308EP", "multicast.cgi.html")))
	then.AssertThat(t, err, is.Nil())
	return state
}

func TestIgmpSetPlan(t *testing.T) {
	state := gs308epIgmpState(t)
	cmd := IgmpSetCommand{Vlan: 20, BlockUnknownMulticast: "ON", RouterPort: "any"}

	target, actions, err := cmd.plan(state)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, target, is.EqualTo(IgmpSettings{Snooping: true, VlanID: "20", BlockUnknownMulticast: true, RouterPort: "any"}))
	then.AssertThat(t, actions, is.EqualTo([]string{
		"VLAN 1 -> 20",
		"block unknown multicast off -> on",
		"router port none -> any",
	}))
}

func TestIgmpSetPlanWithoutChanges(t *testing.T) {
	_, actions, err := (&IgmpSetCommand{Snooping: "on", RouterPort: "none"}).plan(gs308epIgmpState(t))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(actions), is.EqualTo(0))
}

func TestIgmpSetPlanRejects(t *testing.T) {
	state := gs308epIgmpState(t)
	withoutVlan := gs308epIgmpState(t)
	withoutVlan.Settings.VlanID = ""
	var tests = []struct {
		name  string
		cmd   IgmpSetCommand
		state igmpPageState
	}{
		{"snooping value", IgmpSetCommand{Snooping: "yes"}, state},
		{"router port", IgmpSetCommand{RouterPort: "9"}, state},
		{"VLAN out of range", IgmpSetCommand{Vlan: 4095}, state},
		{"VLAN while snooping is off", IgmpSetCommand{Snooping: "off", Vlan: 2}, state},
		{"VLAN the switch doesn't offer", IgmpSetCommand{Vlan: 2}, withoutVlan},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := test.cmd.plan(test.state)

			then.AssertThat(t, err, is.Not(is.Nil()))
		})
	}
}

func TestIgmpFormSendsVlanOnlyWhileSnooping(t *testing.T) {
	state := gs308epIgmpState(t)

	then.AssertThat(t, igmpForm(state, IgmpSettings{Snooping: true, VlanID: "1", RouterPort: "3"}),
		is.EqualTo("hash=0123456789abcdef0123456789abcdef&status=1&VLAN_ID_ENABLED=1&IP_HEADER=0&BLOCK_UN_MUL_ADDR=0&ROUTER_PORT=3"))
	then.AssertThat(t, igmpForm(state, IgmpSettings{VlanID: "1", ValidateIgmpv3Header: true, RouterPort: "any"}),
		is.EqualTo("hash=0123456789abcdef0123456789abcdef&status=0&IP_HEADER=1&BLOCK_UN_MUL_ADDR=0&ROUTER_PORT=9"))
}

func TestIgmpSetPostsOnlyWhenSomethingChanges(t *testing.T) {
	page := loadTestFile("GS308EP", "multicast.cgi.html")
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
	args := &GlobalOptions{OutputFormat: JsonFormat, model: GS308EP, token: "x"}
	recorded := func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]string{}, posts...)
	}

	err := (&IgmpSetCommand{Address: host, Snooping: "on"}).Run(args)
	then.AssertThat(t, err, is.Nil())
	err = (&IgmpSetCommand{Address: host, Snooping: "off", DryRun: true}).Run(args)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(recorded()), is.EqualTo(0))

	// the fake switch keeps showing the old page, so the check after the change fails
	err = (&IgmpSetCommand{Address: host, Snooping: "off"}).Run(args)
	then.AssertThat(t, err, is.Not(is.Nil()))
	then.AssertThat(t, recorded(), is.EqualTo([]string{
		"hash=0123456789abcdef0123456789abcdef&status=0&IP_HEADER=0&BLOCK_UN_MUL_ADDR=0&ROUTER_PORT=0",
	}))
}
