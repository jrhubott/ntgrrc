package main

import (
	"strings"
	"testing"

	"github.com/corbym/gocrest/has"
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFindVlanConfigInHtmlAdvanced8021Q(t *testing.T) {
	config, err := findVlanConfigInHtml(strings.NewReader(loadTestFile("GS308EP", "vlan.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, config.Mode, is.EqualTo(VlanModeAdvanced8021Q))

	then.AssertThat(t, config.Vlans, has.Length[Vlan](2))
	then.AssertThat(t, config.Vlans[0], is.EqualTo(Vlan{
		ID:            1,
		Name:          "Default",
		TaggedPorts:   nil,
		UntaggedPorts: []int{1, 2, 3, 4, 5, 6, 7},
	}))
	then.AssertThat(t, config.Vlans[1], is.EqualTo(Vlan{
		ID:            30,
		Name:          "WAN_BACKUP",
		TaggedPorts:   []int{1},
		UntaggedPorts: []int{8},
	}))

	then.AssertThat(t, config.Ports, has.Length[VlanPort](8))
	then.AssertThat(t, config.Ports[0], is.EqualTo(VlanPort{Index: 1, Name: "Uplink", Pvid: 1, Vlans: []int{1, 30}}))
	then.AssertThat(t, config.Ports[1], is.EqualTo(VlanPort{Index: 2, Name: "CAM-Backyard PTZ", Pvid: 1, Vlans: []int{1}}))
	then.AssertThat(t, config.Ports[7], is.EqualTo(VlanPort{Index: 8, Name: "VLAN 30-Starlink", Pvid: 30, Vlans: []int{30}}))
}

func TestFindVlanConfigInHtmlVlanDisabled(t *testing.T) {
	config, err := findVlanConfigInHtml(strings.NewReader(loadTestFile("GS305EP", "vlan.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, config.Mode, is.EqualTo(VlanModeDisabled))
	then.AssertThat(t, config.Vlans, has.Length[Vlan](0))
	then.AssertThat(t, config.Ports, has.Length[VlanPort](0))
}

func TestFindVlanConfigInHtmlUnsupportedMode(t *testing.T) {
	html := `<input type=hidden id='vlanMod' value="3">`

	config, err := findVlanConfigInHtml(strings.NewReader(html))

	then.AssertThat(t, config.Mode, is.EqualTo(VlanModeBasic8021Q))
	then.AssertThat(t, err.Error(), is.EqualTo("showing VLANs in 'Basic 802.1Q' mode is not supported yet"))
}

func TestFindVlanConfigInHtmlMissingMode(t *testing.T) {
	_, err := findVlanConfigInHtml(strings.NewReader("<html></html>"))

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestParseVlanMembers(t *testing.T) {
	tagged, untagged := parseVlanMembers("13333332")

	then.AssertThat(t, tagged, is.EqualTo([]int{1}))
	then.AssertThat(t, untagged, is.EqualTo([]int{8}))
}

func TestParsePvidString(t *testing.T) {
	pvid, vlans := parsePvidString("1*, 30, ")

	then.AssertThat(t, pvid, is.EqualTo(1))
	then.AssertThat(t, vlans, is.EqualTo([]int{1, 30}))
}

func TestFindVlanStatusEnabledInHtml(t *testing.T) {
	for _, fileName := range []string{"8021qCf.htm.html", "8021qBasic.htm.html", "portBsdBsc.htm.html", "portBsdAdv.htm.html"} {
		t.Run(fileName, func(t *testing.T) {
			enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(loadTestFile("GS308E", fileName)))

			then.AssertThat(t, err, is.Nil())
			then.AssertThat(t, enabled, is.False())
		})
	}

	enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(`<input type='radio' value='Disable' name='status' disabled /><input type='radio' value='Enable' name='status' disabled checked/>`))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, enabled, is.True())

	_, err = findVlanStatusEnabledInHtml(strings.NewReader("<html></html>"))
	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestCheckIsLoginRequiredGS308E(t *testing.T) {
	then.AssertThat(t, checkIsLoginRequired(loadTestFile("GS308E", "redirect_to_login.html")), is.True())
	then.AssertThat(t, checkIsLoginRequired(loadTestFile("GS308E", "8021qCf.htm.html")), is.False())
	then.AssertThat(t, checkIsLoginRequired(loadTestFile("GS308EP", "vlan.cgi.html")), is.False())
	then.AssertThat(t, checkIsLoginRequired(loadTestFile("GS305EP", "vlan.cgi.html")), is.False())
}
