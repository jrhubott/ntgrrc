package main

import (
	"strings"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

// patioVlanPage is switch-patio's vlan.cgi: VLAN 1 untagged on ports 1-7; VLAN 30 tagged on 1, untagged on 8;
// port 8 has PVID 30, all others PVID 1
func patioVlanPage(t *testing.T) vlanPageState {
	t.Helper()
	state, err := findVlanPageStateInHtml(loadTestFile("GS308EP", "vlan.cgi.html"))
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func strPtr(s string) *string { return &s }

func TestFindVlanPageStateInHtml(t *testing.T) {
	state := patioVlanPage(t)

	then.AssertThat(t, state.Hash, is.EqualTo("200c1d31fb0d8036c1c8bbc58ed7e5cb"))
	then.AssertThat(t, state.VlanNum, is.EqualTo("2"))
	then.AssertThat(t, state.VoiceVlanID, is.EqualTo(0))
	then.AssertThat(t, state.VoiceVlanCos, is.EqualTo("6"))
	then.AssertThat(t, state.Config.Mode, is.EqualTo(VlanModeAdvanced8021Q))
}

func TestPlanVlanSetCreatesVlan(t *testing.T) {
	change, err := planVlanSet(patioVlanPage(t).Config, 20, strPtr("IoT"), []int{1}, []int{4}, nil)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Changed, is.True())
	then.AssertThat(t, change.Exists, is.False())
	then.AssertThat(t, change.Name, is.EqualTo("IoT"))
	then.AssertThat(t, change.Members, is.EqualTo("13323333"))
	then.AssertThat(t, change.Action, is.EqualTo("add VLAN 20 'IoT': tagged 1, untagged 4"))
}

func TestPlanVlanSetUnchanged(t *testing.T) {
	change, err := planVlanSet(patioVlanPage(t).Config, 30, nil, []int{1}, []int{8}, nil)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Changed, is.False())
	then.AssertThat(t, change.Name, is.EqualTo("WAN_BACKUP"))
}

func TestPlanVlanSetChangesOnlyListedPorts(t *testing.T) {
	change, err := planVlanSet(patioVlanPage(t).Config, 30, nil, []int{7}, nil, nil)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Changed, is.True())
	then.AssertThat(t, change.Exists, is.True())
	then.AssertThat(t, change.Members, is.EqualTo("13333312"))
	then.AssertThat(t, change.Action, is.EqualTo("change VLAN 30 'WAN_BACKUP': tagged 1 7, untagged 8 (was: tagged 1, untagged 8)"))
}

func TestPlanVlanSetRenames(t *testing.T) {
	change, err := planVlanSet(patioVlanPage(t).Config, 30, strPtr("STARLINK"), nil, nil, nil)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Changed, is.True())
	then.AssertThat(t, change.Members, is.EqualTo("13333332"))
	then.AssertThat(t, change.Action, is.EqualTo("change VLAN 30 'STARLINK': tagged 1, untagged 8 (was 'WAN_BACKUP')"))
}

func TestPlanVlanSetRejects(t *testing.T) {
	config := patioVlanPage(t).Config
	tests := []struct {
		name          string
		vlanID        int
		vlanName      *string
		tagged        []int
		untagged      []int
		exclude       []int
		expectedError string
	}{
		{"VLAN ID too low", 0, nil, []int{1}, nil, nil, "VLAN ID must be between 1 and 4094"},
		{"VLAN ID too high", 4095, nil, []int{1}, nil, nil, "VLAN ID must be between 1 and 4094"},
		{"name too long", 20, strPtr("fifteen chars!!"), []int{1}, nil, nil, "VLAN name must be at most 14 characters"},
		{"name not ASCII", 20, strPtr("café"), []int{1}, nil, nil, "VLAN name must be printable ASCII"},
		{"port out of range", 20, nil, []int{9}, nil, nil, "port 9 doesn't exist; the switch has ports 1-8"},
		{"port listed twice", 20, nil, []int{1}, []int{1}, nil, "port 1 is listed more than once"},
		{"no members", 20, nil, nil, nil, nil, "VLAN 20 would have no member ports"},
		{"exclude PVID port", 30, nil, nil, nil, []int{8}, "port 8 has PVID 30; change its PVID before removing it from VLAN 30"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := planVlanSet(config, test.vlanID, test.vlanName, test.tagged, test.untagged, test.exclude)

			then.AssertThat(t, err, is.Not(is.Nil()))
			then.AssertThat(t, err.Error(), is.EqualTo(test.expectedError))
		})
	}
}

func TestPlanVlanDelete(t *testing.T) {
	config := patioVlanPage(t).Config
	config.Vlans = append(config.Vlans, Vlan{ID: 20, Name: "IoT", TaggedPorts: []int{1}})

	action, changed, err := planVlanDelete(config, 20)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, changed, is.True())
	then.AssertThat(t, action, is.EqualTo("delete VLAN 20 'IoT'"))

	_, changed, err = planVlanDelete(config, 99)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, changed, is.False())

	_, _, err = planVlanDelete(config, 1)
	then.AssertThat(t, err.Error(), is.EqualTo("VLAN 1 can't be deleted"))

	_, _, err = planVlanDelete(config, 30)
	then.AssertThat(t, err.Error(), is.EqualTo("port 8 has PVID 30; change its PVID before deleting VLAN 30"))
}

func TestPlanPvid(t *testing.T) {
	config := patioVlanPage(t).Config

	actions, ports, err := planPvid(config, []int{1, 8}, 30)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, ports, is.EqualTo([]int{1}))
	then.AssertThat(t, actions, is.EqualTo([]string{"set port 1 PVID to 30 (was 1)"}))

	_, ports, err = planPvid(config, []int{8}, 30)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(ports), is.EqualTo(0))

	_, _, err = planPvid(config, []int{2}, 30)
	then.AssertThat(t, err.Error(), is.EqualTo("port 2 is not a member of VLAN 30; add it to the VLAN first"))

	_, _, err = planPvid(config, []int{1}, 99)
	then.AssertThat(t, err.Error(), is.EqualTo("VLAN 99 doesn't exist"))

	_, _, err = planPvid(config, []int{9}, 30)
	then.AssertThat(t, err.Error(), is.EqualTo("port 9 doesn't exist; the switch has ports 1-8"))
}

func TestCheckVlanWriteResponse(t *testing.T) {
	then.AssertThat(t, checkVlanWriteResponse("<div class='x'>...</div>"), is.Nil())
	then.AssertThat(t, checkVlanWriteResponse("CHECK HASH FAILED").Error(), is.EqualTo("the switch rejected the request (session expired?); please, (re-)login first"))
	then.AssertThat(t, strings.Contains(checkVlanWriteResponse("ml762").Error(), "ml762"), is.True())
}

func TestEncodeFormKeepsOrderAndEncodesLikeTheUI(t *testing.T) {
	body := encodeForm([]formField{{"hash", "abc"}, {"VLAN_NAME", "Smart Home&TV"}, {"hiddenMem", "13323333"}})

	then.AssertThat(t, body, is.EqualTo("hash=abc&VLAN_NAME=Smart%20Home%26TV&hiddenMem=13323333"))
}

func TestPlanVlanMode(t *testing.T) {
	action, changed, err := planVlanMode(VlanModeDisabled, VlanModeAdvanced8021Q, false)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, changed, is.True())
	then.AssertThat(t, action, is.EqualTo("change VLAN mode from 'disabled' to 'Advanced 802.1Q'"))

	_, changed, err = planVlanMode(VlanModeAdvanced8021Q, VlanModeAdvanced8021Q, false)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, changed, is.False())

	_, _, err = planVlanMode(VlanModeAdvanced8021Q, VlanModeDisabled, false)
	then.AssertThat(t, err.Error(), is.EqualTo("changing the VLAN mode from 'Advanced 802.1Q' to 'disabled' erases all VLAN settings; pass --erase-vlan-config to do it anyway"))

	action, changed, err = planVlanMode(VlanModeAdvanced8021Q, VlanModeDisabled, true)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, changed, is.True())
	then.AssertThat(t, action, is.EqualTo("change VLAN mode from 'Advanced 802.1Q' to 'disabled', erasing all VLAN settings"))
}

func TestParseVlanModeFlag(t *testing.T) {
	then.AssertThat(t, vlanModeFlags["advanced-8021q"], is.EqualTo(VlanModeAdvanced8021Q))
	then.AssertThat(t, vlanModeFlags["disabled"], is.EqualTo(VlanModeDisabled))
	then.AssertThat(t, len(vlanModeFlags), is.EqualTo(5))
}

func TestFindVlanPageStateInHtmlUnsupportedModeKeepsModeAndHash(t *testing.T) {
	html := `<input type=hidden id='hash' value="abc"><input type=hidden id='vlanMod' value="3">`

	state, err := findVlanPageStateInHtml(html)

	then.AssertThat(t, err.Error(), is.EqualTo("showing VLANs in 'Basic 802.1Q' mode is not supported yet"))
	then.AssertThat(t, state.Config.Mode, is.EqualTo(VlanModeBasic8021Q))
	then.AssertThat(t, state.Hash, is.EqualTo("abc"))
}

func TestFindVlanPageStateInHtmlDisabledMode(t *testing.T) {
	state, err := findVlanPageStateInHtml(loadTestFile("GS305EP", "vlan.cgi.html"))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, state.Config.Mode, is.EqualTo(VlanModeDisabled))
	then.AssertThat(t, state.Hash, is.EqualTo("ab15452ca682149524af0b0ab52b73e0"))
}

func TestPlanVlanSetOnFivePortSwitch(t *testing.T) {
	state, err := findVlanPageStateInHtml(loadTestFile("GS305EP", "vlan_adv8021q.cgi.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, state.Config.Mode, is.EqualTo(VlanModeAdvanced8021Q))
	then.AssertThat(t, len(state.Config.Ports), is.EqualTo(5))

	change, err := planVlanSet(state.Config, 99, strPtr("test"), []int{3}, nil, nil)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Members, is.EqualTo("33133"))

	_, err = planVlanSet(state.Config, 99, nil, []int{6}, nil, nil)
	then.AssertThat(t, err.Error(), is.EqualTo("port 6 doesn't exist; the switch has ports 1-5"))
}

func TestFindVlanPortNamesLeavesUnnamedPortsEmpty(t *testing.T) {
	state, err := findVlanPageStateInHtml(loadTestFile("GS305EP", "vlan_adv8021q.cgi.html"))
	then.AssertThat(t, err, is.Nil())

	names := []string{}
	for _, port := range state.Config.Ports {
		names = append(names, port.Name)
	}

	// the switch shows "unnamed" for ports without a name; "port settings" reports those as ""
	then.AssertThat(t, names, is.EqualTo([]string{"Courtyard Camera", "", "", "Backyard AP", "Uplink"}))
}
