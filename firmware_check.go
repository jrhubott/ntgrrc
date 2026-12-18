package main

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// knownFirmwareAsOf is when knownFirmware was last checked against Netgear's release notes
const knownFirmwareAsOf = "2026-12-17"

// knownFirmware is the newest firmware Netgear has published for each model ntgrrc can read the firmware of, with
// its release notes. Netgear offers no API for this, so the table is kept by hand, and is only as recent as the
// ntgrrc release that carries it. Firmware files differ between models, even between a model and its "P" variant.
var knownFirmware = map[string]firmwareRelease{
	"GS305EP":  {"V2.0.0.10", "https://kb.netgear.com/000070596/GS305EP-Firmware-Version-2-0-0-10", gs30xEPv2Note},
	"GS305EPP": {"V2.0.0.10", "https://kb.netgear.com/000070595/GS305EPP-Firmware-Version-2-0-0-10", gs30xEPv2Note},
	"GS308EP":  {"V2.0.0.11", "https://kb.netgear.com/000070609/GS308EP-Firmware-Version-2-0-0-11", gs30xEPv2Note},
	"GS308EPP": {"V2.0.0.11", "https://kb.netgear.com/000070612/GS308EPP-Firmware-Version-2-0-0-11", gs30xEPv2Note},
	"GS308E":   {"V1.00.11", "https://kb.netgear.com/000064548/GS308E-Firmware-Version-1-00-11", ""},
	"GS105PE":  {"V1.6.0.17", "https://kb.netgear.com/000065637/GS105PE-Firmware-Version-1-6-0-17", ""},
	"GS305E":   {"V1.0.0.26", "https://kb.netgear.com/000070836/GS305E-Firmware-Version-1-0-0-26", ""},
}

// gs30xEPv2Note warns about what Netgear's release notes and users report for the 2.0.0.10/2.0.0.11 releases,
// which add a management VLAN
const gs30xEPv2Note = "adds a management VLAN: afterwards the web UI may only be reachable from ports in VLAN 1"

type firmwareRelease struct {
	Version string
	Notes   string // URL of Netgear's release notes
	Warning string
}

type SystemFirmwareCheckCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

type firmwareStatus string

const (
	firmwareCurrent         firmwareStatus = "up to date"
	firmwareUpdateAvailable firmwareStatus = "update available"
	firmwareNewerThanKnown  firmwareStatus = "newer than known"
	firmwareUnknownModel    firmwareStatus = "unknown"
)

type firmwareCheck struct {
	Model     string
	Installed string
	Newest    firmwareRelease
	Status    firmwareStatus
}

func (cmd *SystemFirmwareCheckCommand) Run(args *GlobalOptions) error {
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
	check := checkFirmware(info.Model, info.Firmware)
	header, content := firmwareCheckTable(check)
	printTable(args.OutputFormat, "firmware_check", header, content)
	return nil
}

// checkFirmware compares the installed firmware with the newest known one for the model, as the switch names it
func checkFirmware(model string, installed string) firmwareCheck {
	model = strings.ToUpper(strings.TrimSpace(model))
	check := firmwareCheck{Model: model, Installed: installed, Status: firmwareUnknownModel}
	newest, known := knownFirmware[model]
	if !known {
		return check
	}
	check.Newest = newest
	switch compareFirmwareVersions(installed, newest.Version) {
	case -1:
		check.Status = firmwareUpdateAvailable
	case 0:
		check.Status = firmwareCurrent
	default:
		check.Status = firmwareNewerThanKnown
	}
	return check
}

var firmwareNumberPattern = regexp.MustCompile(`\d+`)

// compareFirmwareVersions compares versions such as V2.0.0.5 or V1.00.10EN number by number, ignoring the "V"
// prefix and language suffixes; it returns -1, 0 or 1
func compareFirmwareVersions(a string, b string) int {
	numbersA := firmwareNumberPattern.FindAllString(a, -1)
	numbersB := firmwareNumberPattern.FindAllString(b, -1)
	for i := 0; i < max(len(numbersA), len(numbersB)); i++ {
		if order := cmp.Compare(firmwareNumber(numbersA, i), firmwareNumber(numbersB, i)); order != 0 {
			return order
		}
	}
	return 0
}

func firmwareNumber(numbers []string, i int) int {
	if i >= len(numbers) {
		return 0
	}
	number, _ := strconv.Atoi(numbers[i])
	return number
}

func firmwareCheckTable(check firmwareCheck) ([]string, [][]string) {
	header := []string{"Model", "Installed", "Newest Known", "Status", "Release Notes", "Note"}
	var notes []string
	switch check.Status {
	case firmwareUpdateAvailable:
		if check.Newest.Warning != "" {
			notes = append(notes, check.Newest.Warning)
		}
	case firmwareNewerThanKnown:
		notes = append(notes, "ntgrrc's firmware list may be out of date")
	case firmwareUnknownModel:
		notes = append(notes, "ntgrrc has no firmware list for this model")
	}
	if check.Status != firmwareUnknownModel {
		notes = append(notes, "list as of "+knownFirmwareAsOf)
	}
	row := []string{check.Model, check.Installed, check.Newest.Version, string(check.Status), check.Newest.Notes, strings.Join(notes, "; ")}
	return header, [][]string{row}
}
