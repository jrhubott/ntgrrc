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
	SystemInfoCommand   SystemInfoCommand   `cmd:"" name:"info" help:"show the switch's name, model, firmware, MAC address, serial number and IP settings" default:"1"`
	SystemBackupCommand SystemBackupCommand `cmd:"" name:"backup" help:"save the switch's configuration to a file, which the switch's web UI can restore"`
	SystemRebootCommand SystemRebootCommand `cmd:"" name:"reboot" help:"restart the switch; everything connected through it is offline until the switch is back"`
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
	err := ensureModelIsGs30xEP(args, cmd.Address)
	if err != nil {
		return err
	}
	dashboard, err := requestLoggedInPage(args, cmd.Address, "dashboard.cgi")
	if err != nil {
		return err
	}
	info, err := findSystemInfoInHtml(strings.NewReader(dashboard))
	if err != nil {
		return err
	}
	ipPage, err := requestLoggedInPage(args, cmd.Address, "ip_dhcp.cgi")
	if err != nil {
		return err
	}
	err = findIpSettingsInHtml(strings.NewReader(ipPage), &info)
	if err != nil {
		return err
	}
	header, content := systemInfoTable(info)
	printTable(args.OutputFormat, "system_info", header, content)
	return nil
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
	err := ensureModelIsGs30xEP(args, cmd.Address)
	if err != nil {
		return err
	}
	config, err := requestPage(args, cmd.Address, fmt.Sprintf("http://%s/confFile.cgi?cmd=backup_conf", cmd.Address))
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

// checkConfigBackup rejects an answer that's a web page instead of a configuration file, e.g. after the session ended
func checkConfigBackup(config string) error {
	if !strings.HasPrefix(strings.TrimSpace(config), "<") {
		return nil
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
	err := ensureModelIsGs30xEP(args, cmd.Address)
	if err != nil {
		return err
	}
	page, err := requestLoggedInPage(args, cmd.Address, "rebootSwitch.cgi")
	if err != nil {
		return err
	}
	hash, err := findHashInHtml(args.model, strings.NewReader(page))
	if err != nil {
		return err
	}
	response, err := postPage(args, cmd.Address, fmt.Sprintf("http://%s/device_reboot.cgi", cmd.Address), "hash="+hash)
	if err != nil && !isDroppedConnection(err) {
		return fmt.Errorf("reboot failed: %w", err)
	}
	if strings.TrimSpace(response) == "CHECK HASH FAILED" {
		return errors.New("the switch refused the reboot because the session expired; please, (re-)login first")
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
