package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// The GS308E's older web UI spreads Advanced 802.1Q VLANs over three pages: 8021qCf.htm lists the VLAN IDs,
// 8021qMembe.htm shows the membership of one VLAN at a time and portPVID.htm the PVIDs. It has no VLAN or
// port names, and its membership digits are 1 = untagged, 2 = tagged, 3 = not a member.

// gs308eVlanList is what 8021qCf.htm holds
type gs308eVlanList struct {
	Enabled    bool
	Hash       string
	Vlans      []int
	Checkboxes map[int]string // VLAN ID -> name of the checkbox that selects it for deleting
}

// gs308eMembership is what 8021qMembe.htm holds: the membership of the VLAN it shows. The GS308E's page also
// names that VLAN in a hidden input (VLAN_ID_HD); the GS305E's only in its VLAN drop-down.
type gs308eMembership struct {
	Hash            string
	VlanID          int
	Members         string
	HasHiddenVlanID bool
}

// form is what 8021qMembe's form sends with the VLAN drop-down at vlanID and the given membership
func (shown gs308eMembership) form(vlanID int, members string) []formField {
	fields := []formField{{"VLAN_ID", strconv.Itoa(vlanID)}}
	if shown.HasHiddenVlanID {
		fields = append(fields, formField{"VLAN_ID_HD", strconv.Itoa(shown.VlanID)})
	}
	return append(fields, formField{"hash", shown.Hash}, formField{"hiddenMem", members})
}

// requestGs308eVlanPageState reads the GS308E's VLAN pages. In a mode other than disabled or Advanced 802.1Q it
// returns just the mode, with an unsupportedVlanModeError.
func requestGs308eVlanPageState(args *GlobalOptions, host string) (vlanPageState, error) {
	var state vlanPageState
	vlanPage, err := requestGs308ePage(args, host, "8021qCf.htm")
	if err != nil {
		return state, err
	}
	list, err := findGs308eVlanListInHtml(strings.NewReader(vlanPage))
	if err != nil {
		return state, fmt.Errorf("8021qCf.htm: %w", err)
	}
	if !list.Enabled {
		state.Config.Mode, err = requestGs308eVlanMode(args, host)
		if err != nil {
			return state, err
		}
		if state.Config.Mode != VlanModeDisabled {
			return state, unsupportedVlanModeError{state.Config.Mode}
		}
		return state, nil
	}

	members, err := requestGs308eMemberships(args, host, list.Vlans)
	if err != nil {
		return state, err
	}
	page, err := requestGs308ePage(args, host, "portPVID.htm")
	if err != nil {
		return state, err
	}
	pvids, err := findGs308ePvidsInHtml(page)
	if err != nil {
		return state, fmt.Errorf("portPVID.htm: %w", err)
	}
	state.Config, err = buildGs308eVlanConfig(list.Vlans, members, pvids)
	state.Hash = list.Hash
	state.Gs308eCheckboxes = list.Checkboxes
	state.Gs308eVlanPage = vlanPage
	return state, err
}

// requestGs308eVlanMode checks the status page of each mode other than Advanced 802.1Q
func requestGs308eVlanMode(args *GlobalOptions, host string) (VlanMode, error) {
	for _, modePage := range gs308eVlanModePages {
		page, err := requestGs308ePage(args, host, modePage.page)
		if err != nil {
			return VlanModeDisabled, err
		}
		enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(page))
		if err != nil {
			return VlanModeDisabled, fmt.Errorf("%s: %w", modePage.page, err)
		}
		if enabled {
			return modePage.mode, nil
		}
	}
	return VlanModeDisabled, nil
}

// requestGs308eMemberships reads each VLAN's membership. 8021qMembe.htm shows one VLAN; the others are shown by
// sending its form with another VLAN picked, as the switch's UI does when the VLAN drop-down changes. That form
// also carries the shown VLAN's membership, which is sent back unchanged.
func requestGs308eMemberships(args *GlobalOptions, host string, vlans []int) (map[int]string, error) {
	page, err := requestGs308ePage(args, host, "8021qMembe.htm")
	if err != nil {
		return nil, err
	}
	shown, err := findGs308eMembershipInHtml(page)
	if err != nil {
		return nil, fmt.Errorf("8021qMembe.htm: %w", err)
	}
	members := map[int]string{shown.VlanID: shown.Members}
	for _, vlanID := range vlans {
		if _, known := members[vlanID]; known {
			continue
		}
		shown, err = showGs308eMembership(args, host, shown, vlanID)
		if err != nil {
			return nil, err
		}
		members[vlanID] = shown.Members
	}
	return members, nil
}

// showGs308eMembership makes 8021qMembe show a VLAN, as picking it in the page's VLAN drop-down does.
//
// The same form also saves the membership of the VLAN already shown, and the GS305E's doesn't say which VLAN that is. So
// after a dropped connection the form can't just be sent again: if the switch did show the VLAN, it would now save the
// previous VLAN's membership to it. Reading the page first makes the switch show its first VLAN again.
func showGs308eMembership(args *GlobalOptions, host string, shown gs308eMembership, vlanID int) (gs308eMembership, error) {
	result := shown
	err := sendChange(args, func() (err error) {
		result, err = postGs308eShownVlan(args, host, shown, vlanID)
		return err
	}, func() (bool, error) {
		page, err := requestGs308ePage(args, host, "8021qMembe.htm")
		if err != nil {
			return false, err
		}
		shown, err = findGs308eMembershipInHtml(page)
		if err != nil {
			return false, fmt.Errorf("8021qMembe.htm: %w", err)
		}
		result = shown
		return shown.VlanID != vlanID, nil
	})
	return result, err
}

func postGs308eShownVlan(args *GlobalOptions, host string, shown gs308eMembership, vlanID int) (gs308eMembership, error) {
	page, err := postPage(args, host, fmt.Sprintf("http://%s/8021qMembe.cgi", host), encodeForm(shown.form(vlanID, shown.Members)))
	if err != nil {
		return shown, err
	}
	if checkIsLoginRequired(page) {
		return shown, errors.New("no content. please, (re-)login first")
	}
	shown, err = findGs308eMembershipInHtml(page)
	if err != nil {
		return shown, fmt.Errorf("8021qMembe.cgi: %w", err)
	}
	if shown.VlanID != vlanID {
		return shown, fmt.Errorf("asked the switch for the membership of VLAN %d, but it showed VLAN %d", vlanID, shown.VlanID)
	}
	return shown, nil
}

// requestGs308ePage reads a page of the older "Plus" web UI, named as on the GS308E
func requestGs308ePage(args *GlobalOptions, host string, page string) (string, error) {
	model, _, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return "", err
	}
	body, err := requestPage(args, host, fmt.Sprintf("http://%s/%s", host, classicPlusPage(model, page)))
	if err != nil {
		return "", err
	}
	if checkIsLoginRequired(body) {
		return "", errors.New("no content. please, (re-)login first")
	}
	return body, nil
}

// classicPlusPage names a GS308E page for the model: the GS105PE and GS305E serve the same pages as .cgi, three of
// them renamed
func classicPlusPage(model NetgearModel, gs308ePage string) string {
	if !isClassicCgiUI(model) {
		return gs308ePage
	}
	switch gs308ePage {
	case "portBsdBsc.htm":
		return "portBasedBasic.cgi"
	case "portBsdAdv.htm":
		return "portBasedAdvanced.cgi"
	case "portStats.htm":
		return "portStatistics.cgi"
	}
	return strings.TrimSuffix(gs308ePage, ".htm") + ".cgi"
}

func findGs308eVlanListInHtml(reader io.Reader) (gs308eVlanList, error) {
	list := gs308eVlanList{Checkboxes: map[int]string{}}
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return list, err
	}
	status, exists := doc.Find("input[name='status'][checked]").First().Attr("value")
	if !exists {
		return list, errors.New("VLAN status not found. A checked radio button named 'status' is expected")
	}
	list.Enabled = status == "Enable"
	list.Hash, _ = doc.Find("#hash").First().Attr("value")

	doc.Find("tr.vlanID input[type='checkbox']").EachWithBreak(func(i int, checkbox *goquery.Selection) bool {
		name, _ := checkbox.Attr("name")
		value, _ := checkbox.Attr("value")
		var vlanID int
		vlanID, err = strconv.Atoi(value)
		if err != nil {
			err = fmt.Errorf("VLAN ID '%s' is not a number", value)
			return false
		}
		list.Vlans = append(list.Vlans, vlanID)
		list.Checkboxes[vlanID] = name
		return true
	})
	if list.Enabled && list.Hash == "" {
		return list, errors.New("hash not found. An element with id=hash is expected")
	}
	return list, err
}

func findGs308eMembershipInHtml(html string) (gs308eMembership, error) {
	var membership gs308eMembership
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return membership, err
	}
	vlanID, exists := doc.Find("input[name='VLAN_ID_HD']").First().Attr("value")
	membership.HasHiddenVlanID = exists
	if !exists {
		dropDown := doc.Find("select[name='VLAN_ID']").First()
		if dropDown.Find("option").Length() == 0 {
			return membership, errors.New("shown VLAN not found. An input named VLAN_ID_HD or a VLAN_ID drop-down is expected")
		}
		vlanID = selectedOption(dropDown)
	}
	membership.VlanID, err = strconv.Atoi(vlanID)
	if err != nil {
		return membership, fmt.Errorf("VLAN ID '%s' is not a number", vlanID)
	}
	membership.Members, exists = doc.Find("#hiddenMem").First().Attr("value")
	if !exists {
		return membership, errors.New("membership not found. An element with id=hiddenMem is expected")
	}
	membership.Hash, _ = doc.Find("#hash").First().Attr("value")
	return membership, nil
}

// findGs308ePvidsInHtml returns the PVID of each port, in port order
func findGs308ePvidsInHtml(html string) ([]int, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	var pvids []int
	doc.Find("tr.portID").EachWithBreak(func(i int, row *goquery.Selection) bool {
		cells := row.Find("td")
		port, portErr := strconv.Atoi(strings.TrimSpace(cells.Eq(1).Text()))
		pvid, pvidErr := strconv.Atoi(strings.TrimSpace(cells.Eq(2).Text()))
		if portErr != nil || pvidErr != nil || port != i+1 {
			err = fmt.Errorf("can't read row %d of the PVID table", i+1)
			return false
		}
		pvids = append(pvids, pvid)
		return true
	})
	if err == nil && len(pvids) == 0 {
		err = errors.New("no ports found in the PVID table")
	}
	return pvids, err
}

// buildGs308eVlanConfig combines the VLAN list, each VLAN's membership (GS308E digits) and the ports' PVIDs
func buildGs308eVlanConfig(vlanIDs []int, members map[int]string, pvids []int) (VlanConfig, error) {
	config := VlanConfig{Mode: VlanModeAdvanced8021Q}
	for i, pvid := range pvids {
		config.Ports = append(config.Ports, VlanPort{Index: i + 1, Pvid: pvid})
	}
	for _, vlanID := range vlanIDs {
		vlanMembers := members[vlanID]
		if len(vlanMembers) != len(pvids) {
			return config, fmt.Errorf("VLAN %d lists %d ports, but the switch has %d", vlanID, len(vlanMembers), len(pvids))
		}
		tagged, untagged := parseVlanMembers(toGs308eMembers(vlanMembers))
		config.Vlans = append(config.Vlans, Vlan{ID: vlanID, TaggedPorts: tagged, UntaggedPorts: untagged})
		for i, digit := range vlanMembers {
			if digit != memberExcluded {
				config.Ports[i].Vlans = append(config.Ports[i].Vlans, vlanID)
			}
		}
	}
	return config, nil
}

// toGs308eMembers converts between the GS30xEP membership digits ntgrrc plans with and the GS308E's, which swap
// tagged and untagged; converting twice gives back the original
func toGs308eMembers(members string) string {
	return strings.Map(func(digit rune) rune {
		switch digit {
		case memberTagged:
			return memberUntagged
		case memberUntagged:
			return memberTagged
		}
		return digit
	}, members)
}

func postGs308eForm(args *GlobalOptions, host string, page string, fields []formField) error {
	response, err := postPage(args, host, fmt.Sprintf("http://%s/%s", host, page), encodeForm(fields))
	if err != nil {
		return err
	}
	err = checkGs308eWriteResponse(response)
	if err != nil {
		return err
	}
	// some changes (port speed) are applied in the background: the switch answers "Please wait..." with a page that
	// reloads after a delay, and the change isn't visible before then
	if delay := findGs308eApplyDelay(response); delay > 0 {
		if args.Verbose {
			fmt.Fprintf(os.Stderr, "the switch is applying the change; waiting %s\n", delay)
		}
		time.Sleep(delay)
	}
	return nil
}

var gs308eApplyDelayPattern = regexp.MustCompile(`setTimeout\("resetPage\(\)",\s*(\d+)\)`)

// findGs308eApplyDelay returns how long the switch's "Please wait..." page waits before reloading, or 0
func findGs308eApplyDelay(response string) time.Duration {
	match := gs308eApplyDelayPattern.FindStringSubmatch(response)
	if match == nil {
		return 0
	}
	milliseconds, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return time.Duration(milliseconds) * time.Millisecond
}

// checkGs308eWriteResponse interprets the page the switch answers a form with: a login redirect for an expired
// session, an error in its err_msg field, otherwise success
func checkGs308eWriteResponse(response string) error {
	if checkIsLoginRequired(response) {
		return errors.New("the switch rejected the request (session expired?); please, (re-)login first")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(response))
	if err != nil {
		return err
	}
	message, _ := doc.Find("#err_msg").First().Attr("value")
	if message = strings.TrimSpace(message); message != "" {
		return fmt.Errorf("the switch rejected the change: %s", message)
	}
	return nil
}

func gs308eAddVlan(args *GlobalOptions, host string, state vlanPageState, vlanID int) error {
	return postGs308eVlanPageForm(args, host, state, map[string]string{"ADD_VLANID": strconv.Itoa(vlanID), "ACTION": "Add"})
}

// gs308eSetMembers sets a VLAN's membership on 8021qMembe. The GS308E's form names the VLAN in a hidden input, so
// any VLAN can be set directly; on the GS305E the switch's UI first shows the VLAN by picking it in the drop-down.
func gs308eSetMembers(args *GlobalOptions, host string, state vlanPageState, vlanID int, members string) error {
	page, err := requestGs308ePage(args, host, "8021qMembe.htm")
	if err != nil {
		return err
	}
	shown, err := findGs308eMembershipInHtml(page)
	if err != nil {
		return fmt.Errorf("8021qMembe.htm: %w", err)
	}
	if shown.HasHiddenVlanID {
		shown.VlanID = vlanID
	} else if shown.VlanID != vlanID {
		shown, err = showGs308eMembership(args, host, shown, vlanID)
		if err != nil {
			return err
		}
	}
	return postGs308eForm(args, host, "8021qMembe.cgi", shown.form(vlanID, toGs308eMembers(members)))
}

func gs308eDeleteVlan(args *GlobalOptions, host string, state vlanPageState, vlanID int) error {
	checkbox, exists := state.Gs308eCheckboxes[vlanID]
	if !exists {
		return fmt.Errorf("VLAN %d not found in the switch's VLAN list", vlanID)
	}
	return postGs308eVlanPageForm(args, host, state, map[string]string{"ADD_VLANID": "", "ACTION": "Delete"}, checkbox)
}

// postGs308eVlanPageForm sends 8021qCf's form with the given values and checked checkboxes. The GS308E's page
// enables its (disabled) mode radio buttons on load, so the browser also sends the checked one.
func postGs308eVlanPageForm(args *GlobalOptions, host string, state vlanPageState, set map[string]string, check ...string) error {
	set["status"] = "Enable"
	fields, err := browserForm(state.Gs308eVlanPage, set, check...)
	if err != nil {
		return fmt.Errorf("8021qCf: %w", err)
	}
	return postGs308eForm(args, host, "8021qCf.cgi", fields)
}

// gs308eVlanModePage names the GS308E status page of a VLAN mode; each has an Enable/Disable radio button
func gs308eVlanModePage(mode VlanMode) string {
	if mode == VlanModeAdvanced8021Q {
		return "8021qCf.htm"
	}
	for _, modePage := range gs308eVlanModePages {
		if modePage.mode == mode {
			return modePage.page
		}
	}
	return ""
}

// setGs308eVlanMode leaves the current mode and turns the target one on, each with its page's radio button: the
// switch's UI sends the page's form when a button is clicked (and the warning that VLAN settings are erased is
// confirmed)
func setGs308eVlanMode(args *GlobalOptions, host string, current VlanMode, target VlanMode) error {
	if current != VlanModeDisabled {
		err := setGs308eVlanModeStatus(args, host, current, "Disable")
		if err != nil {
			return err
		}
	}
	if target != VlanModeDisabled {
		return setGs308eVlanModeStatus(args, host, target, "Enable")
	}
	return nil
}

func setGs308eVlanModeStatus(args *GlobalOptions, host string, mode VlanMode, status string) error {
	page, err := requestGs308ePage(args, host, gs308eVlanModePage(mode))
	if err != nil {
		return err
	}
	action, err := formAction(page)
	if err != nil {
		return fmt.Errorf("'%s' mode page: %w", mode, err)
	}
	fields, err := browserForm(page, map[string]string{"status": status})
	if err != nil {
		return fmt.Errorf("'%s' mode page: %w", mode, err)
	}
	return postGs308eForm(args, host, action, fields)
}

// gs308eSetPvid sets the PVID of several ports at once, as the switch's UI does for the checked rows
func gs308eSetPvid(args *GlobalOptions, host string, state vlanPageState, ports []int, pvid int) error {
	fields := []formField{{"pvid", strconv.Itoa(pvid)}}
	for _, port := range ports {
		fields = append(fields, formField{fmt.Sprintf("port%d", port), "checked"})
	}
	fields = append(fields, formField{"hash", state.Hash})
	return postGs308eForm(args, host, "portPVID.cgi", fields)
}
