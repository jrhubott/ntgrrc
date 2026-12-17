package main

import (
	"strings"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestFindPortStatisticsInHtml(t *testing.T) {
	var tests = []struct {
		model string
		ports int
	}{
		{"GS305EP", 5},
		{"GS308EP", 8},
	}
	for _, test := range tests {
		t.Run(test.model, func(t *testing.T) {
			statistics, err := findPortStatisticsInHtml(strings.NewReader(loadTestFile(test.model, "portStatistics.cgi.html")))

			then.AssertThat(t, err, is.Nil())
			then.AssertThat(t, len(statistics), is.EqualTo(test.ports))
			for i, port := range statistics {
				then.AssertThat(t, port.Index, is.EqualTo(i+1))
			}
		})
	}
}

func TestFindPortStatisticsInHtmlJoinsUpperAndLowerBits(t *testing.T) {
	statistics, err := findPortStatisticsInHtml(strings.NewReader(loadTestFile("GS308EP", "portStatistics.cgi.html")))

	then.AssertThat(t, err, is.Nil())
	// port 1's inputs: 35, 2353374162 | 285, 1296088222 | 0, 0
	then.AssertThat(t, statistics[0], is.EqualTo(PortStatistics{
		Index:         1,
		BytesReceived: 35<<32 + 2353374162,
		BytesSent:     285<<32 + 1296088222,
		CrcErrors:     0,
	}))
}

func TestFindPortStatisticsInHtmlRejectsMissingCounters(t *testing.T) {
	page := `<ul class='statistic-ul'><li><span>ml578</span></li><li><span>1</span></li>` +
		`<input type="hidden" value="1"><input type="hidden" value="2"></ul>`

	_, err := findPortStatisticsInHtml(strings.NewReader(page))

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestFindPortStatisticsInHtmlRejectsOtherPages(t *testing.T) {
	_, err := findPortStatisticsInHtml(strings.NewReader(loadTestFile("GS308EP", "vlan.cgi.html")))

	then.AssertThat(t, err, is.Not(is.Nil()))
}
