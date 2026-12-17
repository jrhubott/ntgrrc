package main

import (
	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
	"testing"
)

func TestSuffixToLength(t *testing.T) {
	s := suffixToLength("123", 5)
	then.AssertThat(t, s, is.EqualTo("123  "))

	s = suffixToLength("12345", 5)
	then.AssertThat(t, s, is.EqualTo("12345"))

	s = suffixToLength("12345", 3)
	then.AssertThat(t, s, is.EqualTo("12345"))
}

func TestCheckPortAndPoeCommandsSupported(t *testing.T) {
	then.AssertThat(t, checkPortAndPoeCommandsSupported(GS308EP), is.Nil())
	then.AssertThat(t, checkPortAndPoeCommandsSupported(GS30xEPx), is.Nil())
	then.AssertThat(t, checkPortAndPoeCommandsSupported(GS316EP), is.Nil())
	then.AssertThat(t, checkPortAndPoeCommandsSupported(GS308E).Error(), is.EqualTo("the poe and port commands are not supported on the GS308E yet"))
}
