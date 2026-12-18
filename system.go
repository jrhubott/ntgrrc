package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type SystemCommand struct {
	SystemInfoCommand          SystemInfoCommand          `cmd:"" name:"info" help:"show the switch's name, model, firmware, MAC address, serial number and IP settings" default:"1"`
	SystemBackupCommand        SystemBackupCommand        `cmd:"" name:"backup" help:"save the switch's configuration to a file, which the switch's web UI can restore"`
	SystemFirmwareCheckCommand SystemFirmwareCheckCommand `cmd:"" name:"firmware-check" help:"compare the switch's firmware with the newest firmware ntgrrc knows of for its model; ntgrrc never downloads or installs firmware"`
	SystemRebootCommand        SystemRebootCommand        `cmd:"" name:"reboot" help:"restart the switch; everything connected through it is offline until the switch is back"`
}

type SystemInfo struct {
	Name     string
	Model    string
	Firmware string
	Mac      string
	Serial   string
	Dhcp     bool
	Ip       string
	Netmask  string
	Gateway  string
}

type SystemInfoCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

func (cmd *SystemInfoCommand) Run(args *GlobalOptions) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, cmd.Address)
	if err != nil {
		return err
	}
	if !isModel30x(model) {
		return fmt.Errorf("this command is not supported on the %s yet", model)
	}
	info, err := requestSystemInfo(args, cmd.Address)
	if err != nil {
		return err
	}
	header, content := systemInfoTable(info)
	printTable(args.OutputFormat, "system_info", header, content)
	return nil
}

func requestSystemInfo(args *GlobalOptions, host string) (SystemInfo, error) {
	if isClassicPlusUI(args.model) {
		page, err := requestGs308ePage(args, host, "switch_info.htm")
		if err != nil {
			return SystemInfo{}, err
		}
		return findSwitchInfoInHtml(strings.NewReader(page))
	}
	dashboard, err := requestLoggedInPage(args, host, "dashboard.cgi")
	if err != nil {
		return SystemInfo{}, err
	}
	info, err := findSystemInfoInHtml(strings.NewReader(dashboard))
	if err != nil {
		return info, err
	}
	ipPage, err := requestLoggedInPage(args, host, "ip_dhcp.cgi")
	if err != nil {
		return info, err
	}
	err = findIpSettingsInHtml(strings.NewReader(ipPage), &info)
	return info, err
}

// findSystemInfoInHtml reads the system information block of the GS30xEP's dashboard.cgi
func findSystemInfoInHtml(reader io.Reader) (SystemInfo, error) {
	var info SystemInfo
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return info, err
	}
	container := doc.Find("#sysinfoContainer")
	if container.Length() == 0 {
		return info, errors.New("system information not found in dashboard.cgi. An element with id=sysinfoContainer is expected")
	}
	info.Name, _ = container.Find("#switchName").Attr("value")
	// each cell has a title, given as a language code, followed by the value
	container.Find(".hid_info_cell").Each(func(_ int, cell *goquery.Selection) {
		title := cell.Find(".hid_info_title")
		value := strings.TrimSpace(title.Next().Text())
		switch strings.TrimSpace(title.Text()) {
		case "ml089":
			info.Firmware = value
		case "ml678":
			info.Mac = value
		case "ml198":
			info.Serial = value
		case "ml040":
			info.Model = value
		}
	})
	if info.Model == "" || info.Firmware == "" {
		return info, errors.New("model or firmware version not found in dashboard.cgi")
	}
	return info, nil
}

// findIpSettingsInHtml reads the IP settings from the GS30xEP's ip_dhcp.cgi
func findIpSettingsInHtml(reader io.Reader, info *SystemInfo) error {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return err
	}
	dhcp, exists := doc.Find("#dhcpModFlag").Attr("value")
	if !exists {
		return errors.New("IP settings not found in ip_dhcp.cgi. An element with id=dhcpModFlag is expected")
	}
	info.Dhcp = dhcp == "true"
	info.Ip, _ = doc.Find("#ipStr").Attr("value")
	info.Netmask, _ = doc.Find("#netMaskStr").Attr("value")
	info.Gateway, _ = doc.Find("#gatewayStr").Attr("value")
	return nil
}

// findSwitchInfoInHtml reads the switch information page of the GS308E (switch_info.htm), the GS105PE and GS305E
// (switch_info.cgi): a form with table rows of a title and a value, given as text or as an input's value
func findSwitchInfoInHtml(reader io.Reader) (SystemInfo, error) {
	var info SystemInfo
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return info, err
	}
	rows := doc.Find("form tr")
	if rows.Length() == 0 {
		return info, errors.New("switch information not found. A form with a table is expected")
	}
	rows.Each(func(_ int, row *goquery.Selection) {
		cells := row.Find("td")
		value := strings.TrimSpace(cells.Eq(1).Text())
		if input := cells.Eq(1).Find("input"); input.Length() > 0 {
			value = input.AttrOr("value", "")
		}
		switch strings.TrimSpace(cells.Eq(0).Text()) {
		case "Product Name":
			info.Model = value
		case "Switch Name":
			info.Name = value
		case "Serial Number":
			info.Serial = value
		case "MAC Address":
			info.Mac = value
		case "Firmware Version":
			info.Firmware = value
		case "IP Address":
			info.Ip = value
		case "Subnet Mask":
			info.Netmask = value
		case "Gateway Address":
			info.Gateway = value
		}
	})
	// the GS308E keeps the DHCP mode in a hidden input, the GS105PE and GS305E only as the selected option
	dhcpMode := doc.Find("input#dhcp_mode").AttrOr("value", doc.Find("select#dhcpMode option[selected]").AttrOr("value", ""))
	info.Dhcp = dhcpMode == "1"
	if info.Model == "" || info.Firmware == "" {
		return info, errors.New("model or firmware version not found on the switch information page")
	}
	return info, nil
}

func systemInfoTable(info SystemInfo) ([]string, [][]string) {
	header := []string{"Name", "Model", "Firmware", "MAC Address", "Serial Number", "DHCP", "IP Address", "Subnet Mask", "Gateway"}
	row := []string{info.Name, info.Model, info.Firmware, info.Mac, info.Serial, onOff(info.Dhcp), info.Ip, info.Netmask, info.Gateway}
	return header, [][]string{row}
}

type SystemBackupCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	File    string `required:"" help:"file to write the configuration to; it's overwritten if it exists" type:"path"`
}

func (cmd *SystemBackupCommand) Run(args *GlobalOptions) error {
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	// the web UI's "Save" downloads the configuration from this page
	page := "confFile.cgi?cmd=backup_conf"
	switch {
	case args.model == GS308E:
		page = "config_data.bin"
	case isClassicCgiUI(args.model):
		page = "backup_conf.cgi?cmd=backup_conf"
	}
	config, err := requestPage(args, cmd.Address, fmt.Sprintf("http://%s/%s", cmd.Address, page))
	if err != nil {
		return err
	}
	err = checkConfigBackup(config)
	if err != nil {
		return err
	}
	// a switch configuration can hold sensitive settings, so only the user may read the file
	err = os.WriteFile(cmd.File, []byte(config), 0600)
	if err != nil {
		return err
	}
	printTable(args.OutputFormat, "system_backup", []string{"File", "Size (bytes)"}, [][]string{{cmd.File, strconv.Itoa(len(config))}})
	return nil
}

// configBackupMagics are how the switches' configuration files start: "NG", two zero bytes and the model on most,
// "FMv6" on the GS308E
var configBackupMagics = []string{"NG\x00\x00", "FMv6"}

// checkConfigBackup rejects an answer that isn't a configuration file: a web page, e.g. after the session ended, or
// anything else, such as the empty answer of a switch that doesn't have the backup page
func checkConfigBackup(config string) error {
	for _, magic := range configBackupMagics {
		if strings.HasPrefix(config, magic) {
			return nil
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(config), "<") {
		return fmt.Errorf("the switch's answer (%d bytes) is not a configuration file", len(config))
	}
	if checkIsLoginRequired(config) {
		return errors.New("no content. please, (re-)login first")
	}
	return errors.New("the switch answered with a web page instead of its configuration file")
}

type SystemRebootCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Yes     bool   `optional:"" help:"confirm the reboot; required, so a reboot can't happen by accident"`
}

// Run restarts the switch like the web UI's "Reboot" button. The session ends with the reboot, so the token
// is removed and the next command needs a login.
func (cmd *SystemRebootCommand) Run(args *GlobalOptions) error {
	if !cmd.Yes {
		return errors.New("rebooting takes everything connected through the switch offline for about a minute; add --yes to reboot")
	}
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	// the GS30xEP has a reboot page and posts the hash; the older web UI posts its reboot page's form with the
	// confirmation checkbox ticked
	var rebootPage, form string
	if isClassicPlusUI(args.model) {
		form = "CBox=on&hash="
		rebootPage, err = requestGs308ePage(args, cmd.Address, "device_reboot.htm")
	} else {
		form = "hash="
		rebootPage, err = requestLoggedInPage(args, cmd.Address, "rebootSwitch.cgi")
	}
	if err != nil {
		return err
	}
	hash, err := findHashInHtml(args.model, strings.NewReader(rebootPage))
	if err != nil {
		return err
	}
	response, err := postPage(args, cmd.Address, fmt.Sprintf("http://%s/device_reboot.cgi", cmd.Address), form+hash)
	if err != nil && !isDroppedConnection(err) {
		return fmt.Errorf("reboot failed: %w", err)
	}
	if strings.TrimSpace(response) == "CHECK HASH FAILED" {
		return errors.New("the switch refused the reboot because the session expired; please, (re-)login first")
	}
	if isClassicPlusUI(args.model) && response != "" {
		if err = checkGs308eWriteResponse(response); err != nil {
			return err
		}
	}
	if !args.Quiet {
		fmt.Fprintf(os.Stderr, "%s is rebooting; log in again once it's back\n", cmd.Address)
	}
	return removeToken(args, tokenFilename(args.TokenDir, cmd.Address))
}

// requestLoggedInPage fetches a page of a GS30xEP and fails if the session has ended
func requestLoggedInPage(args *GlobalOptions, host string, page string) (string, error) {
	body, err := requestPage(args, host, fmt.Sprintf("http://%s/%s", host, page))
	if err != nil {
		return "", err
	}
	if checkIsLoginRequired(body) {
		return "", errors.New("no content. please, (re-)login first")
	}
	return body, nil
}

func printTable(format OutputFormat, item string, header []string, content [][]string) {
	switch format {
	case MarkdownFormat:
		printMarkdownTable(header, content)
	case JsonFormat:
		printJsonDataTable(item, header, content)
	default:
		panic("not implemented format: " + format)
	}
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}
