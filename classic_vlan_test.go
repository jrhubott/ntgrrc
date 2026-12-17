package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/has"
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestBrowserFormSendsWhatTheBrowserSends(t *testing.T) {
	page := `<form action="/x.cgi">
		<input type="radio" name="status" value="Disable" disabled checked><input type="radio" name="status" value="Enable" disabled>
		<input type="text" name="ADD_VLANID" value="">
		<input type="checkbox" name="checkALL" value="notchecked"><input type="checkbox" name="vlanck0" value="7">
		<select name="mode"><option value="a">A<option value="b" selected>B</select>
		<input type="hidden" name="err_msg" value="" disabled>
		<input type="button" name="btn" value="Apply">
		<input type="hidden" name="ACTION" value="">
	</form>`

	fields, err := browserForm(page, nil)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(fields), is.EqualTo("ADD_VLANID=&mode=b&ACTION="))

	fields, err = browserForm(page, map[string]string{"status": "Enable", "ACTION": "Delete"}, "vlanck0")
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(fields), is.EqualTo("status=Enable&ADD_VLANID=&vlanck0=7&mode=b&ACTION=Delete"))

	action, err := formAction(page)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, action, is.EqualTo("x.cgi"))
}

// the GS308E's requests are the ones it was tested with, before they were built from its page
func TestGs308eVlanFormsFromItsPage(t *testing.T) {
	state := vlanPageState{Gs308eVlanPage: loadTestFile("GS308E", "8021qCf_enabled.htm.html")}

	add, err := browserForm(state.Gs308eVlanPage, map[string]string{"status": "Enable", "ADD_VLANID": "5", "ACTION": "Add"})
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(add), is.EqualTo("status=Enable&hiddVlan=&ADD_VLANID=5&vlanNum=1&hash=14864&ACTION=Add"))

	del, err := browserForm(state.Gs308eVlanPage, map[string]string{"status": "Enable", "ADD_VLANID": "", "ACTION": "Delete"}, "vlanck0")
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(del), is.EqualTo("status=Enable&hiddVlan=&ADD_VLANID=&vlanNum=1&vlanck0=1&hash=14864&ACTION=Delete"))

	membership, err := findGs308eMembershipInHtml(loadTestFile("GS308E", "8021qMembe_vlan1.htm.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, membership.HasHiddenVlanID, is.True())
	then.AssertThat(t, encodeForm(membership.form(2, membership.Members)), has.Prefix("VLAN_ID=2&VLAN_ID_HD=1&"))
}

func TestGs305eVlanFormsFromItsPage(t *testing.T) {
	page := loadTestFile("GS305E", "8021qCf_enabled.cgi.html")

	add, err := browserForm(page, map[string]string{"status": "Enable", "ADD_VLANID": "5", "ACTION": "Add"})
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(add), is.EqualTo("status=Enable&ADD_VLANID=5&vlanNum=1&hash=1234&ACTION=Add"))

	del, err := browserForm(page, map[string]string{"status": "Enable", "ADD_VLANID": "", "ACTION": "Delete"}, "vlanck0")
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, encodeForm(del), is.EqualTo("status=Enable&ADD_VLANID=&vlanck0=1&vlanNum=1&hash=1234&ACTION=Delete"))

	membership, err := findGs308eMembershipInHtml(loadTestFile("GS305E", "8021qMembe_enabled.cgi.html"))
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, membership, is.EqualTo(gs308eMembership{Hash: "1234", VlanID: 1, Members: "11111"}))
	then.AssertThat(t, encodeForm(membership.form(2, membership.Members)), is.EqualTo("VLAN_ID=2&hash=1234&hiddenMem=11111"))
}

func TestGs308eVlanModePages(t *testing.T) {
	then.AssertThat(t, gs308eVlanModePage(VlanModeAdvanced8021Q), is.EqualTo("8021qCf.htm"))
	then.AssertThat(t, gs308eVlanModePage(VlanModeBasic8021Q), is.EqualTo("8021qBasic.htm"))
	then.AssertThat(t, classicPlusPage(GS305E, gs308eVlanModePage(VlanModeBasicPortBased)), is.EqualTo("portBasedBasic.cgi"))
}

// fakeGs305eVlanModes serves the GS305E's VLAN pages and turns a mode on or off when its page's form is posted
type fakeGs305eVlanModes struct {
	mutex   sync.Mutex
	enabled map[string]bool // mode page (without .cgi) -> on
	posts   []string
	server  *httptest.Server
}

func newFakeGs305eVlanModes(t *testing.T, enabled ...string) *fakeGs305eVlanModes {
	fake := &fakeGs305eVlanModes{enabled: map[string]bool{}}
	for _, page := range enabled {
		fake.enabled[page] = true
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		page := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".cgi")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			fake.posts = append(fake.posts, page+".cgi "+string(body))
			form, _ := url.ParseQuery(string(body))
			fake.enabled[page] = form.Get("status") == "Enable"
		}
		_, _ = w.Write([]byte(fake.page(page)))
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeGs305eVlanModes) page(page string) string {
	switch page {
	case "8021qCf":
		if fake.enabled[page] {
			return loadTestFile("GS305E", "8021qCf_enabled.cgi.html")
		}
		return loadTestFile("GS305E", "8021qCf.cgi.html")
	case "8021qMembe", "portPVID":
		return loadTestFile("GS305E", page+"_enabled.cgi.html")
	}
	html := loadTestFile("GS305E", page+".cgi.html")
	if fake.enabled[page] {
		html = strings.Replace(html, "value='Disable' name='status' checked/>", "value='Disable' name='status' />", 1)
		html = strings.Replace(html, "value='Enable' name='status' />", "value='Enable' name='status' checked/>", 1)
	}
	return html
}

func TestGs305eVlanModeEnablesAdvanced8021Q(t *testing.T) {
	fake := newFakeGs305eVlanModes(t)
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat

	err := (&VlanModeCommand{Address: host, Mode: "advanced-8021q"}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.posts, is.EqualTo([]string{"8021qCf.cgi status=Enable&hash=1234&ACTION="}))
}

func TestGs305eVlanModeLeavesTheCurrentModeFirst(t *testing.T) {
	fake := newFakeGs305eVlanModes(t, "8021qBasic")
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat

	err := (&VlanModeCommand{Address: host, Mode: "advanced-8021q"}).Run(args)
	then.AssertThat(t, err.Error(), is.StringContaining("pass --erase-vlan-config"))
	then.AssertThat(t, len(fake.posts), is.EqualTo(0))

	err = (&VlanModeCommand{Address: host, Mode: "advanced-8021q", EraseVlanConfig: true}).Run(args)
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.posts, is.EqualTo([]string{
		"8021qBasic.cgi status=Disable&hash=1234",
		"8021qCf.cgi status=Enable&hash=1234&ACTION=",
	}))
}

func TestGs305eVlanModeDisables(t *testing.T) {
	fake := newFakeGs305eVlanModes(t, "8021qCf")
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)
	args.OutputFormat = JsonFormat

	err := (&VlanModeCommand{Address: host, Mode: "disabled", EraseVlanConfig: true}).Run(args)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, fake.posts, is.EqualTo([]string{"8021qCf.cgi status=Disable&ADD_VLANID=&vlanNum=1&hash=1234&ACTION="}))
}

func TestGs305eVlanSettingsReadsMembershipFromTheDropDown(t *testing.T) {
	fake := newFakeGs305eVlanModes(t, "8021qCf")
	host := strings.TrimPrefix(fake.server.URL, "http://")
	args := loggedInArgs(t, GS305E, host)

	state, err := requestVlanPage(args, host)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, state.Config.Mode, is.EqualTo(VlanModeAdvanced8021Q))
	then.AssertThat(t, len(state.Config.Vlans), is.EqualTo(1))
}
