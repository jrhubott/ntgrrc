package main

import (
	"errors"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// browserForm returns what a browser sends for a page's first form: its named, enabled inputs and selects, in
// page order, radio buttons and checkboxes only when checked. The older "Plus" web UIs differ between models in
// which fields their forms have and in what order, so writes start from the switch's own page.
// set gives fields their value, like a user or the page's scripts would; a field it names is sent even when the
// page has it disabled or unchecked. check names checkboxes to send as checked, with their value.
func browserForm(html string, set map[string]string, check ...string) ([]formField, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	form := doc.Find("form").First()
	if form.Length() == 0 {
		return nil, errors.New("form not found")
	}
	var fields []formField
	sent := map[string]bool{}
	form.Find("input, select").Each(func(_ int, element *goquery.Selection) {
		name, _ := element.Attr("name")
		if name == "" {
			return
		}
		inputType := strings.ToLower(element.AttrOr("type", "text"))
		if inputType == "button" || inputType == "submit" || inputType == "reset" || inputType == "image" {
			return
		}
		if value, isSet := set[name]; isSet {
			// a radio group's value is sent once, where its first button is
			if !sent[name] {
				fields = append(fields, formField{name, value})
				sent[name] = true
			}
			return
		}
		if _, disabled := element.Attr("disabled"); disabled {
			return
		}
		_, checked := element.Attr("checked")
		switch {
		case inputType == "checkbox" && slices.Contains(check, name):
			fields = append(fields, formField{name, element.AttrOr("value", "on")})
		case inputType == "radio" || inputType == "checkbox":
			if checked {
				fields = append(fields, formField{name, element.AttrOr("value", "on")})
			}
		case goquery.NodeName(element) == "select":
			fields = append(fields, formField{name, selectedOption(element)})
		default:
			fields = append(fields, formField{name, element.AttrOr("value", "")})
		}
	})
	return fields, nil
}

// formAction returns where a page's first form posts to
func formAction(html string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", err
	}
	action, exists := doc.Find("form").First().Attr("action")
	if !exists || action == "" {
		return "", errors.New("form action not found")
	}
	return strings.TrimPrefix(action, "/"), nil
}

// selectedOption returns the value of a select's selected option, or of its first, as a browser does
func selectedOption(sel *goquery.Selection) string {
	option := sel.Find("option[selected]").First()
	if option.Length() == 0 {
		option = sel.Find("option").First()
	}
	if value, exists := option.Attr("value"); exists {
		return value
	}
	return strings.TrimSpace(option.Text())
}
