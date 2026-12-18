package main

import (
	"testing"

	"github.com/corbym/gocrest/has"
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func TestDebugReportLoginPagesSkipLoginCgiOnGs308e(t *testing.T) {
	then.AssertThat(t, debugReportLoginPages(GS308E, "sw"), is.EqualTo([]string{"http://sw/", "http://sw/wmi/login", "http://sw/redirect.html"}))
	then.AssertThat(t, debugReportLoginPages("", "sw"), has.Length[string](4))
}

func TestDebugReportPages(t *testing.T) {
	gs308e := debugReportPages(GS308E, "sw")
	then.AssertThat(t, gs308e[0], is.EqualTo("http://sw/switch_info.htm"))
	then.AssertThat(t, gs308e, has.Length[string](11))

	then.AssertThat(t, debugReportPages(GS308EP, "sw"), has.Length[string](8))
	then.AssertThat(t, debugReportPages(GS316EP, "sw"), has.Length[string](7))
	then.AssertThat(t, debugReportPages("", "sw"), has.Length[string](15))
}
