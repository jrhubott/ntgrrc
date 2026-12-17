package main

import (
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"io"
	"strconv"
	"strings"
)

type PortCommand struct {
	PortSettingsCommand   PortSettingsCommand   `cmd:"" name:"settings" help:"show switch port settings" default:"1"`
	PortSetCommand        PortSetCommand        `cmd:"" name:"set" help:"set properties for a port number"`
	PortStatisticsCommand PortStatisticsCommand `cmd:"" name:"statistics" help:"show bytes received and sent and CRC errors per port (GS305EP(P), GS308EP(P), GS105PE, GS305E)"`
	PortLocateCommand     PortLocateCommand     `cmd:"" name:"locate" help:"find the port a device is on: send it a burst of UDP datagrams and see which port's Bytes Sent grows (GS305EP(P), GS308EP(P), GS105PE, GS305E). The device must be reached through this switch (one behind another switch shows that switch's uplink port), and awake; its firewall may drop the datagrams, but they still cross its port"`
}

type PortSettingsCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

func (port *PortSettingsCommand) Run(args *GlobalOptions) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, port.Address)
	if err != nil {
		return err
	}
	var settings []PortSetting
	if isClassicPlusUI(model) {
		var pages gs308ePortPages
		pages, err = requestGs308ePortSettings(args, port.Address)
		settings = pages.Settings
	} else {
		settings, _, err = requestPortSettings(args, port.Address)
	}
	if err != nil {
		return err
	}
	prettyPrintPortSettings(args.model, args.OutputFormat, settings)
	return nil
}

func requestPortSettings(args *GlobalOptions, host string) (portSettings []PortSetting, hash string, err error) {
	model, _, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return portSettings, hash, err
	}

	var requestUrl string
	if isModel30x(model) {
		requestUrl = fmt.Sprintf("http://%s/dashboard.cgi", host)
	} else if isModel316(model) {
		requestUrl = fmt.Sprintf("http://%s/iss/specific/dashboard.html", host)
	} else {
		panic("model not supported")
	}

	dashboardData, err := requestPage(args, host, requestUrl)
	if err != nil {
		return portSettings, hash, err
	}

	if checkIsLoginRequired(dashboardData) {
		return portSettings, hash, errors.New("no content. please, (re-)login first")
	}

	hash, err = findHashInHtml(model, strings.NewReader(dashboardData))
	if err != nil {
		return portSettings, hash, err
	}

	portSettings, err = findPortSettingsInHtml(model, strings.NewReader(dashboardData))

	if err != nil {
		return portSettings, hash, err
	}

	return portSettings, hash, err
}

func prettyPrintPortSettings(model NetgearModel, format OutputFormat, settings []PortSetting) {
	header, content := portSettingsTable(model, settings)
	switch format {
	case MarkdownFormat:
		printMarkdownTable(header, content)
	case JsonFormat:
		printJsonDataTable("port_settings", header, content)
	default:
		panic("not implemented format: " + format)
	}
}

func portSettingsTable(model NetgearModel, settings []PortSetting) (header []string, content [][]string) {
	header = []string{"Port ID", "Port Name", "Speed", "Ingress Limit", "Egress Limit", "Flow Control", "Port Status", "Link Speed"}
	for _, setting := range settings {
		setting = displayPortSetting(model, setting)
		content = append(content, []string{
			fmt.Sprintf("%d", setting.Index),
			setting.Name,
			setting.Speed,
			setting.IngressRateLimit,
			setting.EgressRateLimit,
			setting.FlowControl,
			setting.PortStatus,
			setting.LinkSpeed,
		})
	}
	return header, content
}

// displayPortSetting turns the GS30x value codes into the names shown; the GS316 pages already show names
func displayPortSetting(model NetgearModel, setting PortSetting) PortSetting {
	if isModel30x(model) {
		setting.Speed = bidiMapLookup(setting.Speed, portSpeedMap)
		setting.IngressRateLimit = bidiMapLookup(setting.IngressRateLimit, portRateLimitMap)
		setting.EgressRateLimit = bidiMapLookup(setting.EgressRateLimit, portRateLimitMap)
		setting.FlowControl = bidiMapLookup(setting.FlowControl, portFlowControlMap)
	}
	return setting
}

func findPortSettingsInHtml(model NetgearModel, reader io.Reader) ([]PortSetting, error) {
	if isModel30x(model) {
		return findPortSettingsInGs30xEPxHtml(reader)
	}
	if isModel316(model) {
		return findPortSettingsInGs316EPxHtml(reader)
	}
	panic("model not supported")
}

func findPortSettingsInGs30xEPxHtml(reader io.Reader) (ports []PortSetting, err error) {

	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return ports, err
	}

	doc.Find("li.list_item").Each(func(i int, s *goquery.Selection) {
		portCfg := PortSetting{}

		id, _ := s.Find("input[type=hidden].port").Attr("value")
		var id64, _ = strconv.ParseInt(id, 10, 8)
		portCfg.Index = int8(id64)
		portCfg.Name, _ = s.Find("input[type=hidden].portName").Attr("value")
		portCfg.Speed, _ = s.Find("input[type=hidden].Speed").Attr("value")
		portCfg.IngressRateLimit, _ = s.Find("input[type=hidden].ingressRate").Attr("value")
		portCfg.EgressRateLimit, _ = s.Find("input[type=hidden].egressRate").Attr("value")
		portCfg.FlowControl, _ = s.Find("input[type=hidden].flowCtr").Attr("value")
		portCfg.LinkSpeed, _ = s.Find("input[type=hidden].LinkedSpeed").Attr("value")
		portCfg.PortStatus = strings.TrimSpace(s.Find("span.pull-right").Text())
		ports = append(ports, portCfg)
	})

	return ports, nil
}

func findPortSettingsInGs316EPxHtml(reader io.Reader) (ports []PortSetting, err error) {

	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return ports, err
	}

	doc.Find("div.dashboard-port-status").Each(func(i int, s *goquery.Selection) {
		s.Find("span.port-number").Each(func(i int, selection *goquery.Selection) {
			ports = append(ports, PortSetting{})
		})

		s.Find("span.port-number").Each(func(i int, selection *goquery.Selection) {
			var id64, _ = strconv.ParseInt(strings.TrimSpace(selection.Text()), 10, 8)
			ports[i].Index = int8(id64)
		})
		s.Find("span.port-name span.name").Each(func(i int, selection *goquery.Selection) {
			ports[i].Name = strings.TrimSpace(selection.Text())
		})
		s.Find("p.speed-text").Each(func(i int, selection *goquery.Selection) {
			ports[i].Speed = strings.TrimSpace(selection.Text())
		})
		s.Find("p.ingress-text").Each(func(i int, selection *goquery.Selection) {
			ports[i].IngressRateLimit = strings.TrimSpace(selection.Text())
		})
		s.Find("p.egress-text").Each(func(i int, selection *goquery.Selection) {
			ports[i].EgressRateLimit = strings.TrimSpace(selection.Text())
		})
		s.Find("p.flow-text").Each(func(i int, selection *goquery.Selection) {
			ports[i].FlowControl = strings.TrimSpace(selection.Text())
		})
		s.Find("span.status-on-port").Each(func(i int, selection *goquery.Selection) {
			ports[i].PortStatus = strings.TrimSpace(selection.Text())
		})
		s.Find("p.link-speed-text").Each(func(i int, selection *goquery.Selection) {
			ports[i].LinkSpeed = strings.TrimSpace(selection.Text())
		})
	})

	return ports, nil
}
