package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type VlanMode int

// the values are the switch's own mode numbers (the hidden 'vlanMod' input on vlan.cgi)
const (
	VlanModeDisabled          VlanMode = 0
	VlanModeBasicPortBased    VlanMode = 1
	VlanModeAdvancedPortBased VlanMode = 2
	VlanModeBasic8021Q        VlanMode = 3
	VlanModeAdvanced8021Q     VlanMode = 4
)

var vlanModeNames = map[VlanMode]string{
	VlanModeDisabled:          "disabled",
	VlanModeBasicPortBased:    "Basic Port-Based",
	VlanModeAdvancedPortBased: "Advanced Port-Based",
	VlanModeBasic8021Q:        "Basic 802.1Q",
	VlanModeAdvanced8021Q:     "Advanced 802.1Q",
}

func (m VlanMode) String() string {
	if name, ok := vlanModeNames[m]; ok {
		return name
	}
	return fmt.Sprintf("unknown (%d)", int(m))
}

type Vlan struct {
	ID            int    `json:"vlan_id"`
	Name          string `json:"name"`
	TaggedPorts   []int  `json:"tagged_ports"`
	UntaggedPorts []int  `json:"untagged_ports"`
}

type VlanPort struct {
	Index int    `json:"port_id"`
	Name  string `json:"port_name"`
	Pvid  int    `json:"pvid"`
	Vlans []int  `json:"vlans"`
}

type VlanConfig struct {
	Mode  VlanMode
	Vlans []Vlan
	Ports []VlanPort
}

type VlanCommand struct {
	VlanSettingsCommand VlanSettingsCommand `cmd:"" name:"settings" help:"show VLAN mode, VLAN membership and port PVIDs" default:"1"`
	VlanSetCommand      VlanSetCommand      `cmd:"" name:"set" help:"create a VLAN or change its name and member ports (Advanced 802.1Q mode)"`
	VlanDeleteCommand   VlanDeleteCommand   `cmd:"" name:"delete" help:"delete a VLAN (Advanced 802.1Q mode)"`
	VlanPvidCommand     VlanPvidCommand     `cmd:"" name:"pvid" help:"set the PVID (default VLAN) of ports (Advanced 802.1Q mode)"`
	VlanModeCommand     VlanModeCommand     `cmd:"" name:"mode" help:"change the VLAN mode; the switch erases all VLAN settings when the mode changes"`
}

type VlanSettingsCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

func (vlan *VlanSettingsCommand) Run(args *GlobalOptions) error {
	err := ensureModelIs30x(args, vlan.Address)
	if err != nil {
		return err
	}
	if args.model == GS308E {
		return vlan.runGs308e(args)
	}
	page, err := requestPage(args, vlan.Address, fmt.Sprintf("http://%s/vlan.cgi", vlan.Address))
	if err != nil {
		return err
	}
	if checkIsLoginRequired(page) {
		return errors.New("no content. please, (re-)login first")
	}
	config, err := findVlanConfigInHtml(strings.NewReader(page))
	if err != nil {
		return err
	}
	return prettyPrintVlanConfig(args.OutputFormat, config)
}

// the GS308E has one status page per VLAN mode, each with an Enable/Disable radio button
var gs308eVlanModePages = []struct {
	page string
	mode VlanMode
}{
	{"portBsdBsc.htm", VlanModeBasicPortBased},
	{"portBsdAdv.htm", VlanModeAdvancedPortBased},
	{"8021qBasic.htm", VlanModeBasic8021Q},
	{"8021qCf.htm", VlanModeAdvanced8021Q},
}

func (vlan *VlanSettingsCommand) runGs308e(args *GlobalOptions) error {
	config := VlanConfig{Mode: VlanModeDisabled}
	for _, modePage := range gs308eVlanModePages {
		page, err := requestPage(args, vlan.Address, fmt.Sprintf("http://%s/%s", vlan.Address, modePage.page))
		if err != nil {
			return err
		}
		if checkIsLoginRequired(page) {
			return errors.New("no content. please, (re-)login first")
		}
		enabled, err := findVlanStatusEnabledInHtml(strings.NewReader(page))
		if err != nil {
			return fmt.Errorf("%s: %w", modePage.page, err)
		}
		if enabled {
			config.Mode = modePage.mode
			break
		}
	}
	if config.Mode != VlanModeDisabled {
		return fmt.Errorf("showing VLANs in '%s' mode is not supported yet on the GS308E", config.Mode)
	}
	return prettyPrintVlanConfig(args.OutputFormat, config)
}

func findVlanStatusEnabledInHtml(reader io.Reader) (bool, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return false, err
	}
	checked := doc.Find("input[name='status'][checked]")
	if checked.Length() == 0 {
		return false, errors.New("VLAN status not found. A checked radio button named 'status' is expected")
	}
	value, _ := checked.First().Attr("value")
	return value == "Enable", nil
}

// unsupportedVlanModeError means the switch is in a VLAN mode whose VLAN list ntgrrc can't read yet
type unsupportedVlanModeError struct {
	mode VlanMode
}

func (e unsupportedVlanModeError) Error() string {
	return fmt.Sprintf("showing VLANs in '%s' mode is not supported yet", e.mode)
}

func findVlanConfigInHtml(reader io.Reader) (VlanConfig, error) {
	var config VlanConfig
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return config, err
	}

	modeText, exists := doc.Find("#vlanMod").First().Attr("value")
	if !exists {
		return config, errors.New("VLAN mode not found in vlan.cgi response. An element with id=vlanMod is expected")
	}
	mode, err := strconv.Atoi(strings.TrimSpace(modeText))
	if err != nil {
		return config, fmt.Errorf("can't parse VLAN mode '%s': %w", modeText, err)
	}
	config.Mode = VlanMode(mode)

	switch config.Mode {
	case VlanModeDisabled:
		return config, nil
	case VlanModeAdvanced8021Q:
	default:
		return config, unsupportedVlanModeError{config.Mode}
	}

	var parseErr error
	doc.Find("section[vlan-page='adv8021Q'] ul[bind='btns-4'] > li").Each(func(_ int, li *goquery.Selection) {
		id, err := strconv.Atoi(strings.TrimSpace(li.Find("span[vid-4]").Text()))
		if err != nil {
			parseErr = fmt.Errorf("can't parse VLAN ID: %w", err)
			return
		}
		members, _ := li.Find("input[hidden-mem]").Attr("value")
		tagged, untagged := parseVlanMembers(members)
		config.Vlans = append(config.Vlans, Vlan{
			ID:            id,
			Name:          strings.TrimSpace(li.Find("span[vnm-4]").Text()),
			TaggedPorts:   tagged,
			UntaggedPorts: untagged,
		})
	})

	doc.Find("ul[bind='pvid-tab'] > li").Each(func(_ int, li *goquery.Selection) {
		index, err := strconv.Atoi(strings.TrimSpace(li.Find(".pot-num").Text()))
		if err != nil {
			parseErr = fmt.Errorf("can't parse port number: %w", err)
			return
		}
		pvid, vlans := parsePvidString(li.Find("span[pvid-str]").Text())
		config.Ports = append(config.Ports, VlanPort{
			Index: index,
			Name:  strings.TrimSpace(li.Find(".pot-nam").Text()),
			Pvid:  pvid,
			Vlans: vlans,
		})
	})

	return config, parseErr
}

// parseVlanMembers decodes the switch's per-port membership string, one digit per port:
// 1 = tagged, 2 = untagged, 3 = not a member
func parseVlanMembers(members string) (tagged []int, untagged []int) {
	for i, c := range members {
		switch c {
		case '1':
			tagged = append(tagged, i+1)
		case '2':
			untagged = append(untagged, i+1)
		}
	}
	return tagged, untagged
}

// parsePvidString decodes a port's VLAN list as shown by the switch, e.g. "1*, 30, ",
// where the VLAN marked with '*' is the port's PVID
func parsePvidString(text string) (pvid int, vlans []int) {
	for _, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		isPvid := strings.HasSuffix(part, "*")
		id, err := strconv.Atoi(strings.TrimSuffix(part, "*"))
		if err != nil {
			continue
		}
		if isPvid {
			pvid = id
		}
		vlans = append(vlans, id)
	}
	return pvid, vlans
}

func prettyPrintVlanConfig(format OutputFormat, config VlanConfig) error {
	switch format {
	case MarkdownFormat:
		printVlanConfigMarkdown(config)
		return nil
	case JsonFormat:
		return printJson(newVlanConfigJson(config))
	}
	return fmt.Errorf("unsupported output format '%s'", format)
}

func printVlanConfigMarkdown(config VlanConfig) {
	fmt.Printf("VLAN mode: %s\n", config.Mode)
	if config.Mode == VlanModeDisabled {
		return
	}
	fmt.Println()
	var vlanRows [][]string
	for _, vlan := range config.Vlans {
		vlanRows = append(vlanRows, []string{strconv.Itoa(vlan.ID), vlan.Name, joinInts(vlan.TaggedPorts, " "), joinInts(vlan.UntaggedPorts, " ")})
	}
	printMarkdownTable([]string{"VLAN ID", "VLAN Name", "Tagged Ports", "Untagged Ports"}, vlanRows)
	fmt.Println()
	var portRows [][]string
	for _, port := range config.Ports {
		portRows = append(portRows, []string{strconv.Itoa(port.Index), port.Name, strconv.Itoa(port.Pvid), joinInts(port.Vlans, ", ")})
	}
	printMarkdownTable([]string{"Port ID", "Port Name", "PVID", "VLANs"}, portRows)
}

// vlanConfigJson is the JSON form of a VlanConfig; its lists are never null, so consumers can iterate them
type vlanConfigJson struct {
	Mode  string     `json:"vlan_mode"`
	Vlans []Vlan     `json:"vlans"`
	Ports []VlanPort `json:"ports"`
}

func newVlanConfigJson(config VlanConfig) vlanConfigJson {
	out := vlanConfigJson{Mode: config.Mode.String(), Vlans: []Vlan{}, Ports: []VlanPort{}}
	for _, vlan := range config.Vlans {
		vlan.TaggedPorts = append([]int{}, vlan.TaggedPorts...)
		vlan.UntaggedPorts = append([]int{}, vlan.UntaggedPorts...)
		out.Vlans = append(out.Vlans, vlan)
	}
	for _, port := range config.Ports {
		port.Vlans = append([]int{}, port.Vlans...)
		out.Ports = append(out.Ports, port)
	}
	return out
}

func printJson(value any) error {
	bytes, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fmt.Println(string(bytes))
	return nil
}

func joinInts(values []int, separator string) string {
	texts := make([]string, len(values))
	for i, v := range values {
		texts[i] = strconv.Itoa(v)
	}
	return strings.Join(texts, separator)
}
