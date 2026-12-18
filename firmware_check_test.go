package main

import (
	"strings"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestCompareFirmwareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"V2.0.0.5", "V2.0.0.11", -1},
		{"V1.0.1.4", "V2.0.0.10", -1},
		{"V2.0.0.11", "V2.0.0.11", 0},
		{"V1.00.10EN", "V1.00.11", -1},
		{"V1.00.11EN", "V1.00.11", 0},
		{"V1.6.0.4", "V1.6.0.17", -1},
		{"V1.0.0.27", "V1.0.0.26", 1},
		{"V2.0.1", "V2.0.0.11", 1},
	}
	for _, test := range tests {
		then.AssertThat(t, compareFirmwareVersions(test.a, test.b), is.EqualTo(test.want).Reason(test.a+" vs "+test.b))
	}
}

func TestCheckFirmware(t *testing.T) {
	check := checkFirmware("GS308EP", "V2.0.0.5")
	then.AssertThat(t, check.Status, is.EqualTo(firmwareUpdateAvailable))
	then.AssertThat(t, check.Newest.Version, is.EqualTo("V2.0.0.11"))

	then.AssertThat(t, checkFirmware(" gs305e ", "V1.0.0.26").Status, is.EqualTo(firmwareCurrent))
	then.AssertThat(t, checkFirmware("GS305E", "V1.0.0.30").Status, is.EqualTo(firmwareNewerThanKnown))
	then.AssertThat(t, checkFirmware("GS108Ev3", "V2.06.24").Status, is.EqualTo(firmwareUnknownModel))
}

// every model ntgrrc reads the firmware of has an entry, with release notes from Netgear
func TestKnownFirmwareCoversTheSupportedModels(t *testing.T) {
	for _, model := range []string{"GS305EP", "GS305EPP", "GS308EP", "GS308EPP", "GS308E", "GS105PE", "GS305E"} {
		release, known := knownFirmware[model]
		then.AssertThat(t, known, is.True().Reason(model))
		then.AssertThat(t, strings.HasPrefix(release.Notes, "https://kb.netgear.com/"), is.True().Reason(model))
		then.AssertThat(t, strings.HasPrefix(release.Version, "V"), is.True().Reason(model))
	}
}

func TestFirmwareCheckTable(t *testing.T) {
	_, rows := firmwareCheckTable(checkFirmware("GS308EP", "V2.0.0.5"))
	then.AssertThat(t, rows[0][:4], is.EqualTo([]string{"GS308EP", "V2.0.0.5", "V2.0.0.11", "update available"}))
	then.AssertThat(t, rows[0][5], is.EqualTo(gs30xEPv2Note+"; list as of "+knownFirmwareAsOf))

	_, rows = firmwareCheckTable(checkFirmware("GS305E", "V1.0.0.26"))
	then.AssertThat(t, rows[0][5], is.EqualTo("list as of "+knownFirmwareAsOf))

	_, rows = firmwareCheckTable(checkFirmware("XS708T", "V1.0"))
	then.AssertThat(t, rows[0][3:], is.EqualTo([]string{"unknown", "", "ntgrrc has no firmware list for this model"}))
}

func TestFirmwareCheckReadsTheSwitch(t *testing.T) {
	fake := newFakeGs305e(t)
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat

	output := captureStdout(t, func() {
		then.AssertThat(t, (&SystemFirmwareCheckCommand{Address: host}).Run(args), is.Nil())
	})

	then.AssertThat(t, output, is.StringContaining(`"firmware_check"`))
	then.AssertThat(t, output, is.StringContaining(`"V1.0.0.16"`))
	then.AssertThat(t, output, is.StringContaining(`"update available"`))
	then.AssertThat(t, len(fake.posts), is.EqualTo(0))
}
