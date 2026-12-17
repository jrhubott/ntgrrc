package main

import (
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
	"strings"
	"testing"
)

func TestFindHashInHtml(t *testing.T) {
	tests := []struct {
		model       string
		fileName    string
		expectedVal string
	}{
		{
			model:       "GS305EP",
			fileName:    "PoEPortConfig.cgi.html",
			expectedVal: "4f11f5d64ef3fd75a92a9f2ad1de3060",
		},
		{
			model:       "GS308EPP",
			fileName:    "PoEPortConfig.cgi.html",
			expectedVal: "5c183d939eee1c74c1bb9055ec82d2d6",
		},
	}
	for _, test := range tests {
		t.Run(test.model, func(t *testing.T) {
			hash, err := findHashInHtml(NetgearModel(test.model), strings.NewReader(loadTestFile(test.model, test.fileName)))

			then.AssertThat(t, err, is.Nil())
			then.AssertThat(t, hash, is.EqualTo(test.expectedVal))
		})
	}
}

func TestCollectChangedPoePortConfiguration(t *testing.T) {
	var ports = []int{1, 2}
	var settings = []PoePortSetting{
		PoePortSetting{
			PortIndex: 1,
			PortName:  "port 1",
		},
		PoePortSetting{
			PortIndex: 2,
			PortName:  "port 2",
		},
	}
	changed := collectChangedPoePortConfiguration(ports, settings)
	then.AssertThat(t, len(changed), is.EqualTo(2))
	then.AssertThat(t, int(changed[1].PortIndex), is.EqualTo(2))
	then.AssertThat(t, changed[0].PortName, is.EqualTo("port 1"))
}

func TestCreatePoeSetConfigPayloadGs316_all_fields(t *testing.T) {
	poe := PoeSetConfigCommand{
		Address:      "192.168.0.239",
		Ports:        []int{1},
		PortPwr:      "enable",
		PwrMode:      "legacy",
		PortPrio:     "high",
		LimitType:    "legacy",
		PwrLimit:     "17.4",
		DetecType:    "IEEE 802",
		LongerDetect: "disable",
	}
	token := "xyz123"
	portId := 1

	payload, err := poe.createPoeSetConfigPayloadGs316(token, portId)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, payload, is.StringContaining("Gambit=xyz"))
	then.AssertThat(t, payload, is.StringContaining("TYPE=submitPoe"))
	then.AssertThat(t, payload, is.StringContaining("PORT_NO=1"))
	then.AssertThat(t, payload, is.StringContaining("PRIORITY=2"))
	then.AssertThat(t, payload, is.StringContaining("POWER_MODE=1"))
	then.AssertThat(t, payload, is.StringContaining("POWER_LIMIT_TYPE=2"))
	then.AssertThat(t, payload, is.StringContaining("DETECTION=2"))
	then.AssertThat(t, payload, is.StringContaining("ADMIN_STATE=1"))
	then.AssertThat(t, payload, is.StringContaining("DISCONNECT_TYPE=2"))
}

func TestCreatePoeSetConfigPayloadGs316_just_mandatory_no_optional_fields(t *testing.T) {
	poe := PoeSetConfigCommand{
		Address:      "192.168.0.239",
		Ports:        []int{1},
		PortPwr:      "",
		PwrMode:      "",
		PortPrio:     "",
		LimitType:    "",
		PwrLimit:     "",
		DetecType:    "",
		LongerDetect: "",
	}
	token := "xyz123"
	portId := 2

	payload, err := poe.createPoeSetConfigPayloadGs316(token, portId)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, payload, is.StringContaining("Gambit=xyz"))
	then.AssertThat(t, payload, is.StringContaining("TYPE=submitPoe"))
	then.AssertThat(t, payload, is.StringContaining("PORT_NO=2"))
	then.AssertThat(t, payload, is.StringContaining("PRIORITY=NOTSET"))
	then.AssertThat(t, payload, is.StringContaining("POWER_MODE=NOTSET"))
	then.AssertThat(t, payload, is.StringContaining("POWER_LIMIT_TYPE=NOTSET"))
	then.AssertThat(t, payload, is.StringContaining("DETECTION=NOTSET"))
	then.AssertThat(t, payload, is.StringContaining("ADMIN_STATE=NOTSET"))
	then.AssertThat(t, payload, is.StringContaining("DISCONNECT_TYPE=NOTSET"))
}

func TestPoeSetCanonicalAcceptsEveryValueInAnyCase(t *testing.T) {
	for _, value := range pwrModeMap {
		request, err := (&PoeSetConfigCommand{PwrMode: strings.ToUpper(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.PwrMode, is.EqualTo(value))
	}
	for _, value := range portPrioMap {
		request, err := (&PoeSetConfigCommand{PortPrio: strings.ToUpper(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.PortPrio, is.EqualTo(value))
	}
	for _, value := range limitTypeMap {
		request, err := (&PoeSetConfigCommand{LimitType: strings.ToUpper(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.LimitType, is.EqualTo(value))
	}
	for _, value := range detecTypeMap {
		request, err := (&PoeSetConfigCommand{DetecType: strings.ToLower(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.DetecType, is.EqualTo(value))
	}
	for _, value := range []string{"enable", "disable"} {
		request, err := (&PoeSetConfigCommand{LongerDetect: strings.ToUpper(value)}).canonical()
		then.AssertThat(t, err, is.Nil())
		then.AssertThat(t, request.LongerDetect, is.EqualTo(value))
	}
	request, err := (&PoeSetConfigCommand{PortPwr: "Enabled", PwrLimit: "15"}).canonical()
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, request.PortPwr, is.EqualTo("enabled"))
	then.AssertThat(t, request.PwrLimit, is.EqualTo("15.0"))
}
