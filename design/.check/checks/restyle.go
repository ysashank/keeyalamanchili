package main

import (
	"fmt"
	"sort"
	"strings"
)

func CheckRestyle(productDirectory, designDirectory string, exclusions []string) ([]string, error) {
	design, err := ReadDesign(designDirectory)
	if err != nil {
		return nil, err
	}
	var problems []string
	err = WalkFiles(productDirectory, exclusions, map[string]bool{".css": true, ".html": true, ".tmpl": true}, func(relative, extension, text string) {
		for _, rule := range ReadStyleRules(text, extension) {
			var named, drawn []string
			for _, alternative := range strings.Split(rule.Selector, ",") {
				var here, landed []string
				for _, match := range classSelectorPattern.FindAllStringSubmatch(alternative, -1) {
					if IsDesignClass(match[1], design.Classes) {
						here = append(here, "."+match[1])
					}
				}
				own := false
				for _, target := range FindTargets(LastCompound(alternative)) {
					if IsDesignClass(target, design.Classes) {
						landed = append(landed, target)
					} else {
						own = true
					}
				}
				tag := tagPattern.FindString(LastCompound(alternative))
				if len(here) == 0 || own && len(landed) == 0 {
					continue
				}
				named = append(named, here...)
				for _, declaration := range rule.Declarations {
					if IsOwnedByDesign(declaration.Property, declaration.Value, tag, landed, design) {
						drawn = append(drawn, declaration.Property)
					}
				}
			}
			if len(drawn) > 0 {
				problems = append(problems, fmt.Sprintf("%s:%d: sets %s on %s, which the design system owns: %s; change its look there", relative, rule.Line, strings.Join(Deduplicate(drawn), ", "), strings.Join(Deduplicate(named), ", "), layoutOnly))
			}
		}
	})
	sort.Strings(problems)
	return problems, err
}
