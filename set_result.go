package main

import (
	"fmt"
	"strings"
)

// Helpers for the port and PoE set commands: they compare the requested values with what the switch shows,
// change only what differs and report it in the same way as the VLAN commands (changed, dry_run, actions).

// sameSetting compares two values as the switch models show them, ignoring case and spaces:
// "10M Half" is "10M half", "IEEE802" is "IEEE 802", "OFF" is "Off"
func sameSetting(a string, b string) bool {
	return normalizeSetting(a) == normalizeSetting(b)
}

func normalizeSetting(value string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), " ", ""))
}

// canonicalValue returns the value from the map's values that matches the given one (ignoring case and spaces),
// or errMessage with the accepted values
func canonicalValue(value string, values map[string]string, errMessage string) (string, error) {
	for _, candidate := range values {
		if sameSetting(candidate, value) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s. Accepted values are: %s", errMessage, valuesAsString(values))
}

// settingChange is one value of a port that changes
type settingChange struct {
	Setting string
	From    string
	To      string
}

// describePortChanges renders e.g. "port 2: flow control Off -> On, speed Auto -> 100M full"
func describePortChanges(port int, changes []settingChange) string {
	parts := make([]string, len(changes))
	for i, change := range changes {
		parts[i] = fmt.Sprintf("%s %s -> %s", change.Setting, quoteIfEmpty(change.From), quoteIfEmpty(change.To))
	}
	return fmt.Sprintf("port %d: %s", port, strings.Join(parts, ", "))
}

func quoteIfEmpty(value string) string {
	if value == "" {
		return "''"
	}
	return value
}

// setResult is the output of a set command: what changed and the resulting settings of the ports
type setResult struct {
	Changed bool
	DryRun  bool
	Actions []string
	Item    string // the JSON key of the table, e.g. "port_settings"
	Header  []string
	Content [][]string
}

func (result setResult) print(format OutputFormat) {
	switch format {
	case MarkdownFormat:
		switch {
		case !result.Changed:
			fmt.Println("No changes needed.")
		case result.DryRun:
			fmt.Println("Dry run, would change:")
		default:
			fmt.Println("Changed:")
		}
		for _, action := range result.Actions {
			fmt.Println("- " + action)
		}
		fmt.Println()
		printMarkdownTable(result.Header, result.Content)
	case JsonFormat:
		actions := make([]string, len(result.Actions))
		for i, action := range result.Actions {
			actions[i] = jsonString(action)
		}
		fmt.Printf("{\"changed\":%t,\"dry_run\":%t,\"actions\":[%s],%s}\n",
			result.Changed, result.DryRun, strings.Join(actions, ","), formatJsonRows(result.Item, result.Header, result.Content))
	default:
		panic("not implemented format: " + format)
	}
}
