package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func max(a int, b int) int {
	if b > a {
		return b
	}
	return a
}

func suffixToLength(s string, length int) string {
	if len(s) < length {
		diff := length - len(s)
		return s + strings.Repeat(" ", diff)
	}
	return s
}

func parseFloat32(text string) float32 {
	i64, _ := strconv.ParseFloat(text, 32)
	return float32(i64)
}

func parseInt32(text string) int32 {
	i64, _ := strconv.ParseInt(text, 10, 32)
	return int32(i64)
}

func ensureModelIs30x(args *GlobalOptions, host string) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return err
	}
	if !isModel30x(model) {
		return errors.New("This command is not yet supported for your Netgear model. " +
			"You might want to support the project by creating an issue on Github")
	}
	return nil
}

func filter[T any](ss []T, test func(T) bool) (ret []T) {
	for _, s := range ss {
		if test(s) {
			ret = append(ret, s)
		}
	}
	return
}

// ensurePoeCommandsSupported rejects models without PoE
func ensurePoeCommandsSupported(args *GlobalOptions, host string) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return err
	}
	return checkPoeCommandsSupported(model)
}

func checkPoeCommandsSupported(model NetgearModel) error {
	if model == GS308E {
		return errors.New("the GS308E has no PoE")
	}
	if isClassicCgiUI(model) {
		return fmt.Errorf("the %s's web UI has no PoE settings", model)
	}
	return nil
}

// ensureModelServesCgiPages rejects models other than the GS305EP(P), GS308EP(P), GS105PE and GS305E, whose .cgi
// pages a command was built from
func ensureModelServesCgiPages(args *GlobalOptions, host string) error {
	model, _, err := readTokenAndModel2GlobalOptions(args, host)
	if err != nil {
		return err
	}
	if !isGs30xEP(model) && !isClassicCgiUI(model) {
		return fmt.Errorf("this command is not supported on the %s yet; it supports the GS305EP(P), GS308EP(P), GS105PE and GS305E", model)
	}
	return nil
}
