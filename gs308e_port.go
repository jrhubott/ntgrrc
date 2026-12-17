package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// The GS308E shows port settings on two pages: status.htm (speed, flow control, link) and rateLimit.htm. Their
// value codes match the GS30xEP's (portSpeedMap, portFlowControlMap, portRateLimitMap). It has no port names.

// gs308ePortPages holds the port settings and the hash each page's form must send back
type gs308ePortPages struct {
	Settings   []PortSetting
	StatusHash string
	RateHash   string
}

func requestGs308ePortSettings(args *GlobalOptions, host string) (gs308ePortPages, error) {
	var pages gs308ePortPages
	page, err := requestGs308ePage(args, host, "status.htm")
	if err != nil {
		return pages, err
	}
	pages.Settings, pages.StatusHash, err = findGs308ePortStatusInHtml(page)
	if err != nil {
		return pages, fmt.Errorf("status.htm: %w", err)
	}
	page, err = requestGs308ePage(args, host, "rateLimit.htm")
	if err != nil {
		return pages, err
	}
	err = findGs308eRateLimitsInHtml(page, pages.Settings, &pages.RateHash)
	if err != nil {
		return pages, fmt.Errorf("rateLimit.htm: %w", err)
	}
	return pages, nil
}

// gs308ePortRows returns the value of the hidden input in each cell of the port rows; the cells show the same
// value as text, or its name for codes
func gs308ePortRows(html string) (rows [][]string, hash string, err error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, "", err
	}
	doc.Find("tr.portID").Each(func(i int, row *goquery.Selection) {
		var values []string
		row.Find("td input[type='hidden']").Each(func(j int, input *goquery.Selection) {
			value, _ := input.Attr("value")
			values = append(values, strings.TrimSpace(value))
		})
		rows = append(rows, values)
	})
	if len(rows) == 0 {
		return nil, "", errors.New("no ports found")
	}
	hash, exists := doc.Find("#hash").First().Attr("value")
	if !exists {
		return nil, "", errors.New("hash not found. An element with id=hash is expected")
	}
	return rows, hash, nil
}

// findGs308ePortStatusInHtml reads status.htm; its columns are port, status, speed, linked speed, flow control, MTU
func findGs308ePortStatusInHtml(html string) ([]PortSetting, string, error) {
	rows, hash, err := gs308ePortRows(html)
	if err != nil {
		return nil, "", err
	}
	var settings []PortSetting
	for i, row := range rows {
		if len(row) < 5 || row[0] != strconv.Itoa(i+1) {
			return nil, "", fmt.Errorf("can't read row %d of the port table", i+1)
		}
		settings = append(settings, PortSetting{
			Index:       int8(i + 1),
			PortStatus:  row[1],
			Speed:       row[2],
			LinkSpeed:   row[3],
			FlowControl: row[4],
		})
	}
	return settings, hash, nil
}

// findGs308eRateLimitsInHtml reads rateLimit.htm (columns port, ingress, egress) into the settings
func findGs308eRateLimitsInHtml(html string, settings []PortSetting, hash *string) error {
	rows, rateHash, err := gs308ePortRows(html)
	if err != nil {
		return err
	}
	if len(rows) != len(settings) {
		return fmt.Errorf("found %d ports, but the port status page has %d", len(rows), len(settings))
	}
	for i, row := range rows {
		if len(row) < 3 || row[0] != strconv.Itoa(i+1) {
			return fmt.Errorf("can't read row %d of the rate limit table", i+1)
		}
		settings[i].IngressRateLimit = row[1]
		settings[i].EgressRateLimit = row[2]
	}
	*hash = rateHash
	return nil
}

// checkNotAllPortsDisabled refuses plans that disable every port, as the GS308E's UI does
func checkNotAllPortsDisabled(settings []PortSetting, plans []portPlan) error {
	for i, setting := range settings {
		speed := displayPortSetting(GS308E, setting).Speed
		for _, plan := range plans {
			if plan.Port == i+1 {
				speed = plan.Target.Speed
			}
		}
		if speed != portSpeedDisable {
			return nil
		}
	}
	return errors.New("all ports can't be disabled at the same time; keep at least one port enabled")
}

func (portSet *PortSetCommand) runPortSetGs308e(args *GlobalOptions) error {
	request, err := portSet.canonical()
	if err != nil {
		return err
	}
	pages, err := requestGs308ePortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	plans, err := planPortSet(args.model, request, pages.Settings)
	if err != nil {
		return err
	}
	if len(plans) == 0 || request.DryRun {
		portSetResult(args.model, request, plans, pages.Settings).print(args.OutputFormat)
		return nil
	}

	// one port per request, like the switch's UI with a single row checked
	for _, plan := range plans {
		target := plan.Target
		current := plan.Current
		portField := formField{fmt.Sprintf("port%d", plan.Port), "checked"}
		if target.Speed != current.Speed || target.FlowControl != current.FlowControl {
			err = postGs308eForm(args, portSet.Address, "status.cgi", []formField{
				{"SPEED", bidiMapLookup(target.Speed, portSpeedMap)},
				{"FLOW_CONTROL", bidiMapLookup(target.FlowControl, portFlowControlMap)},
				portField,
				{"hash", pages.StatusHash},
			})
			if err != nil {
				return err
			}
		}
		if target.IngressRateLimit != current.IngressRateLimit || target.EgressRateLimit != current.EgressRateLimit {
			err = postGs308eForm(args, portSet.Address, "rateLimit.cgi", []formField{
				{"IngressRate", bidiMapLookup(target.IngressRateLimit, portRateLimitMap)},
				{"EgressRate", bidiMapLookup(target.EgressRateLimit, portRateLimitMap)},
				portField,
				{"hash", pages.RateHash},
			})
			if err != nil {
				return err
			}
		}
	}

	after, err := requestGs308ePortSettings(args, portSet.Address)
	if err != nil {
		return err
	}
	for _, plan := range plans {
		got := displayPortSetting(args.model, after.Settings[plan.Port-1])
		want := plan.Target
		if got.Speed != want.Speed || got.FlowControl != want.FlowControl ||
			got.IngressRateLimit != want.IngressRateLimit || got.EgressRateLimit != want.EgressRateLimit {
			return fmt.Errorf("the switch accepted the change, but port %d doesn't show it; check the switch", plan.Port)
		}
	}
	portSetResult(args.model, request, plans, after.Settings).print(args.OutputFormat)
	return nil
}
