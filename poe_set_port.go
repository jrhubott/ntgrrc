package main

import (
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"io"
	"net/url"
	"strconv"
	"strings"
)

type PoeSetConfigCommand struct {
	Address      string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Ports        []int  `required:"" help:"port number (starting with 1), use multiple times for setting multiple ports at once" short:"p" name:"port"`
	PortPwr      string `optional:"" help:"power state for port [enable, disable]" short:"s" name:"power"`
	PwrMode      string `optional:"" help:"power mode [802.3af, legacy, pre-802.3at, 802.3at]" short:"m" name:"mode"`
	PortPrio     string `optional:"" help:"priority [low, high, critical]" short:"r" name:"priority"`
	LimitType    string `optional:"" help:"power limit type [none, class, user]" short:"t" name:"limit-type"`
	PwrLimit     string `optional:"" help:"power limit (W) [e.g. '30.0']" short:"l" name:"pwr-limit"`
	DetecType    string `optional:"" help:"detection type [IEEE 802, legacy, 4pt 802.3af + Legacy]" short:"e" name:"detect-type"`
	LongerDetect string `optional:"" help:"longer detection time [enable, disable]" name:"longer-detection-time"`
	DryRun       bool   `optional:"" help:"show what would change without changing the switch"`
}

type PoeExt struct {
	Hash string
}

func (poe *PoeSetConfigCommand) Run(args *GlobalOptions) error {
	if err := ensurePoeCommandsSupported(args, poe.Address); err != nil {
		return err
	}
	model := args.model
	if len(model) == 0 {
		var err error
		model, _, err = readTokenAndModel2GlobalOptions(args, poe.Address)
		if err != nil {
			return err
		}
	}
	args.model = model // TODO: make the invariant of this variable consistent in the whole app

	if isModel30x(model) {
		return poe.runPoeSetConfigGs30x(args)
	}
	if isModel316(model) {
		return poe.runPoeSetConfigGs316(args)
	}

	panic(fmt.Sprintf("model %s not supported", model))
}

// poePlan is the change of one port; Current and Target hold names, as displayPoeSetting gives them
type poePlan struct {
	Port    int
	Current PoePortSetting
	Target  PoePortSetting
	Changes []settingChange
}

var poePowerValues = map[string]string{"enabled": "enabled", "enable": "enabled", "disabled": "disabled", "disable": "disabled"}
var poeLongerDetectValues = map[string]string{"2": "disable", "3": "enable"}

// canonical checks the requested values and returns them spelled as ntgrrc's value maps spell them
func (poe *PoeSetConfigCommand) canonical() (PoeSetConfigCommand, error) {
	result := *poe
	var err error
	if result.PortPwr != "" {
		power, found := poePowerValues[strings.ToLower(strings.TrimSpace(result.PortPwr))]
		if !found {
			return result, errors.New("port power could not be set. Accepted values are: enable, disable")
		}
		result.PortPwr = power
	}
	if result.PwrMode != "" {
		if result.PwrMode, err = canonicalValue(result.PwrMode, pwrModeMap, "power mode could not be set"); err != nil {
			return result, err
		}
	}
	if result.PortPrio != "" {
		if result.PortPrio, err = canonicalValue(result.PortPrio, portPrioMap, "port priority could not be set"); err != nil {
			return result, err
		}
	}
	if result.LimitType != "" {
		if result.LimitType, err = canonicalValue(result.LimitType, limitTypeMap, "limit type could not be set"); err != nil {
			return result, err
		}
	}
	if result.DetecType != "" {
		if result.DetecType, err = canonicalValue(result.DetecType, detecTypeMap, "detection type could not be set"); err != nil {
			return result, err
		}
	}
	if result.LongerDetect != "" {
		if result.LongerDetect, err = canonicalValue(result.LongerDetect, poeLongerDetectValues, "longer detection time could not be set"); err != nil {
			return result, err
		}
	}
	if result.PwrLimit != "" {
		limit, err := strconv.ParseFloat(result.PwrLimit, 64)
		if err != nil || limit < 3 {
			return result, fmt.Errorf("invalid power limit value: '%s'; it must be a number of watts, at least 3.0", result.PwrLimit)
		}
		result.PwrLimit = strconv.FormatFloat(limit, 'f', 1, 64)
	}
	return result, nil
}

// planPoeSet works out which of the requested ports differ from the requested values; poe must be canonical
func planPoeSet(model NetgearModel, poe PoeSetConfigCommand, settings []PoePortSetting) ([]poePlan, error) {
	if isModel316(model) && poe.PwrLimit != "" && poe.LimitType == "" {
		poe.LimitType = "user" // the GS316 sets a power limit only with the 'user' limit type
	}
	var plans []poePlan
	for _, port := range poe.Ports {
		if port < 1 || port > len(settings) {
			return nil, fmt.Errorf("given port id %d, doesn't fit in range 1..%d", port, len(settings))
		}
		plan := poePlan{Port: port, Current: displayPoeSetting(model, settings[port-1])}
		plan.Target = plan.Current
		change := func(setting string, target *string, value string, same func(string, string) bool) {
			if value != "" && !same(*target, value) {
				plan.Changes = append(plan.Changes, settingChange{setting, *target, value})
				*target = value
			}
		}
		if poe.PortPwr != "" && asTextPortPower(plan.Current.PortPwr) != poe.PortPwr {
			plan.Changes = append(plan.Changes, settingChange{"power", asTextPortPower(plan.Current.PortPwr), poe.PortPwr})
			plan.Target.PortPwr = poe.PortPwr == "enabled"
		}
		change("mode", &plan.Target.PwrMode, poe.PwrMode, sameSetting)
		change("priority", &plan.Target.PortPrio, poe.PortPrio, sameSetting)
		change("limit type", &plan.Target.LimitType, poe.LimitType, sameSetting)
		change("limit (W)", &plan.Target.PwrLimit, poe.PwrLimit, samePowerLimit)
		change("detection type", &plan.Target.DetecType, poe.DetecType, sameSetting)
		change("longer detection time", &plan.Target.LongerDetect, poe.LongerDetect, sameSetting)
		if len(plan.Changes) > 0 {
			if isModel30x(model) {
				if err := checkPoePowerLimitGs30x(plan); err != nil {
					return nil, err
				}
			}
			plans = append(plans, plan)
		}
	}
	return plans, nil
}

// checkPoePowerLimitGs30x applies the GS30x web UI's rule to a changed power limit: 3-30 W, or 3-15.4 W in
// 802.3af mode. A limit the switch set itself (its default is 31.2 W) is left alone while it doesn't change.
func checkPoePowerLimitGs30x(plan poePlan) error {
	if samePowerLimit(plan.Current.PwrLimit, plan.Target.PwrLimit) {
		return nil
	}
	limit, _ := strconv.ParseFloat(plan.Target.PwrLimit, 64)
	max := 30.0
	if plan.Target.PwrMode == pwrModeMap["0"] {
		max = 15.4
	}
	if limit < 3 || limit > max {
		return fmt.Errorf("port %d: power limit %s W is out of range for mode %s: 3.0 to %.1f W", plan.Port, plan.Target.PwrLimit, plan.Target.PwrMode, max)
	}
	return nil
}

func samePowerLimit(a string, b string) bool {
	x, errA := strconv.ParseFloat(a, 64)
	y, errB := strconv.ParseFloat(b, 64)
	if errA != nil || errB != nil {
		return a == b
	}
	return x-y < 0.05 && y-x < 0.05
}

// poeSetResult reports the plans and the settings of the requested ports
func poeSetResult(model NetgearModel, poe PoeSetConfigCommand, plans []poePlan, settings []PoePortSetting) setResult {
	result := setResult{Changed: len(plans) > 0, DryRun: poe.DryRun, Item: "poe_settings"}
	for _, plan := range plans {
		result.Actions = append(result.Actions, describePortChanges(plan.Port, plan.Changes))
	}
	result.Header, result.Content = poeSettingsTable(model, collectChangedPoePortConfiguration(poe.Ports, settings))
	return result
}

func (poe *PoeSetConfigCommand) runPoeSetConfigGs30x(args *GlobalOptions) error {
	request, err := poe.canonical()
	if err != nil {
		return err
	}
	poeExt := &PoeExt{}
	currentPoeConfigs, err := requestPoeConfiguration(args, poe.Address, poeExt)
	if err != nil {
		return err
	}
	plans, err := planPoeSet(args.model, request, currentPoeConfigs)
	if err != nil {
		return err
	}
	if len(plans) == 0 || request.DryRun {
		poeSetResult(args.model, request, plans, currentPoeConfigs).print(args.OutputFormat)
		return nil
	}

	for _, plan := range plans {
		adminMode := "0"
		if plan.Target.PortPwr {
			adminMode = "1"
		}
		poeSettings := url.Values{
			"hash":           {poeExt.Hash},
			"ACTION":         {"Apply"},
			"portID":         {strconv.Itoa(plan.Port - 1)},
			"ADMIN_MODE":     {adminMode},
			"PORT_PRIO":      {bidiMapLookup(plan.Target.PortPrio, portPrioMap)},
			"POW_MOD":        {bidiMapLookup(plan.Target.PwrMode, pwrModeMap)},
			"POW_LIMT_TYP":   {bidiMapLookup(plan.Target.LimitType, limitTypeMap)},
			"POW_LIMT":       {plan.Target.PwrLimit},
			"DETEC_TYP":      {bidiMapLookup(plan.Target.DetecType, detecTypeMap)},
			"DISCONNECT_TYP": {bidiMapLookup(plan.Target.LongerDetect, longerDetectMap)},
		}
		result, err := requestPoeSettingsUpdate(args, poe.Address, poeSettings.Encode())
		if err != nil {
			return err
		}
		if result != "SUCCESS" {
			return errors.New(result)
		}
	}

	updatedPoeConfigs, err := requestPoeConfiguration(args, poe.Address, poeExt)
	if err != nil {
		return err
	}
	poeSetResult(args.model, request, plans, updatedPoeConfigs).print(args.OutputFormat)
	return nil
}

func (poe *PoeSetConfigCommand) runPoeSetConfigGs316(args *GlobalOptions) error {
	request, err := poe.canonical()
	if err != nil {
		return err
	}
	_, token, err := readTokenAndModel2GlobalOptions(args, poe.Address)
	if err != nil {
		return err
	}
	poeExt := &PoeExt{}
	currentPoeConfigs, err := requestPoeConfiguration(args, poe.Address, poeExt)
	if err != nil {
		return err
	}
	plans, err := planPoeSet(args.model, request, currentPoeConfigs)
	if err != nil {
		return err
	}
	if len(plans) == 0 || request.DryRun {
		poeSetResult(args.model, request, plans, currentPoeConfigs).print(args.OutputFormat)
		return nil
	}

	for _, plan := range plans {
		newPoeConfig, err := request.createPoeSetConfigPayloadGs316(token, plan.Port)
		if err != nil {
			return err
		}
		urlStr := fmt.Sprintf("http://%s/iss/specific/poePortConf.html", poe.Address)
		result, err := postPage(args, poe.Address, urlStr, newPoeConfig)
		if err != nil {
			return err
		}
		if result != "SUCCESS" {
			return errors.New(result)
		}
	}

	updatedPoeConfigs, err := requestPoeConfiguration(args, poe.Address, poeExt)
	if err != nil {
		return err
	}
	poeSetResult(args.model, request, plans, updatedPoeConfigs).print(args.OutputFormat)
	return nil
}

func (poe *PoeSetConfigCommand) createPoeSetConfigPayloadGs316(token string, portId int) (string, error) {
	// it seems the ORDER IS IMPORTANT, so we craft the payload by hand.
	newPoeConfig := fmt.Sprintf("Gambit=%s&TYPE=%s&PORT_NO=%s", token, "submitPoe", strconv.Itoa(portId))

	if poe.PwrLimit != "" {
		poe.LimitType = "user" // must be set, else nothing happens
		pwrLimit, err := strconv.ParseFloat(poe.PwrLimit, 64)
		if err != nil {
			return "", fmt.Errorf("invalid power limit value: '%s', allowed are: 3.0, 3.2, 3.4, 3.6, and so on", poe.PwrLimit)
		}
		newPoeConfig += fmt.Sprintf("&POWER_LIMIT_VALUE=%s", strconv.Itoa(int(pwrLimit*10)))
	} else {
		newPoeConfig += fmt.Sprintf("&POWER_LIMIT_VALUE=%s", "NOTSET")
	}

	if poe.PortPrio != "" {
		portPrio, err := mapPoePrioGs316(poe.PortPrio)
		if err != nil {
			return "", err
		}
		newPoeConfig += fmt.Sprintf("&PRIORITY=%s", portPrio)
	} else {
		newPoeConfig += fmt.Sprintf("&PRIORITY=%s", "NOTSET")
	}

	if poe.PwrMode != "" {
		pwerMode := bidiMapLookup(strings.ToLower(poe.PwrMode), pwrModeMap)
		if pwerMode == unknown {
			return "", errors.New(fmt.Sprintf("power mode %s not supported; allowed values: %s", poe.PwrMode, valuesAsString(pwrModeMap)))
		}
		newPoeConfig += fmt.Sprintf("&POWER_MODE=%s", pwerMode)
	} else {
		newPoeConfig += fmt.Sprintf("&POWER_MODE=%s", "NOTSET")
	}

	if poe.LimitType != "" {
		limitType := bidiMapLookup(poe.LimitType, limitTypeMap)
		if limitType == unknown {
			return "", errors.New(fmt.Sprintf("limit type %s not supported; allowed values: %s", poe.LimitType, valuesAsString(limitTypeMap)))
		}
		newPoeConfig += fmt.Sprintf("&POWER_LIMIT_TYPE=%s", limitType)
	} else {
		newPoeConfig += fmt.Sprintf("&POWER_LIMIT_TYPE=%s", "NOTSET")
	}

	if poe.DetecType != "" {
		if poe.DetecType == "IEEE802" {
			// the GS316EP series does not use a space,
			// hence we created make it compatible to GS30x, by adding a space
			poe.DetecType = "IEEE 802"
		}
		detecType := bidiMapLookup(poe.DetecType, detecTypeMap)
		if detecType == unknown {
			return "", errors.New(fmt.Sprintf("detection type %s not supported; allowed values: %s", poe.DetecType, valuesAsString(detecTypeMap)))
		}
		newPoeConfig += fmt.Sprintf("&DETECTION=%s", detecType)
	} else {
		newPoeConfig += fmt.Sprintf("&DETECTION=%s", "NOTSET")
	}

	if poe.PortPwr != "" {
		adminState := "0"
		if strings.Contains(strings.ToLower(poe.PortPwr), "enable") {
			adminState = "1"
		}
		newPoeConfig += fmt.Sprintf("&ADMIN_STATE=%s", adminState)
	} else {
		newPoeConfig += fmt.Sprintf("&ADMIN_STATE=%s", "NOTSET")
	}

	if poe.LongerDetect != "" {
		disconnectType := bidiMapLookup(poe.LongerDetect, longerDetectMap)
		if disconnectType == unknown {
			return "", errors.New(fmt.Sprintf("detection type %s not supported; allowed values: %s", poe.LongerDetect, valuesAsString(longerDetectMap)))
		}
		newPoeConfig += fmt.Sprintf("&DISCONNECT_TYPE=%s", disconnectType)
	} else {
		newPoeConfig += fmt.Sprintf("&DISCONNECT_TYPE=%s", "NOTSET")
	}
	return newPoeConfig, nil
}

func collectChangedPoePortConfiguration(poePorts []int, settings []PoePortSetting) (changedPorts []PoePortSetting) {
	for _, configuredPort := range poePorts {
		for _, portSetting := range settings {
			if int(portSetting.PortIndex) == configuredPort {
				changedPorts = append(changedPorts, portSetting)
			}
		}
	}

	return changedPorts
}

func requestPoeConfiguration(args *GlobalOptions, host string, poeExt *PoeExt) ([]PoePortSetting, error) {

	var settings []PoePortSetting

	settingsPage, err := requestPoePortConfigPage(args, host)
	if err != nil {
		return settings, err
	}

	if checkIsLoginRequired(settingsPage) {
		return settings, errors.New("no content. please, (re-)login first")
	}

	settings, err = findPoePortConfInHtml(args.model, strings.NewReader(settingsPage))
	if err != nil {
		return settings, err
	}

	poeExt.Hash, err = findHashInHtml(args.model, strings.NewReader(settingsPage))
	if err != nil {
		return settings, err
	}

	return settings, nil
}

func requestPoeSettingsUpdate(args *GlobalOptions, host string, data string) (string, error) {
	url := fmt.Sprintf("http://%s/PoEPortConfig.cgi", host)
	return postPage(args, host, url, data)
}

func findHashInHtml(model NetgearModel, reader io.Reader) (string, error) {
	if isModel316(model) {
		// no hash present
		return "", nil
	}

	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return "", err
	}

	hash, exists := doc.Find("input#hash").Attr("value")
	if !exists {
		return "", errors.New("could not find hash")
	}
	return hash, err
}
