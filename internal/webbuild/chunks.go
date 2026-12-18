package webbuild

import (
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Extracted rules use disjoint data-runescript-style selectors. They can
// be grouped by their exact consumer set without changing the cascade.
// Authored stylesheets keep their manifest order.
func splitStyles(stage string, pages []*pageBuild, assets map[string]bool) error {
	owners := map[string][]int{}
	for i, p := range pages {
		for _, rule := range p.output.CSSRules {
			owners[rule] = append(owners[rule], i)
		}
	}
	groups := map[string][]string{}
	for rule, ids := range owners {
		key := fmt.Sprint(ids)
		groups[key] = append(groups[key], rule)
	}
	var keys []string
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		rules := groups[key]
		slices.Sort(rules)
		data := []byte(strings.Join(rules, ""))
		sum := sha256.Sum256(data)
		name := path.Join(generated, fmt.Sprintf("styles-%x.css", sum[:12]))
		if err := writeAsset(stage, name, data, assets); err != nil {
			return err
		}
		for _, i := range owners[rules[0]] {
			pages[i].styles = append(pages[i].styles, name)
		}
	}
	return nil
}
