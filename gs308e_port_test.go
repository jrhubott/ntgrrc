package main

import (
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func gs308eTestPortSettings(t *testing.T) []PortSetting {
	settings, hash, err := findGs308ePortStatusInHtml(loadTestFile("GS308E", "status.htm.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, hash, is.EqualTo("14864"))
	var rateHash string
	err = findGs308eRateLimitsInHtml(loadTestFile("GS308E", "rateLimit.htm.html"), settings, &rateHash)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, rateHash, is.EqualTo("30148"))
	return settings
}

func TestFindGs308ePortSettingsInHtml(t *testing.T) {
	settings := gs308eTestPortSettings(t)

	then.AssertThat(t, len(settings), is.EqualTo(8))
	then.AssertThat(t, settings[0], is.EqualTo(PortSetting{Index: 1, Speed: "1", IngressRateLimit: "1", EgressRateLimit: "1",
		FlowControl: "2", LinkSpeed: "1000M", PortStatus: "Up"}))
	then.AssertThat(t, settings[1].PortStatus, is.EqualTo("Down"))
	then.AssertThat(t, settings[1].LinkSpeed, is.EqualTo("No Speed"))
}

func TestFindGs308eRateLimitsInHtmlRejectsPortCountMismatch(t *testing.T) {
	var hash string
	err := findGs308eRateLimitsInHtml(loadTestFile("GS308E", "rateLimit.htm.html"), make([]PortSetting, 5), &hash)

	then.AssertThat(t, err.Error(), is.EqualTo("found 8 ports, but the port status page has 5"))
}

func planTestPortSet(model NetgearModel, portSet PortSetCommand, settings []PortSetting) ([]portPlan, error) {
	request, err := portSet.canonical()
	if err != nil {
		return nil, err
	}
	return planPortSet(model, request, settings)
}

func TestPlanPortSetGs308e(t *testing.T) {
	settings := gs308eTestPortSettings(t)

	plans, err := planTestPortSet(GS308E, PortSetCommand{Ports: []int{8}, Speed: "100m FULL", IngressRateLimit: "No Limit"}, settings)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(1))
	then.AssertThat(t, plans[0].Target.Speed, is.EqualTo("100M full"))
	then.AssertThat(t, plans[0].Target.FlowControl, is.EqualTo("Off"))
	then.AssertThat(t, describePortChanges(plans[0].Port, plans[0].Changes), is.EqualTo("port 8: speed Auto -> 100M full"))
}

func TestPlanPortSetGs308eUnchanged(t *testing.T) {
	plans, err := planTestPortSet(GS308E, PortSetCommand{Ports: []int{8}, Speed: "Auto", FlowControl: "off"}, gs308eTestPortSettings(t))

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, len(plans), is.EqualTo(0))
}

func TestPlanPortSetGs308eRejects(t *testing.T) {
	settings := gs308eTestPortSettings(t)
	name := "x"
	tests := []struct {
		portSet PortSetCommand
		message string
	}{
		{PortSetCommand{Ports: []int{8}, Name: &name}, "the GS308E has no port names; leave out --name"},
		{PortSetCommand{Ports: []int{9}, Speed: "Auto"}, "given port id 9, doesn't fit in range 1..8"},
		{PortSetCommand{Ports: []int{8}, Speed: "1000M"}, "port speed could not be set. Accepted values are: " + valuesAsString(portSpeedMap)},
		{PortSetCommand{Ports: []int{1, 2, 3, 4, 5, 6, 7, 8}, Speed: "Disable"}, "all ports can't be disabled at the same time; keep at least one port enabled"},
	}
	for _, test := range tests {
		_, err := planTestPortSet(GS308E, test.portSet, settings)
		then.AssertThat(t, err.Error(), is.EqualTo(test.message))
	}
}
