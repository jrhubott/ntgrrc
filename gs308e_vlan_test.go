package main

import (
	"strings"
	"testing"
	"time"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFindGs308eVlanListInHtml(t *testing.T) {
	list, err := findGs308eVlanListInHtml(strings.NewReader(loadTestFile("GS308E", "8021qCf_enabled.htm.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, list.Enabled, is.True())
	then.AssertThat(t, list.Hash, is.EqualTo("14864"))
	then.AssertThat(t, list.VlanNum, is.EqualTo("1"))
	then.AssertThat(t, list.Vlans, is.EqualTo([]int{1}))
	then.AssertThat(t, list.Checkboxes[1], is.EqualTo("vlanck0"))
}

func TestFindGs308eVlanListInHtmlDisabled(t *testing.T) {
	list, err := findGs308eVlanListInHtml(strings.NewReader(loadTestFile("GS308E", "8021qCf.htm.html")))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, list.Enabled, is.False())
	then.AssertThat(t, len(list.Vlans), is.EqualTo(0))
}

func TestFindGs308eMembershipInHtml(t *testing.T) {
	membership, err := findGs308eMembershipInHtml(loadTestFile("GS308E", "8021qMembe_vlan1.htm.html"))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, membership.VlanID, is.EqualTo(1))
	then.AssertThat(t, membership.Members, is.EqualTo("11111111"))
	then.AssertThat(t, membership.Hash, is.EqualTo("14864"))
}

func TestFindGs308ePvidsInHtml(t *testing.T) {
	pvids, err := findGs308ePvidsInHtml(loadTestFile("GS308E", "portPVID.htm.html"))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(pvids), is.EqualTo(8))
	then.AssertThat(t, pvids[0], is.EqualTo(1))
	then.AssertThat(t, pvids[7], is.EqualTo(1))
}

func TestBuildGs308eVlanConfig(t *testing.T) {
	config, err := buildGs308eVlanConfig([]int{1, 30}, map[int]string{1: "11111113", 30: "33333321"}, []int{1, 1, 1, 1, 1, 1, 1, 30})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, config.Mode, is.EqualTo(VlanModeAdvanced8021Q))
	then.AssertThat(t, config.Vlans[0], is.EqualTo(Vlan{ID: 1, UntaggedPorts: []int{1, 2, 3, 4, 5, 6, 7}}))
	then.AssertThat(t, config.Vlans[1], is.EqualTo(Vlan{ID: 30, TaggedPorts: []int{7}, UntaggedPorts: []int{8}}))
	then.AssertThat(t, config.Ports[6], is.EqualTo(VlanPort{Index: 7, Pvid: 1, Vlans: []int{1, 30}}))
	then.AssertThat(t, config.Ports[7], is.EqualTo(VlanPort{Index: 8, Pvid: 30, Vlans: []int{30}}))
}

func TestBuildGs308eVlanConfigRejectsWrongPortCount(t *testing.T) {
	_, err := buildGs308eVlanConfig([]int{1}, map[int]string{1: "1111"}, []int{1, 1, 1, 1, 1, 1, 1, 1})

	then.AssertThat(t, err.Error(), is.EqualTo("VLAN 1 lists 4 ports, but the switch has 8"))
}

func TestGs308eMembersRoundTrip(t *testing.T) {
	// ntgrrc's planning uses the GS30xEP digits (1 tagged, 2 untagged); the GS308E swaps them
	then.AssertThat(t, toGs308eMembers("1233"), is.EqualTo("2133"))
	then.AssertThat(t, toGs308eMembers(toGs308eMembers("1233")), is.EqualTo("1233"))
}

func TestCheckGs308eWriteResponse(t *testing.T) {
	then.AssertThat(t, checkGs308eWriteResponse(loadTestFile("GS308E", "8021qCf_enabled.htm.html")), is.Nil())
	then.AssertThat(t, checkGs308eWriteResponse(loadTestFile("GS308E", "redirect_to_login.html")).Error(),
		is.EqualTo("the switch rejected the request (session expired?); please, (re-)login first"))
	then.AssertThat(t, checkGs308eWriteResponse(`<html><input type=hidden name='err_msg' id='err_msg' value='VLAN ID already exists.' disabled></html>`).Error(),
		is.EqualTo("the switch rejected the change: VLAN ID already exists."))
}

func TestPlanVlanSetWithoutNames(t *testing.T) {
	config, _ := buildGs308eVlanConfig([]int{1}, map[int]string{1: "11111111"}, []int{1, 1, 1, 1, 1, 1, 1, 1})

	change, err := planVlanSet(config, 99, nil, []int{3}, nil, nil)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, change.Action, is.EqualTo("add VLAN 99: tagged 3"))
	then.AssertThat(t, toGs308eMembers(change.Members), is.EqualTo("33233333"))
}

func TestFindGs308eApplyDelay(t *testing.T) {
	then.AssertThat(t, findGs308eApplyDelay(loadTestFile("GS308E", "status.cgi_please_wait.html")), is.EqualTo(6*time.Second))
	then.AssertThat(t, checkGs308eWriteResponse(loadTestFile("GS308E", "status.cgi_please_wait.html")), is.Nil())
	then.AssertThat(t, findGs308eApplyDelay(loadTestFile("GS308E", "8021qCf_enabled.htm.html")), is.EqualTo(time.Duration(0)))
}
