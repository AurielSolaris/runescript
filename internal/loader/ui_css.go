package loader

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type uiSelectorPart struct {
	tag, id string
	classes []string
}

type uiSelector struct {
	parts []uiSelectorPart
	score [3]int
}

type uiCSSRule struct {
	selector uiSelector
	values   map[string]string
}

var uiCSSName = regexp.MustCompile(`^[-_a-zA-Z][-_a-zA-Z0-9]*`)
var uiCSSInteger = regexp.MustCompile(`^[0-9]+$`)
var uiCSSPercent = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]{1,2})?|\.[0-9]{1,2})$`)

func stripUICSSComments(text string) (string, error) {
	var out strings.Builder
	for {
		before, after, ok := strings.Cut(text, "/*")
		out.WriteString(before)
		if !ok {
			return out.String(), nil
		}
		_, rest, closed := strings.Cut(after, "*/")
		if !closed {
			return "", fmt.Errorf("unterminated stylesheet comment")
		}
		out.WriteByte(' ')
		text = rest
	}
}

func parseUISelector(text string) (uiSelector, error) {
	var selector uiSelector
	for _, word := range strings.Fields(text) {
		part := uiSelectorPart{}
		if strings.HasPrefix(word, "*") {
			word = word[1:]
		} else if name := uiCSSName.FindString(word); name != "" {
			part.tag = name
			selector.score[2]++
			word = word[len(name):]
		}
		for len(word) > 0 {
			kind := word[0]
			name := uiCSSName.FindString(word[1:])
			if name == "" || (kind != '.' && kind != '#') || (kind == '#' && part.id != "") {
				return selector, fmt.Errorf("unsupported selector %q", text)
			}
			if kind == '#' {
				part.id = name
				selector.score[0]++
			} else {
				part.classes = append(part.classes, name)
				selector.score[1]++
			}
			word = word[len(name)+1:]
		}
		selector.parts = append(selector.parts, part)
	}
	if len(selector.parts) == 0 {
		return selector, fmt.Errorf("empty selector")
	}
	return selector, nil
}

func parseUIStylesheet(source string) ([]uiCSSRule, error) {
	text, err := stripUICSSComments(source)
	if err != nil {
		return nil, err
	}
	var rules []uiCSSRule
	for strings.TrimSpace(text) != "" {
		head, body, ok := strings.Cut(text, "{")
		if !ok {
			return nil, fmt.Errorf("expected '{' after selector %q", strings.TrimSpace(head))
		}
		declarations, rest, closed := strings.Cut(body, "}")
		if !closed {
			return nil, fmt.Errorf("expected '}' after selector %q", strings.TrimSpace(head))
		}
		values, err := parseUIDeclarations(declarations)
		if err != nil {
			return nil, err
		}
		for _, raw := range strings.Split(head, ",") {
			selector, err := parseUISelector(raw)
			if err != nil {
				return nil, err
			}
			rules = append(rules, uiCSSRule{selector: selector, values: values})
		}
		text = rest
	}
	return rules, nil
}

func parseUIDeclarations(text string) (map[string]string, error) {
	values := map[string]string{}
	for _, raw := range strings.Split(text, ";") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		name, value, ok := strings.Cut(raw, ":")
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.ToLower(strings.TrimSpace(value))
		if !ok || name == "" || value == "" {
			return nil, fmt.Errorf("expected 'property: value' in %q", strings.TrimSpace(raw))
		}
		if name == "background" {
			name = "background-color"
		}
		if err := validateUIProperty(name, value); err != nil {
			return nil, err
		}
		values[name] = value
	}
	return values, nil
}

func uiPixels(value string) (int, bool) {
	if value == "0" {
		return 0, true
	}
	number, ok := strings.CutSuffix(value, "px")
	if !ok || !uiCSSInteger.MatchString(number) {
		return 0, false
	}
	n, err := strconv.Atoi(number)
	return n, err == nil && n <= 32768
}

func uiPercent(value string) (int, bool) {
	number, ok := strings.CutSuffix(value, "%")
	if !ok || !uiCSSPercent.MatchString(number) {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(number, ".")
	if whole == "" {
		whole = "0"
	}
	ticks, err := strconv.Atoi(whole + (fraction + "00")[:2])
	return ticks, err == nil && ticks <= 10000
}

func uiColor(value string) ([4]int, bool) {
	color := [4]int{0, 0, 0, 255}
	switch value {
	case "transparent":
		return [4]int{}, true
	case "black":
		return color, true
	case "white":
		return [4]int{255, 255, 255, 255}, true
	}
	hex, ok := strings.CutPrefix(value, "#")
	if !ok || (len(hex) != 3 && len(hex) != 4 && len(hex) != 6 && len(hex) != 8) {
		return color, false
	}
	width := 2
	if len(hex) <= 4 {
		width = 1
	}
	for i := 0; i < len(hex)/width; i++ {
		digits := hex[i*width : (i+1)*width]
		if width == 1 {
			digits += digits
		}
		n, err := strconv.ParseUint(digits, 16, 8)
		if err != nil {
			return color, false
		}
		color[i] = int(n)
	}
	return color, true
}

func uiAlign(value string) (int, bool) {
	switch value {
	case "start", "flex-start":
		return 0, true
	case "center":
		return 1, true
	case "end", "flex-end":
		return 2, true
	}
	return 0, false
}

func validateUIProperty(name, value string) error {
	var valid bool
	switch name {
	case "width", "height":
		_, px := uiPixels(value)
		_, percent := uiPercent(value)
		valid = px || percent || value == "auto" || value == "fit-content"
	case "min-width", "min-height", "max-width", "max-height", "padding", "gap", "border-radius":
		_, valid = uiPixels(value)
	case "font-family":
		_, valid = uiFontFamily(value)
	case "font-size":
		size, ok := uiPixels(value)
		valid = ok && size > 0 && size <= 112
	case "justify-content", "align-items":
		_, valid = uiAlign(value)
	case "background-color", "color":
		_, valid = uiColor(value)
	case "flex-direction":
		valid = value == "row" || value == "column"
	case "flex-grow":
		valid = value == "0" || value == "1"
	case "display":
		valid = value == "flex"
	case "overflow":
		valid = value == "hidden" || value == "visible"
	default:
		return fmt.Errorf("unsupported rune:ui CSS property %q", name)
	}
	if !valid {
		return fmt.Errorf("unsupported value %q for rune:ui CSS property %q", value, name)
	}
	return nil
}

func uiFontFamily(value string) (monospace, ok bool) {
	switch strings.Trim(value, "\"'") {
	case "monospace", "jetbrains mono":
		return true, true
	case "sans-serif", "open sans":
		return false, true
	}
	return false, false
}
