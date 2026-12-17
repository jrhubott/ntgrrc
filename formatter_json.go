package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func printJsonDataTable(item string, header []string, content [][]string) {
	fmt.Println(formatJsonDataTable(item, header, content))
}

// formatJsonDataTable renders rows as {"<item>":[{"<header>":"<value>",...},...]}, keeping the header order
func formatJsonDataTable(item string, header []string, content [][]string) string {
	return "{" + formatJsonRows(item, header, content) + "}"
}

// formatJsonRows renders rows as "<item>":[{"<header>":"<value>",...},...], to embed in a JSON object
func formatJsonRows(item string, header []string, content [][]string) string {
	out := strings.Builder{}
	out.WriteString(jsonString(item) + ":[")
	for i, row := range content {
		if i > 0 {
			out.WriteString(",")
		}
		out.WriteString("{")
		for j, value := range row {
			if j > 0 {
				out.WriteString(",")
			}
			out.WriteString(jsonString(header[j]) + ":" + jsonString(value))
		}
		out.WriteString("}")
	}
	out.WriteString("]")
	return out.String()
}

func jsonString(s string) string {
	text, _ := marshalJson(s) // marshalling a string cannot fail
	return text
}

// marshalJson is json.Marshal without escaping <, > and & (e.g. "->" stays readable instead of "-\u003e")
func marshalJson(value any) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return strings.TrimSuffix(out.String(), "\n"), err
}
