package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func printJsonDataTable(item string, header []string, content [][]string) {
	fmt.Println(formatJsonDataTable(item, header, content))
}

// formatJsonDataTable renders rows as {"<item>":[{"<header>":"<value>",...},...]}, keeping the header order
func formatJsonDataTable(item string, header []string, content [][]string) string {
	out := strings.Builder{}
	out.WriteString("{" + jsonString(item) + ":[")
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
	out.WriteString("]}")
	return out.String()
}

func jsonString(s string) string {
	bytes, _ := json.Marshal(s) // marshalling a string cannot fail
	return string(bytes)
}
