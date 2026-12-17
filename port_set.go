package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type PortSetting struct {
	Index            int8
	Name             string
	Speed            string
	IngressRateLimit string
	EgressRateLimit  string
	FlowControl      string
	// read only values (can't be set)
	LinkSpeed  string
	PortStatus string
}

type PortSetCommand struct {
	Address          string  `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Ports            []int   `required:"" help:"port number (starting with 1), use multiple times for setting multiple ports at once" short:"p" name:"port"`
	Name             *string `optional:"" help:"sets the name of a port, 1-16 character limit" short:"n"`
	Speed            string  `optional:"" help:"set the speed and duplex of the port ['100M full', '100M half', '10M full', '10M half', 'Auto', 'Disable']" short:"s"`
	IngressRateLimit string  `optional:"" help:"set an incoming rate limit for the port ['1 Mbit/s', '128 Mbit/s', '16 Mbit/s', '2 Mbit/s', '256 Mbit/s', '32 Mbit/s', '4 Mbit/s', '512 Kbit/s', '512 Mbit/s', '64 Mbit/s', '8 Mbit/s', 'No Limit']" short:"i"`
	EgressRateLimit  string  `optional:"" help:"set an outgoing rate limit for the port ['1 Mbit/s', '128 Mbit/s', '16 Mbit/s', '2 Mbit/s', '256 Mbit/s', '32 Mbit/s', '4 Mbit/s', '512 Kbit/s', '512 Mbit/s', '64 Mbit/s', '8 Mbit/s', 'No Limit']" short:"o"`
	FlowControl      string  `optional:"" help:"enable/disable flow control on port ['Off', 'On']" short:"c"`
	DryRun           bool    `optional:"" help:"show what would change without changing the switch"`
}

func (portSet *PortSetCommand) Run(args *GlobalOptions) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, portSet.Address)
	if err != nil {
		return err
	}
	if isClassicPlusUI(model) {
		return portSet.runPortSetGs308e(args)
	}
	if isModel30x(model) {
		return portSet.runPortSetGs30xEPx(args)
	}
	if isModel316(model) {
		return portSet.runPortSetGs316EPx(args)
	}
	panic(fmt.Sprintf("model '%s' not supported", model))
}

// portPlan is the change of one port; Current and Target hold names, as displayPortSetting gives them
type portPlan struct {
	Port    int
	Current PortSetting
	Target  PortSetting
	Changes []settingChange
}

// canonical checks the requested values and returns them spelled as ntgrrc's value maps spell them
func (portSet *PortSetCommand) canonical() (PortSetCommand, error) {
	result := *portSet
	var err error
	if result.Speed != "" {
		if result.Speed, err = canonicalValue(result.Speed, portSpeedMap, "port speed could not be set"); err != nil {
			return result, err
		}
	}
	if result.IngressRateLimit != "" {
		if result.IngressRateLimit, err = canonicalValue(result.IngressRateLimit, portRateLimitMap, "ingress rate limit could not be set"); err != nil {
			return result, err
		}
	}
	if result.EgressRateLimit != "" {
		if result.EgressRateLimit, err = canonicalValue(result.EgressRateLimit, portRateLimitMap, "egress rate limit could not be set"); err != nil {
			return result, err
		}
	}
	if result.FlowControl != "" {
		if result.FlowControl, err = canonicalValue(result.FlowControl, portFlowControlMap, "flow control could not be set"); err != nil {
			return result, err
		}
	}
	if result.Name != nil && len(*result.Name) > 16 {
		return result, errors.New("port name could not be set. PortSetting name must be 16 characters or less")
	}
	return result, nil
}

// planPortSet works out which of the requested ports differ from the requested values; portSet must be canonical
func planPortSet(model NetgearModel, portSet PortSetCommand, settings []PortSetting) ([]portPlan, error) {
	if isClassicPlusUI(model) && !hasClassicPortNames(model) && portSet.Name != nil {
		return nil, fmt.Errorf("the %s has no port names; leave out --name", model)
	}
	var plans []portPlan
	for _, port := range portSet.Ports {
		if port < 1 || port > len(settings) {
			return nil, fmt.Errorf("given port id %d, doesn't fit in range 1..%d", port, len(settings))
		}
		plan := portPlan{Port: port, Current: displayPortSetting(model, settings[port-1])}
		plan.Target = plan.Current
		change := func(setting string, target *string, value string, same func(string, string) bool) {
			if !same(*target, value) {
				plan.Changes = append(plan.Changes, settingChange{setting, *target, value})
				*target = value
			}
		}
		if portSet.Name != nil {
			change("name", &plan.Target.Name, *portSet.Name, func(a, b string) bool { return a == b })
		}
		if portSet.Speed != "" {
			change("speed", &plan.Target.Speed, portSet.Speed, sameSetting)
		}
		if portSet.IngressRateLimit != "" {
			change("ingress limit", &plan.Target.IngressRateLimit, portSet.IngressRateLimit, sameSetting)
		}
		if portSet.EgressRateLimit != "" {
			change("egress limit", &plan.Target.EgressRateLimit, portSet.EgressRateLimit, sameSetting)
		}
		if portSet.FlowControl != "" {
			change("flow control", &plan.Target.FlowControl, portSet.FlowControl, sameSetting)
		}
		if len(plan.Changes) > 0 {
			plans = append(plans, plan)
		}
	}
	if isClassicPlusUI(model) {
		return plans, checkNotAllPortsDisabled(settings, plans)
	}
	return plans, nil
}

// portSetResult reports the plans and the settings of the requested ports
func portSetResult(model NetgearModel, portSet PortSetCommand, plans []portPlan, settings []PortSetting) setResult {
	result := setResult{Changed: len(plans) > 0, DryRun: portSet.DryRun, Item: "port_settings"}
	for _, plan := range plans {
		result.Actions = append(result.Actions, describePortChanges(plan.Port, plan.Changes))
	}
	result.Header, result.Content = portSettingsTable(model, collectChangedPortConfiguration(portSet.Ports, settings))
	return result
}

func (portSet *PortSetCommand) runPortSetGs30xEPx(args *GlobalOptions) error {
	request, err := portSet.canonical()
	if err != nil {
		return err
	}
	settings, hash, err := requestPortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	plans, err := planPortSet(args.model, request, settings)
	if err != nil {
		return err
	}
	if len(plans) == 0 || request.DryRun {
		portSetResult(args.model, request, plans, settings).print(args.OutputFormat)
		return nil
	}

	for _, plan := range plans {
		portUpdateValues := url.Values{
			"hash":                           {hash},
			fmt.Sprintf("port%d", plan.Port): {"checked"},
			"SPEED":                          {bidiMapLookup(plan.Target.Speed, portSpeedMap)},
			"FLOW_CONTROL":                   {bidiMapLookup(plan.Target.FlowControl, portFlowControlMap)},
			"DESCRIPTION":                    {plan.Target.Name},
			"IngressRate":                    {bidiMapLookup(plan.Target.IngressRateLimit, portRateLimitMap)},
			"EgressRate":                     {bidiMapLookup(plan.Target.EgressRateLimit, portRateLimitMap)},
			"priority":                       {"0"},
		}
		requestUrl := fmt.Sprintf("http://%s/port_status.cgi", portSet.Address)
		result, err := postPage(args, portSet.Address, requestUrl, portUpdateValues.Encode())
		if err != nil {
			return err
		}
		if result != "SUCCESS" {
			return errors.New(result)
		}
	}

	settings, _, err = requestPortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	portSetResult(args.model, request, plans, settings).print(args.OutputFormat)
	return nil
}

func (portSet *PortSetCommand) runPortSetGs316EPx(args *GlobalOptions) error {
	request, err := portSet.canonical()
	if err != nil {
		return err
	}
	_, token, err := readTokenAndModel2GlobalOptions(args, portSet.Address)
	if err != nil {
		return err
	}
	currentSettings, _, err := requestPortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	plans, err := planPortSet(args.model, request, currentSettings)
	if err != nil {
		return err
	}
	if len(plans) == 0 || request.DryRun {
		portSetResult(args.model, request, plans, currentSettings).print(args.OutputFormat)
		return nil
	}

	for _, plan := range plans {
		newSetting, err := createPortSettingUpdatePayloadGs316ep(&request, currentSettings[plan.Port-1], token, strconv.Itoa(plan.Port))
		if err != nil {
			return err
		}
		requestUrl := fmt.Sprintf("http://%s/iss/specific/dashboard.html", portSet.Address)
		result, err := postPage(args, portSet.Address, requestUrl, newSetting.Encode())
		if err != nil {
			return err
		}
		if result != "SUCCESS" {
			return errors.New(result)
		}
	}

	updatedSettings, _, err := requestPortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	portSetResult(args.model, request, plans, updatedSettings).print(args.OutputFormat)
	return nil
}

func createPortSettingUpdatePayloadGs316ep(portSet *PortSetCommand, currentSetting PortSetting, token string, portId string) (url.Values, error) {
	// Without a new name, send the port's current one: an empty name would blank it. Kept per port, so that the
	// other requested ports keep their own names.
	name := currentSetting.Name
	if portSet.Name != nil {
		name = *portSet.Name
	}

	newSetting := url.Values{
		"Gambit":    {token},
		"TYPE":      {"portInfo"},
		"PORT_NO":   {portId},
		"PORT_NAME": {name},
		// default values, for all requests (not entirely sure about the meaning)
		"COLOR1G":    {"NOTSET"},
		"COLOR100M":  {"NOTSET"},
		"FREQUENCY":  {"-1"},
		"BRIGHTNESS": {"undefined"},
		"STATUS":     {"0"},
	}

	if portSet.IngressRateLimit != "" {
		newVal := bidiMapLookup(portSet.IngressRateLimit, portRateLimitMap)
		if newVal == unknown {
			return nil, errors.New(fmt.Sprintf("port ingres setting '%s' could not be set. Accepted values are: %s", portSet.IngressRateLimit, valuesAsString(portRateLimitMap)))
		}
		newSetting.Add("INGRESS", newVal)
	} else {
		newSetting.Add("INGRESS", "NOTSET")
	}

	if portSet.EgressRateLimit != "" {
		newVal := bidiMapLookup(portSet.EgressRateLimit, portRateLimitMap)
		if newVal == unknown {
			return nil, errors.New(fmt.Sprintf("port egress setting '%s' could not be set. Accepted values are: %s", portSet.EgressRateLimit, valuesAsString(portRateLimitMap)))
		}
		newSetting.Add("EGRESS", newVal)
	} else {
		newSetting.Add("EGRESS", "NOTSET")
	}

	if portSet.FlowControl != "" {
		flowControlValue := "4"
		if strings.ToLower(portSet.FlowControl) == "off" {
			flowControlValue = "1"
		}
		newSetting.Add("FLOW_CONTROL", flowControlValue)
	} else {
		newSetting.Add("FLOW_CONTROL", "NOTSET")
	}

	if portSet.Speed != "" {
		switch portSet.Speed {
		case portSpeedAuto:
			newSetting.Add("PORT_CTRL_MODE", "1")
		case portSpeedDisable:
			newSetting.Add("PORT_CTRL_MODE", "3")
		case portSpeed10Mhalf:
			newSetting.Add("PORT_CTRL_MODE", "2")
			newSetting.Add("PORT_CTRL_SPEED", "1")
			newSetting.Add("PORT_CTRL_DUPLEX", "2")
		case portSpeed10Mfull:
			newSetting.Add("PORT_CTRL_MODE", "2")
			newSetting.Add("PORT_CTRL_SPEED", "1")
			newSetting.Add("PORT_CTRL_DUPLEX", "1")
		case portSpeed100Nhalf:
			newSetting.Add("PORT_CTRL_MODE", "2")
			newSetting.Add("PORT_CTRL_SPEED", "2")
			newSetting.Add("PORT_CTRL_DUPLEX", "2")
		case portSpeed100Mfull:
			newSetting.Add("PORT_CTRL_MODE", "2")
			newSetting.Add("PORT_CTRL_SPEED", "2")
			newSetting.Add("PORT_CTRL_DUPLEX", "1")
		default:
			return nil, errors.New(fmt.Sprintf("port speed setting '%s' could not be set. Accepted values are: %s", portSet.Speed, valuesAsString(portSpeedMap)))
		}
	} else {
		newSetting.Add("PORT_CTRL_MODE", "NOTSET")
		newSetting.Add("PORT_CTRL_SPEED", "NOTSET")
		newSetting.Add("PORT_CTRL_DUPLEX", "NOTSET")
	}
	return newSetting, nil
}

func collectChangedPortConfiguration(ports []int, settings []PortSetting) (changedPorts []PortSetting) {
	for _, configuredPort := range ports {
		for _, portSetting := range settings {
			if int(portSetting.Index) == configuredPort {
				changedPorts = append(changedPorts, portSetting)
			}
		}
	}

	return changedPorts
}
