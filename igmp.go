package main

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type IgmpCommand struct {
	IgmpSettingsCommand IgmpSettingsCommand `cmd:"" name:"settings" help:"show the IGMP snooping settings" default:"1"`
	IgmpSetCommand      IgmpSetCommand      `cmd:"" name:"set" help:"change the IGMP snooping settings"`
}

type IgmpSettings struct {
	Snooping              bool
	VlanID                string // empty when the switch doesn't offer a VLAN for IGMP snooping
	BlockUnknownMulticast bool
	ValidateIgmpv3Header  bool
	RouterPort            string // "none", a port number or "any"
}

// igmpPageState is what multicast.cgi shows, plus what's needed to change it
type igmpPageState struct {
	Settings    IgmpSettings
	Hash        string
	RouterPorts map[string]string // router port name -> form value
	Classic     bool              // the GS308E's, GS105PE's and GS305E's older web UI, with a plain form posted to igmp.cgi
}

// hasRouterPort is false for the GS308E, whose IGMP page has no static router port
func (state igmpPageState) hasRouterPort() bool {
	return len(state.RouterPorts) > 0
}

type IgmpSettingsCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

func (cmd *IgmpSettingsCommand) Run(args *GlobalOptions) error {
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	state, err := requestIgmpPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	header, content := igmpSettingsTable(state.Settings)
	printTable(args.OutputFormat, "igmp_settings", header, content)
	return nil
}

type IgmpSetCommand struct {
	Address               string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Snooping              string `optional:"" help:"turn IGMP snooping on or off [on, off]"`
	Vlan                  int    `optional:"" help:"the VLAN to snoop (1-4094); only when snooping is on and the switch offers a VLAN"`
	BlockUnknownMulticast string `optional:"" help:"block unknown multicast addresses [on, off]"`
	ValidateIgmpv3Header  string `optional:"" name:"validate-igmpv3-header" help:"validate the IP header of IGMPv3 packets [on, off]"`
	RouterPort            string `optional:"" help:"the static router port: a port number, 'any' or 'none'"`
	DryRun                bool   `optional:"" help:"show what would change without changing the switch"`
}

func (cmd *IgmpSetCommand) Run(args *GlobalOptions) error {
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	state, err := requestIgmpPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	target, actions, err := cmd.plan(state)
	if err != nil {
		return err
	}
	result := setResult{Changed: len(actions) > 0, DryRun: cmd.DryRun, Actions: actions, Item: "igmp_settings"}
	if !result.Changed || cmd.DryRun {
		result.Header, result.Content = igmpSettingsTable(state.Settings)
		result.print(args.OutputFormat)
		return nil
	}

	err = sendChange(args, func() error {
		if state.Classic {
			return postGs308eForm(args, cmd.Address, "igmp.cgi", classicIgmpForm(state, target))
		}
		return postIgmpForm(args, cmd.Address, igmpForm(state, target))
	}, func() (bool, error) {
		state, err = requestIgmpPageState(args, cmd.Address)
		return state.Settings != target, err
	})
	if err != nil {
		return err
	}

	after, err := requestIgmpPageState(args, cmd.Address)
	if err != nil {
		return err
	}
	if after.Settings != target {
		return errors.New("the switch accepted the change, but shows different IGMP settings; check the switch")
	}
	result.Header, result.Content = igmpSettingsTable(after.Settings)
	result.print(args.OutputFormat)
	return nil
}

func postIgmpForm(args *GlobalOptions, host string, form string) error {
	response, err := postPage(args, host, fmt.Sprintf("http://%s/multicast.cgi", host), form)
	if err != nil {
		return err
	}
	switch strings.TrimSpace(response) {
	case "SUCCESS":
		return nil
	case "CHECK HASH FAILED":
		return errors.New("the switch refused the change because the session expired; please, (re-)login first")
	}
	return fmt.Errorf("the switch refused the change: %s", strings.TrimSpace(response))
}

// plan merges the requested values over the current settings and describes what changes
func (cmd *IgmpSetCommand) plan(state igmpPageState) (IgmpSettings, []string, error) {
	current := state.Settings
	target := current
	var err error
	if cmd.Snooping != "" {
		if target.Snooping, err = parseOnOff(cmd.Snooping, "--snooping"); err != nil {
			return target, nil, err
		}
	}
	if cmd.BlockUnknownMulticast != "" {
		if target.BlockUnknownMulticast, err = parseOnOff(cmd.BlockUnknownMulticast, "--block-unknown-multicast"); err != nil {
			return target, nil, err
		}
	}
	if cmd.ValidateIgmpv3Header != "" {
		if target.ValidateIgmpv3Header, err = parseOnOff(cmd.ValidateIgmpv3Header, "--validate-igmpv3-header"); err != nil {
			return target, nil, err
		}
	}
	if cmd.RouterPort != "" {
		if !state.hasRouterPort() {
			return target, nil, errors.New("the switch has no static router port setting; leave out --router-port")
		}
		port := strings.ToLower(strings.TrimSpace(cmd.RouterPort))
		if _, known := state.RouterPorts[port]; !known {
			return target, nil, fmt.Errorf("unknown router port '%s'. Accepted values are: %s", cmd.RouterPort, routerPortNames(state.RouterPorts))
		}
		target.RouterPort = port
	}
	if cmd.Vlan != 0 {
		if cmd.Vlan < 1 || cmd.Vlan > 4094 {
			return target, nil, fmt.Errorf("--vlan must be between 1 and 4094, not %d", cmd.Vlan)
		}
		if current.VlanID == "" {
			return target, nil, errors.New("the switch doesn't offer a VLAN for IGMP snooping; leave out --vlan")
		}
		if !target.Snooping {
			return target, nil, errors.New("the VLAN can only be set while IGMP snooping is on")
		}
		target.VlanID = strconv.Itoa(cmd.Vlan)
	}
	// the older web UI has no router port while snooping is off: it shows and sends none
	if state.Classic && !target.Snooping && state.hasRouterPort() {
		if target.RouterPort != "none" && cmd.RouterPort != "" {
			return target, nil, errors.New("the router port can only be set while IGMP snooping is on")
		}
		target.RouterPort = "none"
	}

	var actions []string
	describe := func(setting string, from string, to string) {
		if from != to {
			actions = append(actions, fmt.Sprintf("%s %s -> %s", setting, from, to))
		}
	}
	describe("IGMP snooping", onOff(current.Snooping), onOff(target.Snooping))
	describe("VLAN", current.VlanID, target.VlanID)
	describe("block unknown multicast", onOff(current.BlockUnknownMulticast), onOff(target.BlockUnknownMulticast))
	describe("validate IGMPv3 header", onOff(current.ValidateIgmpv3Header), onOff(target.ValidateIgmpv3Header))
	describe("router port", current.RouterPort, target.RouterPort)
	return target, actions, nil
}

func parseOnOff(value string, flag string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, fmt.Errorf("%s must be 'on' or 'off', not '%s'", flag, value)
}

// igmpForm builds what the web UI's "Apply" sends; the VLAN field is sent only while snooping is on
func igmpForm(state igmpPageState, target IgmpSettings) string {
	fields := []formField{
		{"hash", state.Hash},
		{"status", boolFormValue(target.Snooping)},
	}
	if target.Snooping && target.VlanID != "" {
		fields = append(fields, formField{"VLAN_ID_ENABLED", target.VlanID})
	}
	fields = append(fields,
		formField{"IP_HEADER", boolFormValue(target.ValidateIgmpv3Header)},
		formField{"BLOCK_UN_MUL_ADDR", boolFormValue(target.BlockUnknownMulticast)},
		formField{"ROUTER_PORT", state.RouterPorts[target.RouterPort]},
	)
	return encodeForm(fields)
}

// classicIgmpForm builds what the older web UI's form sends: fields in page order, without the disabled ones (the VLAN
// and router port while snooping is off, the VLAN when the switch doesn't offer one) and without the router port on
// the GS308E, which has none
func classicIgmpForm(state igmpPageState, target IgmpSettings) []formField {
	fields := []formField{{"status", boolFormValue(target.Snooping)}}
	if target.Snooping && target.VlanID != "" {
		fields = append(fields, formField{"VLAN_ID_ENABLED", target.VlanID})
	}
	fields = append(fields,
		formField{"IP_HEADER", boolFormValue(target.ValidateIgmpv3Header)},
		formField{"BLOCK_UN_MUL_ADDR", boolFormValue(target.BlockUnknownMulticast)},
	)
	if target.Snooping && state.hasRouterPort() {
		fields = append(fields, formField{"ROUTER_PORT", state.RouterPorts[target.RouterPort]})
	}
	return append(fields, formField{"hash", state.Hash})
}

func boolFormValue(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func requestIgmpPageState(args *GlobalOptions, host string) (igmpPageState, error) {
	if isClassicPlusUI(args.model) {
		page, err := requestGs308ePage(args, host, "igmp.htm")
		if err != nil {
			return igmpPageState{}, err
		}
		return findClassicIgmpPageStateInHtml(strings.NewReader(page))
	}
	page, err := requestLoggedInPage(args, host, "multicast.cgi")
	if err != nil {
		return igmpPageState{}, err
	}
	return findIgmpPageStateInHtml(strings.NewReader(page))
}

// findClassicIgmpPageStateInHtml reads the older web UI's IGMP page (GS308E igmp.htm, GS105PE and GS305E igmp.cgi): radio
// buttons, a VLAN field and, except on the GS308E, a router port list
func findClassicIgmpPageStateInHtml(reader io.Reader) (igmpPageState, error) {
	state := igmpPageState{RouterPorts: map[string]string{}, Classic: true}
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return state, err
	}
	checked := func(name string) (bool, error) {
		value, exists := doc.Find(fmt.Sprintf("input[name='%s'][checked]", name)).Attr("value")
		if !exists {
			return false, fmt.Errorf("IGMP setting '%s' not found in igmp.cgi. A checked radio button is expected", name)
		}
		return value == "1", nil
	}
	settings := &state.Settings
	if settings.Snooping, err = checked("status"); err != nil {
		return state, err
	}
	if settings.ValidateIgmpv3Header, err = checked("IP_HEADER"); err != nil {
		return state, err
	}
	if settings.BlockUnknownMulticast, err = checked("BLOCK_UN_MUL_ADDR"); err != nil {
		return state, err
	}
	// like the web UI, offer the VLAN only when the page shows its range
	if doc.Find("#inputVLANID").Length() > 0 {
		settings.VlanID = doc.Find("input[name='VLAN_ID_ENABLED']").AttrOr("value", "")
	}
	state.Hash = doc.Find("input#hash").AttrOr("value", "")
	if state.Hash == "" {
		return state, errors.New("could not find hash")
	}

	options := doc.Find("select[name='ROUTER_PORT'] option")
	if options.Length() == 0 {
		return state, nil
	}
	options.Each(func(_ int, option *goquery.Selection) {
		state.RouterPorts[routerPortName(option.Text())] = option.AttrOr("value", "")
	})
	selected := options.Filter("[selected]")
	if selected.Length() == 0 {
		selected = options.First()
	}
	settings.RouterPort = routerPortName(selected.Text())
	if _, known := state.RouterPorts[settings.RouterPort]; !known {
		return state, errors.New("static router port not found in igmp.cgi")
	}
	return state, nil
}

// findIgmpPageStateInHtml reads the GS30xEP's multicast.cgi
func findIgmpPageStateInHtml(reader io.Reader) (igmpPageState, error) {
	state := igmpPageState{RouterPorts: map[string]string{}}
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return state, err
	}
	if doc.Find("#igmp_status").Length() == 0 {
		return state, errors.New("IGMP snooping settings not found in multicast.cgi. An element with id=igmp_status is expected")
	}
	state.Hash = doc.Find("input#hash").AttrOr("value", "")
	if state.Hash == "" {
		return state, errors.New("could not find hash")
	}

	settings := &state.Settings
	settings.Snooping = isChecked(doc.Find("#igmp_status"))
	settings.BlockUnknownMulticast = isChecked(doc.Find("#mul_addr"))
	settings.ValidateIgmpv3Header = isChecked(doc.Find("#ip_header"))
	// like the web UI, offer the VLAN only when the page shows its range
	if doc.Find(".vlan-id-range-text").Length() > 0 {
		settings.VlanID = doc.Find("#igmpSnoopingVlanId").AttrOr("value", "")
	}

	routerPorts := doc.Find("[seld-val='rtpt']").Closest(".dropdown")
	routerPorts.Find("li").Each(func(_ int, option *goquery.Selection) {
		state.RouterPorts[routerPortName(option.Text())] = option.AttrOr("value", "")
	})
	settings.RouterPort = routerPortName(routerPorts.Find("[seld-val='rtpt']").Text())
	if _, known := state.RouterPorts[settings.RouterPort]; !known {
		return state, fmt.Errorf("unexpected static router port '%s' in multicast.cgi", settings.RouterPort)
	}
	return state, nil
}

// routerPortName turns the web UI's names into ntgrrc's: "-" or nothing is "none", "any" and port numbers stay
func routerPortName(text string) string {
	name := strings.ToLower(strings.TrimSpace(text))
	if name == "-" || name == "" {
		return "none"
	}
	return name
}

func routerPortNames(routerPorts map[string]string) string {
	names := make([]string, 0, len(routerPorts))
	for name := range routerPorts {
		names = append(names, name)
	}
	// the web UI's order: none, 1..n, any (form value 9 on the GS30xEP, "any" on the GS105PE and GS305E)
	order := func(name string) int {
		switch name {
		case "none":
			return -1
		case "any":
			return 1 << 30
		}
		number, _ := strconv.Atoi(name)
		return number
	}
	sort.Slice(names, func(i, j int) bool { return order(names[i]) < order(names[j]) })
	return strings.Join(names, ", ")
}

func isChecked(selection *goquery.Selection) bool {
	_, checked := selection.Attr("checked")
	return checked
}

func igmpSettingsTable(settings IgmpSettings) ([]string, [][]string) {
	header := []string{"IGMP Snooping", "VLAN ID", "Block Unknown Multicast", "Validate IGMPv3 Header", "Static Router Port"}
	row := []string{onOff(settings.Snooping), settings.VlanID, onOff(settings.BlockUnknownMulticast),
		onOff(settings.ValidateIgmpv3Header), settings.RouterPort}
	return header, [][]string{row}
}
