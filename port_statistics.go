package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type PortStatisticsCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

type PortStatistics struct {
	Index         int
	BytesReceived uint64
	BytesSent     uint64
	CrcErrors     uint64
}

func (cmd *PortStatisticsCommand) Run(args *GlobalOptions) error {
	err := ensureModelIs30x(args, cmd.Address)
	if err != nil {
		return err
	}
	statistics, err := requestPortStatistics(args, cmd.Address)
	if err != nil {
		return err
	}
	header, content := portStatisticsTable(statistics)
	printTable(args.OutputFormat, "port_statistics", header, content)
	return nil
}

// requestPortStatistics reads the port counters; the model must have been checked with ensureModelIs30x
func requestPortStatistics(args *GlobalOptions, host string) ([]PortStatistics, error) {
	if isClassicPlusUI(args.model) {
		page, err := requestGs308ePage(args, host, "portStats.htm")
		if err != nil {
			return nil, err
		}
		if args.model == GS308E {
			return findGs308ePortStatisticsInHtml(strings.NewReader(page))
		}
		return findClassicPortStatisticsInHtml(strings.NewReader(page))
	}
	page, err := requestLoggedInPage(args, host, "portStatistics.cgi")
	if err != nil {
		return nil, err
	}
	return findPortStatisticsInHtml(strings.NewReader(page))
}

// portStatisticsCounters is how many counters portStatistics.cgi has per port: bytes received, bytes sent and
// CRC error packets
const portStatisticsCounters = 3

// findPortStatisticsInHtml reads the GS30xEP's portStatistics.cgi: a list item per port, followed by hidden inputs
// that hold each counter as two numbers, the upper and the lower 32 bits
func findPortStatisticsInHtml(reader io.Reader) ([]PortStatistics, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, err
	}
	list := doc.Find("ul.statistic-ul")
	if list.Length() == 0 {
		return nil, errors.New("port statistics not found in portStatistics.cgi. An element ul.statistic-ul is expected")
	}
	items := list.Find("li").Slice(1, goquery.ToEnd) // the first item holds the column titles
	values := list.Find("input[type=hidden]").Map(func(_ int, input *goquery.Selection) string {
		return input.AttrOr("value", "")
	})
	if len(values) != items.Length()*portStatisticsCounters*2 {
		return nil, fmt.Errorf("portStatistics.cgi has %d counter values for %d ports; expected %d per port",
			len(values), items.Length(), portStatisticsCounters*2)
	}

	statistics := make([]PortStatistics, items.Length())
	for i := range statistics {
		port, err := strconv.Atoi(strings.TrimSpace(items.Eq(i).Find("span").First().Text()))
		if err != nil {
			return nil, fmt.Errorf("unexpected port number in portStatistics.cgi: %w", err)
		}
		counters := make([]uint64, portStatisticsCounters)
		for c := range counters {
			offset := (i*portStatisticsCounters + c) * 2
			counters[c], err = joinCounter(values[offset], values[offset+1])
			if err != nil {
				return nil, err
			}
		}
		statistics[i] = PortStatistics{Index: port, BytesReceived: counters[0], BytesSent: counters[1], CrcErrors: counters[2]}
	}
	return statistics, nil
}

// findClassicPortStatisticsInHtml reads the GS105PE's and GS305E's portStatistics.cgi: a table row per port, with the port
// number in the first cell, followed by hidden inputs that hold each counter as its upper and lower 32 bits
func findClassicPortStatisticsInHtml(reader io.Reader) ([]PortStatistics, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, err
	}
	rows := doc.Find("tr.portID")
	if rows.Length() == 0 {
		return nil, errors.New("port statistics not found in portStatistics.cgi. Table rows with class portID are expected")
	}
	statistics := make([]PortStatistics, 0, rows.Length())
	var parseErr error
	rows.EachWithBreak(func(_ int, row *goquery.Selection) bool {
		port, err := strconv.Atoi(strings.TrimSpace(row.Find("td").First().Text()))
		if err != nil {
			parseErr = fmt.Errorf("unexpected port number in portStatistics.cgi: %w", err)
			return false
		}
		values := row.Find("input[type=hidden]").Map(func(_ int, input *goquery.Selection) string {
			return input.AttrOr("value", "")
		})
		if len(values) != portStatisticsCounters*2 {
			parseErr = fmt.Errorf("portStatistics.cgi has %d counter values for port %d; expected %d", len(values), port, portStatisticsCounters*2)
			return false
		}
		counters := make([]uint64, portStatisticsCounters)
		for c := range counters {
			if counters[c], err = joinCounter(values[c*2], values[c*2+1]); err != nil {
				parseErr = err
				return false
			}
		}
		statistics = append(statistics, PortStatistics{Index: port, BytesReceived: counters[0], BytesSent: counters[1], CrcErrors: counters[2]})
		return true
	})
	return statistics, parseErr
}

// findGs308ePortStatisticsInHtml reads the GS308E's portStats.htm: a row per port, followed by hidden inputs that
// hold each counter as one hexadecimal 32-bit number
func findGs308ePortStatisticsInHtml(reader io.Reader) ([]PortStatistics, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, err
	}
	rows := doc.Find("tr.portID")
	if rows.Length() == 0 {
		return nil, errors.New("port statistics not found in portStats.htm. Table rows with class portID are expected")
	}
	statistics := make([]PortStatistics, 0, rows.Length())
	var parseErr error
	rows.EachWithBreak(func(_ int, row *goquery.Selection) bool {
		port, err := strconv.Atoi(strings.TrimSpace(row.Find("td").First().Text()))
		if err != nil {
			parseErr = fmt.Errorf("unexpected port number in portStats.htm: %w", err)
			return false
		}
		var counters [portStatisticsCounters]uint64
		for c, name := range [portStatisticsCounters]string{"rxPkt", "txpkt", "crcPkt"} {
			value := row.Find(fmt.Sprintf("input[name='%s']", name)).AttrOr("value", "")
			if counters[c], err = strconv.ParseUint(value, 16, 32); err != nil {
				parseErr = fmt.Errorf("unexpected %s value for port %d in portStats.htm: %w", name, port, err)
				return false
			}
		}
		statistics = append(statistics, PortStatistics{Index: port, BytesReceived: counters[0], BytesSent: counters[1], CrcErrors: counters[2]})
		return true
	})
	return statistics, parseErr
}

// joinCounter combines the upper and lower 32 bits of a counter
func joinCounter(upper string, lower string) (uint64, error) {
	high, err := strconv.ParseUint(upper, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("unexpected counter value in portStatistics.cgi: %w", err)
	}
	low, err := strconv.ParseUint(lower, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("unexpected counter value in portStatistics.cgi: %w", err)
	}
	return high<<32 | low, nil
}

func portStatisticsTable(statistics []PortStatistics) ([]string, [][]string) {
	header := []string{"Port ID", "Bytes Received", "Bytes Sent", "CRC Error Packets"}
	content := make([][]string, len(statistics))
	for i, port := range statistics {
		content[i] = []string{
			strconv.Itoa(port.Index),
			strconv.FormatUint(port.BytesReceived, 10),
			strconv.FormatUint(port.BytesSent, 10),
			strconv.FormatUint(port.CrcErrors, 10),
		}
	}
	return header, content
}
