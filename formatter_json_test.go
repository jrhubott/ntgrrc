package main

import (
	"encoding/json"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFormatJsonDataTableKeepsHeaderOrder(t *testing.T) {
	out := formatJsonDataTable("port_settings", []string{"Port ID", "Port Name"}, [][]string{{"1", "Uplink"}, {"2", ""}})

	then.AssertThat(t, out, is.EqualTo(`{"port_settings":[{"Port ID":"1","Port Name":"Uplink"},{"Port ID":"2","Port Name":""}]}`))
}

func TestFormatJsonDataTableEscapesValues(t *testing.T) {
	out := formatJsonDataTable("port_settings", []string{"Port Name"}, [][]string{{`say "hi" \ tab` + "\t"}})

	var parsed map[string][]map[string]string
	err := json.Unmarshal([]byte(out), &parsed)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, parsed["port_settings"][0]["Port Name"], is.EqualTo(`say "hi" \ tab`+"\t"))
}

func TestFormatJsonDataTableEmpty(t *testing.T) {
	then.AssertThat(t, formatJsonDataTable("poe_status", []string{"Port ID"}, nil), is.EqualTo(`{"poe_status":[]}`))
}

func TestJsonStringKeepsArrowsReadable(t *testing.T) {
	then.AssertThat(t, jsonString(`port 2: speed Auto -> 100M full & "x"`), is.EqualTo(`"port 2: speed Auto -> 100M full & \"x\""`))
}
