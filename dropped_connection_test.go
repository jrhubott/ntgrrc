package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

// fakeDroppingGs305e is a GS305E with VLANs 1 and 20 that drops chosen POSTs, before or after acting on them.
// 8021qMembe works as on the real switch: a GET shows VLAN 1, and a POST naming the VLAN already shown saves the
// membership it carries, while naming another VLAN only shows that one.
type fakeDroppingGs305e struct {
	mutex      sync.Mutex
	members    map[int]string // VLAN ID -> membership digits as the GS305E has them: 1 untagged, 2 tagged, 3 not a member
	pvids      []int
	shown      int
	posts      int
	drop       func(post int) bool
	applyFirst bool // act on a dropped POST before dropping it
	server     *httptest.Server
}

func newFakeDroppingGs305e(t *testing.T, applyFirst bool, drop func(post int) bool) *fakeDroppingGs305e {
	delay := httpRetryDelay
	httpRetryDelay = 0
	fake := &fakeDroppingGs305e{
		members:    map[int]string{1: "11111", 20: "23323"},
		pvids:      []int{1, 1, 1, 1, 1},
		shown:      1,
		drop:       drop,
		applyFirst: applyFirst,
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(func() {
		fake.server.Close()
		httpRetryDelay = delay
	})
	return fake
}

func (fake *fakeDroppingGs305e) serve(w http.ResponseWriter, r *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	page := strings.Trim(r.URL.Path, "/")
	if r.Method == http.MethodPost {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		fake.posts++
		dropped := fake.drop(fake.posts)
		if !dropped || fake.applyFirst {
			fake.apply(page, form)
		}
		if dropped {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
	} else if page == "8021qMembe.cgi" {
		fake.shown = 1
	}
	fmt.Fprint(w, fake.page(page))
}

func (fake *fakeDroppingGs305e) apply(page string, form url.Values) {
	switch page {
	case "8021qMembe.cgi":
		vlanID, _ := strconv.Atoi(form.Get("VLAN_ID"))
		if vlanID == fake.shown {
			fake.members[vlanID] = form.Get("hiddenMem")
		}
		fake.shown = vlanID
	case "8021qCf.cgi":
		if form.Get("ACTION") == "Add" {
			vlanID, _ := strconv.Atoi(form.Get("ADD_VLANID"))
			fake.members[vlanID] = "33333"
		}
		for i, vlanID := range fake.vlanIDs() {
			if form.Get("ACTION") == "Delete" && form.Has(fmt.Sprintf("vlanck%d", i)) {
				delete(fake.members, vlanID)
			}
		}
	case "portPVID.cgi":
		for i := range fake.pvids {
			if form.Get(fmt.Sprintf("port%d", i+1)) == "checked" {
				fake.pvids[i], _ = strconv.Atoi(form.Get("pvid"))
			}
		}
	}
}

func (fake *fakeDroppingGs305e) vlanIDs() []int {
	var ids []int
	for id := range fake.members {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (fake *fakeDroppingGs305e) page(page string) string {
	var html strings.Builder
	html.WriteString(`<form action="` + page + `"><input type="hidden" id="hash" name="hash" value="1234">`)
	switch page {
	case "8021qCf.cgi":
		html.WriteString(`<input type="radio" name="status" value="Enable" checked><input type="text" name="ADD_VLANID" value=""><table>`)
		for i, id := range fake.vlanIDs() {
			fmt.Fprintf(&html, `<tr class="vlanID"><td><input type="checkbox" name="vlanck%d" value="%d"></td></tr>`, i, id)
		}
		html.WriteString(`</table><input type="hidden" name="ACTION" value="">`)
	case "8021qMembe.cgi":
		html.WriteString(`<select name="VLAN_ID">`)
		for _, id := range fake.vlanIDs() {
			selected := ""
			if id == fake.shown {
				selected = " selected"
			}
			fmt.Fprintf(&html, `<option value="%d"%s>%d</option>`, id, selected, id)
		}
		fmt.Fprintf(&html, `</select><input type="hidden" id="hiddenMem" name="hiddenMem" value="%s">`, fake.members[fake.shown])
	case "portPVID.cgi":
		html.WriteString(`<table>`)
		for i, pvid := range fake.pvids {
			fmt.Fprintf(&html, `<tr class="portID"><td></td><td>%d</td><td>%d</td></tr>`, i+1, pvid)
		}
		html.WriteString(`</table>`)
	}
	html.WriteString(`</form>`)
	return html.String()
}

func TestGs305eVlanCommandsSurviveADroppedPost(t *testing.T) {
	name := func(applyFirst bool) string {
		if applyFirst {
			return "after applying"
		}
		return "before applying"
	}
	commands := []struct {
		name    string
		run     func(args *GlobalOptions, host string) error
		members map[int]string
		pvids   []int
	}{
		{"settings", func(args *GlobalOptions, host string) error {
			return (&VlanSettingsCommand{Address: host}).Run(args)
		}, map[int]string{1: "11111", 20: "23323"}, []int{1, 1, 1, 1, 1}},
		{"add", func(args *GlobalOptions, host string) error {
			return (&VlanSetCommand{Address: host, VlanID: 10, Tagged: []int{1, 5}}).Run(args)
		}, map[int]string{1: "11111", 10: "23332", 20: "23323"}, []int{1, 1, 1, 1, 1}},
		{"change", func(args *GlobalOptions, host string) error {
			return (&VlanSetCommand{Address: host, VlanID: 20, Tagged: []int{5}}).Run(args)
		}, map[int]string{1: "11111", 20: "23322"}, []int{1, 1, 1, 1, 1}},
		{"pvid", func(args *GlobalOptions, host string) error {
			return (&VlanPvidCommand{Address: host, Ports: []int{4, 5}, Pvid: 20}).Run(args)
		}, map[int]string{1: "11111", 20: "23322"}, []int{1, 1, 1, 20, 20}},
		{"delete", func(args *GlobalOptions, host string) error {
			return (&VlanDeleteCommand{Address: host, VlanID: 20}).Run(args)
		}, map[int]string{1: "11111"}, []int{1, 1, 1, 1, 1}},
	}
	for _, command := range commands {
		for _, applyFirst := range []bool{false, true} {
			run := func(t *testing.T, drop func(int) bool) *fakeDroppingGs305e {
				fake := newFakeDroppingGs305e(t, applyFirst, drop)
				if command.name == "pvid" {
					fake.members[20] = "23322"
				}
				host := strings.TrimPrefix(fake.server.URL, "http://")
				args := loggedInArgs(t, GS305E, host)
				args.OutputFormat = JsonFormat
				then.AssertThat(t, command.run(args, host), is.Nil())
				then.AssertThat(t, fake.members, is.EqualTo(command.members))
				then.AssertThat(t, fake.pvids, is.EqualTo(command.pvids))
				return fake
			}
			posts := run(t, func(int) bool { return false }).posts
			for dropped := 1; dropped <= posts; dropped++ {
				t.Run(fmt.Sprintf("%s, POST %d dropped %s", command.name, dropped, name(applyFirst)), func(t *testing.T) {
					run(t, func(post int) bool { return post == dropped })
				})
			}
			t.Run(fmt.Sprintf("%s, any two POSTs dropped %s", command.name, name(applyFirst)), func(t *testing.T) {
				for first := 1; first <= posts; first++ {
					for second := first + 1; second <= posts+6; second++ {
						run(t, func(post int) bool { return post == first || post == second })
					}
				}
			})
		}
	}
}

func TestSendChangeGivesUp(t *testing.T) {
	delay := httpRetryDelay
	httpRetryDelay = 0
	defer func() { httpRetryDelay = delay }()
	sent := 0

	err := sendChange(&GlobalOptions{}, func() error { sent++; return io.EOF }, func() (bool, error) { return true, nil })

	then.AssertThat(t, err, is.EqualTo(io.EOF))
	then.AssertThat(t, sent, is.EqualTo(1+httpPostRetries))
}

func TestSendChangeDoesNotResendOtherErrors(t *testing.T) {
	sent := 0
	rejected := fmt.Errorf("the switch rejected the change")

	err := sendChange(&GlobalOptions{}, func() error { sent++; return rejected }, func() (bool, error) { return true, nil })

	then.AssertThat(t, err, is.EqualTo(rejected))
	then.AssertThat(t, sent, is.EqualTo(1))
}
