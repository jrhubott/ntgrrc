package main

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// VLAN membership digits in the switch's per-port membership string (hiddenMem)
const (
	memberTagged   = '1'
	memberUntagged = '2'
	memberExcluded = '3'
)

const maxVlanNameLength = 14

type VlanSetCommand struct {
	Address  string  `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	VlanID   int     `required:"" help:"the VLAN to create or change (1-4094)" name:"vlan-id"`
	Name     *string `optional:"" help:"the VLAN's name, at most 14 ASCII characters; omitted keeps the current name"`
	Tagged   []int   `optional:"" help:"ports to make tagged members, e.g. --tagged 1,6"`
	Untagged []int   `optional:"" help:"ports to make untagged members"`
	Exclude  []int   `optional:"" help:"ports to remove from the VLAN"`
	DryRun   bool    `optional:"" help:"show what would change without changing the switch"`
}

type VlanDeleteCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	VlanID  int    `required:"" help:"the VLAN to delete" name:"vlan-id"`
	DryRun  bool   `optional:"" help:"show what would change without changing the switch"`
}

type VlanModeCommand struct {
	Address         string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Mode            string `required:"" help:"the VLAN mode to switch to" enum:"disabled,basic-port,advanced-port,basic-8021q,advanced-8021q"`
	EraseVlanConfig bool   `optional:"" help:"allow leaving a mode with VLANs enabled; the switch then erases all VLAN settings" name:"erase-vlan-config"`
	DryRun          bool   `optional:"" help:"show what would change without changing the switch"`
}

var vlanModeFlags = map[string]VlanMode{
	"disabled":       VlanModeDisabled,
	"basic-port":     VlanModeBasicPortBased,
	"advanced-port":  VlanModeAdvancedPortBased,
	"basic-8021q":    VlanModeBasic8021Q,
	"advanced-8021q": VlanModeAdvanced8021Q,
}

type VlanPvidCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Ports   []int  `required:"" help:"ports to change, e.g. --port 2,3" short:"p" name:"port"`
	Pvid    int    `required:"" help:"the VLAN ID untagged traffic arriving on the ports goes to; the ports must be members of it"`
	DryRun  bool   `optional:"" help:"show what would change without changing the switch"`
}

// vlanPageState is what vlan.cgi holds: the VLAN configuration plus the form values a change must send back
type vlanPageState struct {
	Config       VlanConfig
	Hash         string
	VlanNum      string
	VoiceVlanID  int
	VoiceVlanCos string
	// GS308E, GS105PE and GS305E only: VLAN ID -> name of the checkbox that selects it for deleting, and the
	// VLAN configuration page (8021qCf), whose form the add and delete requests are built from
	Gs308eCheckboxes map[int]string
	Gs308eVlanPage   string
}

type vlanChange struct {
	Exists  bool
	Changed bool
	Name    string
	Members string
	Action  string
}

func (cmd *VlanSetCommand) Run(args *GlobalOptions) error {
	state, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	if isClassicPlusUI(args.model) && cmd.Name != nil && *cmd.Name != "" {
		return fmt.Errorf("the %s has no VLAN names; leave out --name", args.model)
	}
	change, err := planVlanSet(state.Config, cmd.VlanID, cmd.Name, cmd.Tagged, cmd.Untagged, cmd.Exclude)
	if err != nil {
		return err
	}
	result := vlanWriteResult{DryRun: cmd.DryRun, Config: state.Config}
	if !change.Changed {
		return result.print(args.OutputFormat)
	}
	result.Changed = true
	result.Actions = append(result.Actions, change.Action)
	if cmd.DryRun {
		return result.print(args.OutputFormat)
	}

	err = sendChange(args, func() error {
		if isClassicPlusUI(args.model) {
			return gs308eSetVlan(args, cmd.Address, state, cmd.VlanID, change)
		}
		return setVlan(args, cmd.Address, state, cmd.VlanID, change)
	}, func() (bool, error) {
		state, err = requestVlanPageState(args, cmd.Address)
		if err != nil {
			return false, err
		}
		change, err = planVlanSet(state.Config, cmd.VlanID, cmd.Name, cmd.Tagged, cmd.Untagged, cmd.Exclude)
		return change.Changed, err
	})
	if err != nil {
		return err
	}

	after, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	if !vlanHasMembers(after.Config, cmd.VlanID, change.Name, change.Members) {
		return fmt.Errorf("the switch accepted the change, but VLAN %d doesn't show it; check the switch", cmd.VlanID)
	}
	result.Config = after.Config
	return result.print(args.OutputFormat)
}

func setVlan(args *GlobalOptions, host string, state vlanPageState, vlanID int, change vlanChange) error {
	action := "Add"
	if change.Exists {
		action = "Apply"
	}
	voiceVlan := "0"
	if state.VoiceVlanID == vlanID {
		voiceVlan = "1" // the switch's UI keeps the voice VLAN flag when editing the voice VLAN
	}
	return postVlanForm(args, host, "8021qAdvanced.cgi", []formField{
		{"hash", state.Hash},
		{"ACTION", action},
		{"VLAN_ID", strconv.Itoa(vlanID)},
		{"vlanNum", state.VlanNum},
		{"VLAN_NAME", change.Name},
		{"hiddenMem", change.Members},
		{"voiceVLANID", voiceVlan},
		{"voiceVlanCos", state.VoiceVlanCos},
	})
}

// gs308eSetVlan adds the VLAN if needed, then sets its membership; the GS308E has separate pages for the two
func gs308eSetVlan(args *GlobalOptions, host string, state vlanPageState, vlanID int, change vlanChange) error {
	if !change.Exists {
		err := gs308eAddVlan(args, host, state, vlanID)
		if err != nil {
			return err
		}
	}
	return gs308eSetMembers(args, host, state, vlanID, change.Members)
}

func (cmd *VlanDeleteCommand) Run(args *GlobalOptions) error {
	state, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	action, changed, err := planVlanDelete(state.Config, cmd.VlanID)
	if err != nil {
		return err
	}
	result := vlanWriteResult{DryRun: cmd.DryRun, Config: state.Config}
	if !changed {
		return result.print(args.OutputFormat)
	}
	result.Changed = true
	result.Actions = append(result.Actions, action)
	if cmd.DryRun {
		return result.print(args.OutputFormat)
	}

	err = sendChange(args, func() error {
		if isClassicPlusUI(args.model) {
			return gs308eDeleteVlan(args, cmd.Address, state, cmd.VlanID)
		}
		return postVlanForm(args, cmd.Address, "8021qAdvanced.cgi", []formField{
			{"hash", state.Hash},
			{"ACTION", "Delete"},
			{"VLAN_ID", strconv.Itoa(cmd.VlanID)},
		})
	}, func() (bool, error) {
		state, err = requestVlanPageState(args, cmd.Address)
		if err != nil {
			return false, err
		}
		_, changed, err := planVlanDelete(state.Config, cmd.VlanID)
		return changed, err
	})
	if err != nil {
		return err
	}

	after, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	if findVlan(after.Config, cmd.VlanID) != nil {
		return fmt.Errorf("the switch accepted the request, but VLAN %d still exists; check the switch", cmd.VlanID)
	}
	result.Config = after.Config
	return result.print(args.OutputFormat)
}

func (cmd *VlanPvidCommand) Run(args *GlobalOptions) error {
	state, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	actions, ports, err := planPvid(state.Config, cmd.Ports, cmd.Pvid)
	if err != nil {
		return err
	}
	result := vlanWriteResult{DryRun: cmd.DryRun, Config: state.Config, Changed: len(ports) > 0, Actions: actions}
	if !result.Changed || cmd.DryRun {
		return result.print(args.OutputFormat)
	}

	portsLeft := ports
	err = sendChange(args, func() error {
		if isClassicPlusUI(args.model) {
			return gs308eSetPvid(args, cmd.Address, state, portsLeft, cmd.Pvid)
		}
		return setPvid(args, cmd.Address, state, portsLeft, cmd.Pvid)
	}, func() (bool, error) {
		state, err = requestVlanPageState(args, cmd.Address)
		if err != nil {
			return false, err
		}
		_, portsLeft, err = planPvid(state.Config, cmd.Ports, cmd.Pvid)
		return len(portsLeft) > 0, err
	})
	if err != nil {
		return err
	}

	after, err := requestVlanPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	for _, port := range ports {
		if p := findVlanPort(after.Config, port); p == nil || p.Pvid != cmd.Pvid {
			return fmt.Errorf("the switch accepted the change, but port %d doesn't show PVID %d; check the switch", port, cmd.Pvid)
		}
	}
	result.Config = after.Config
	return result.print(args.OutputFormat)
}

// setPvid sets the PVID one port per request, as the GS30xEP's UI does
func setPvid(args *GlobalOptions, host string, state vlanPageState, ports []int, pvid int) error {
	for _, port := range ports {
		err := postVlanForm(args, host, "portPVID.cgi", []formField{
			{"hash", state.Hash},
			{"PORT", strconv.Itoa(port)},
			{"PVID", strconv.Itoa(pvid)},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (cmd *VlanModeCommand) Run(args *GlobalOptions) error {
	target := vlanModeFlags[cmd.Mode]
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	state, err := requestVlanModePage(args, cmd.Address)
	if err != nil {
		return err
	}
	action, changed, err := planVlanMode(state.Config.Mode, target, cmd.EraseVlanConfig)
	if err != nil {
		return err
	}
	result := vlanWriteResult{DryRun: cmd.DryRun, Config: state.Config, Changed: changed}
	if changed {
		result.Actions = append(result.Actions, action)
	}
	if !changed || cmd.DryRun {
		return result.print(args.OutputFormat)
	}

	if isClassicPlusUI(args.model) {
		err = setGs308eVlanMode(args, cmd.Address, state.Config.Mode, target)
	} else {
		err = postVlanForm(args, cmd.Address, "vlanMod.cgi", []formField{
			{"hash", state.Hash},
			{"VLAN_MOD", strconv.Itoa(int(target))},
		})
	}
	if err != nil {
		return err
	}

	after, err := requestVlanModePage(args, cmd.Address)
	if err != nil {
		return err
	}
	if after.Config.Mode != target {
		return fmt.Errorf("the switch accepted the change, but is in '%s' mode instead of '%s'; check the switch", after.Config.Mode, target)
	}
	result.Config = after.Config
	return result.print(args.OutputFormat)
}

// requestVlanModePage reads vlan.cgi for a mode change, which needs only the mode and form values; the VLAN list
// is left empty in modes whose VLANs ntgrrc can't read yet
func requestVlanModePage(args *GlobalOptions, host string) (vlanPageState, error) {
	state, err := requestVlanPage(args, host)
	var unsupportedMode unsupportedVlanModeError
	if errors.As(err, &unsupportedMode) {
		return state, nil
	}
	return state, err
}

// planVlanMode checks a mode change; the switch erases all VLAN settings when the mode changes, so leaving
// a mode with VLANs enabled needs eraseAllowed
func planVlanMode(current VlanMode, target VlanMode, eraseAllowed bool) (action string, changed bool, err error) {
	if current == target {
		return "", false, nil
	}
	action = fmt.Sprintf("change VLAN mode from '%s' to '%s'", current, target)
	if current == VlanModeDisabled {
		return action, true, nil
	}
	if !eraseAllowed {
		return "", false, fmt.Errorf("changing the VLAN mode from '%s' to '%s' erases all VLAN settings; pass --erase-vlan-config to do it anyway", current, target)
	}
	return action + ", erasing all VLAN settings", true, nil
}

// requestVlanPageState reads the VLAN configuration and requires Advanced 802.1Q mode, which VLAN changes need
func requestVlanPageState(args *GlobalOptions, host string) (vlanPageState, error) {
	state, err := requestVlanPage(args, host)
	if err != nil {
		return state, err
	}
	if state.Config.Mode != VlanModeAdvanced8021Q {
		return state, fmt.Errorf("VLAN changes need the switch in 'Advanced 802.1Q' mode, but it is in '%s' mode", state.Config.Mode)
	}
	return state, nil
}

func requestVlanPage(args *GlobalOptions, host string) (vlanPageState, error) {
	err := ensureModelIs30x(args, host)
	if err != nil {
		return vlanPageState{}, err
	}
	if isClassicPlusUI(args.model) {
		return requestGs308eVlanPageState(args, host)
	}
	page, err := requestPage(args, host, fmt.Sprintf("http://%s/vlan.cgi", host))
	if err != nil {
		return vlanPageState{}, err
	}
	if checkIsLoginRequired(page) {
		return vlanPageState{}, errors.New("no content. please, (re-)login first")
	}
	return findVlanPageStateInHtml(page)
}

// findVlanPageStateInHtml reads vlan.cgi; in a mode whose VLAN list can't be read it still returns the mode and
// form values, together with an unsupportedVlanModeError
func findVlanPageStateInHtml(html string) (vlanPageState, error) {
	var state vlanPageState
	config, configErr := findVlanConfigInHtml(strings.NewReader(html))
	var unsupportedMode unsupportedVlanModeError
	if configErr != nil && !errors.As(configErr, &unsupportedMode) {
		return state, configErr
	}
	state.Config = config

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return state, err
	}
	var exists bool
	state.Hash, exists = doc.Find("#hash").First().Attr("value")
	if !exists {
		return state, errors.New("hash not found in vlan.cgi response. An element with id=hash is expected")
	}
	state.VlanNum, _ = doc.Find("#vlanNum").First().Attr("value")
	voiceVlanID, _ := doc.Find("#voVid").First().Attr("value")
	state.VoiceVlanID, _ = strconv.Atoi(voiceVlanID)
	state.VoiceVlanCos = strings.TrimSpace(doc.Find("#cos").First().Text())
	return state, configErr
}

// planVlanSet works out the membership the VLAN should get: listed ports change, all others keep their current
// membership (or are excluded, for a new VLAN)
func planVlanSet(config VlanConfig, vlanID int, name *string, tagged []int, untagged []int, exclude []int) (vlanChange, error) {
	var change vlanChange
	if vlanID < 1 || vlanID > 4094 {
		return change, errors.New("VLAN ID must be between 1 and 4094")
	}
	if name != nil {
		err := validateVlanName(*name)
		if err != nil {
			return change, err
		}
	}
	portCount := len(config.Ports)
	err := validatePortLists(portCount, tagged, untagged, exclude)
	if err != nil {
		return change, err
	}

	current := findVlan(config, vlanID)
	change.Exists = current != nil
	var currentVlan Vlan // a new VLAN starts with no members
	if current != nil {
		currentVlan = *current
		change.Name = current.Name
	}
	currentMembers := vlanMembers(currentVlan, portCount)
	members := []rune(currentMembers)
	if name != nil {
		change.Name = *name
	}
	for _, port := range tagged {
		members[port-1] = memberTagged
	}
	for _, port := range untagged {
		members[port-1] = memberUntagged
	}
	for _, port := range exclude {
		members[port-1] = memberExcluded
	}
	change.Members = string(members)

	if change.Members == vlanMembers(Vlan{}, portCount) {
		return change, fmt.Errorf("VLAN %d would have no member ports", vlanID)
	}
	for _, port := range config.Ports {
		if port.Pvid == vlanID && members[port.Index-1] == memberExcluded {
			return change, fmt.Errorf("port %d has PVID %d; change its PVID before removing it from VLAN %d", port.Index, vlanID, vlanID)
		}
	}

	newTagged, newUntagged := parseVlanMembers(change.Members)
	description := describeMembers(newTagged, newUntagged)
	if current == nil {
		change.Changed = true
		change.Action = fmt.Sprintf("add %s: %s", vlanLabel(vlanID, change.Name), description)
		return change, nil
	}

	nameChanged := change.Name != current.Name
	membersChanged := change.Members != currentMembers
	change.Changed = nameChanged || membersChanged
	if change.Changed {
		was := "(was"
		if nameChanged {
			was += fmt.Sprintf(" '%s'", current.Name)
		}
		if membersChanged {
			was += ": " + describeMembers(current.TaggedPorts, current.UntaggedPorts)
		}
		change.Action = fmt.Sprintf("change %s: %s %s)", vlanLabel(vlanID, change.Name), description, was)
	}
	return change, nil
}

func planVlanDelete(config VlanConfig, vlanID int) (action string, changed bool, err error) {
	if vlanID == 1 {
		return "", false, errors.New("VLAN 1 can't be deleted")
	}
	vlan := findVlan(config, vlanID)
	if vlan == nil {
		return "", false, nil
	}
	for _, port := range config.Ports {
		if port.Pvid == vlanID {
			return "", false, fmt.Errorf("port %d has PVID %d; change its PVID before deleting VLAN %d", port.Index, vlanID, vlanID)
		}
	}
	return "delete " + vlanLabel(vlanID, vlan.Name), true, nil
}

func planPvid(config VlanConfig, ports []int, pvid int) (actions []string, changedPorts []int, err error) {
	if findVlan(config, pvid) == nil {
		return nil, nil, fmt.Errorf("VLAN %d doesn't exist", pvid)
	}
	err = validatePortLists(len(config.Ports), ports)
	if err != nil {
		return nil, nil, err
	}
	for _, index := range ports {
		port := findVlanPort(config, index)
		if !slices.Contains(port.Vlans, pvid) {
			return nil, nil, fmt.Errorf("port %d is not a member of VLAN %d; add it to the VLAN first", index, pvid)
		}
		if port.Pvid != pvid {
			actions = append(actions, fmt.Sprintf("set port %d PVID to %d (was %d)", index, pvid, port.Pvid))
			changedPorts = append(changedPorts, index)
		}
	}
	return actions, changedPorts, nil
}

// vlanLabel names a VLAN in messages, e.g. "VLAN 30 'WAN_BACKUP'", or "VLAN 30" when it has no name
func vlanLabel(vlanID int, name string) string {
	if name == "" {
		return fmt.Sprintf("VLAN %d", vlanID)
	}
	return fmt.Sprintf("VLAN %d '%s'", vlanID, name)
}

func validateVlanName(name string) error {
	if len(name) > maxVlanNameLength {
		return fmt.Errorf("VLAN name must be at most %d characters", maxVlanNameLength)
	}
	for _, c := range name {
		if c < 0x20 || c > 0x7e {
			return errors.New("VLAN name must be printable ASCII")
		}
	}
	return nil
}

func validatePortLists(portCount int, lists ...[]int) error {
	seen := map[int]bool{}
	for _, list := range lists {
		for _, port := range list {
			if port < 1 || port > portCount {
				return fmt.Errorf("port %d doesn't exist; the switch has ports 1-%d", port, portCount)
			}
			if seen[port] {
				return fmt.Errorf("port %d is listed more than once", port)
			}
			seen[port] = true
		}
	}
	return nil
}

func findVlan(config VlanConfig, vlanID int) *Vlan {
	for i := range config.Vlans {
		if config.Vlans[i].ID == vlanID {
			return &config.Vlans[i]
		}
	}
	return nil
}

func findVlanPort(config VlanConfig, index int) *VlanPort {
	for i := range config.Ports {
		if config.Ports[i].Index == index {
			return &config.Ports[i]
		}
	}
	return nil
}

// vlanMembers rebuilds the switch's per-port membership string for a VLAN
func vlanMembers(vlan Vlan, portCount int) string {
	members := []rune(strings.Repeat(string(memberExcluded), portCount))
	for _, port := range vlan.TaggedPorts {
		members[port-1] = memberTagged
	}
	for _, port := range vlan.UntaggedPorts {
		members[port-1] = memberUntagged
	}
	return string(members)
}

func vlanHasMembers(config VlanConfig, vlanID int, name string, members string) bool {
	vlan := findVlan(config, vlanID)
	return vlan != nil && vlan.Name == name && vlanMembers(*vlan, len(config.Ports)) == members
}

func describeMembers(tagged []int, untagged []int) string {
	var parts []string
	if len(tagged) > 0 {
		parts = append(parts, "tagged "+joinInts(tagged, " "))
	}
	if len(untagged) > 0 {
		parts = append(parts, "untagged "+joinInts(untagged, " "))
	}
	if len(parts) == 0 {
		return "no ports"
	}
	return strings.Join(parts, ", ")
}

type formField struct {
	name  string
	value string
}

// encodeForm encodes fields in the given order like the switch's UI does (encodeURIComponent: spaces as %20)
func encodeForm(fields []formField) string {
	parts := make([]string, len(fields))
	for i, field := range fields {
		parts[i] = field.name + "=" + strings.ReplaceAll(url.QueryEscape(field.value), "+", "%20")
	}
	return strings.Join(parts, "&")
}

func postVlanForm(args *GlobalOptions, host string, page string, fields []formField) error {
	response, err := postPage(args, host, fmt.Sprintf("http://%s/%s", host, page), encodeForm(fields))
	if err != nil {
		return err
	}
	return checkVlanWriteResponse(response)
}

// checkVlanWriteResponse interprets the switch's answer: the updated page section on success,
// "CHECK HASH FAILED" for an expired session, otherwise an error message
func checkVlanWriteResponse(response string) error {
	response = strings.TrimSpace(response)
	if strings.HasPrefix(response, "<div") {
		return nil
	}
	if response == "CHECK HASH FAILED" {
		return errors.New("the switch rejected the request (session expired?); please, (re-)login first")
	}
	if len(response) > 200 {
		response = response[:200] + "..."
	}
	return fmt.Errorf("the switch rejected the change: %s", response)
}

type vlanWriteResult struct {
	Changed bool
	DryRun  bool
	Actions []string
	Config  VlanConfig
}

func (result vlanWriteResult) print(format OutputFormat) error {
	switch format {
	case MarkdownFormat:
		switch {
		case !result.Changed:
			fmt.Println("No changes needed.")
		case result.DryRun:
			fmt.Println("Dry run, would change:")
		default:
			fmt.Println("Changed:")
		}
		for _, action := range result.Actions {
			fmt.Println("- " + action)
		}
		fmt.Println()
		printVlanConfigMarkdown(result.Config)
		return nil
	case JsonFormat:
		actions := append([]string{}, result.Actions...)
		return printJson(struct {
			Changed bool     `json:"changed"`
			DryRun  bool     `json:"dry_run"`
			Actions []string `json:"actions"`
			vlanConfigJson
		}{result.Changed, result.DryRun, actions, newVlanConfigJson(result.Config)})
	}
	return fmt.Errorf("unsupported output format '%s'", format)
}
