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
			for _, alternative := range SplitTopLevel(rule.Selector) {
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
				inControl, underControl := false, false
				if selector, ok := parseComplex(alternative); ok {
					for at, part := range selector.parts[:len(selector.parts)-1] {
						if IsControl(ReadCompound(part, design)) {
							underControl = true
							inControl = inControl || at == len(selector.parts)-2 && selector.parts[at+1].joint == '>'
						}
					}
				}
				tag := tagPattern.FindString(LastCompound(alternative))
				if len(here) == 0 {
					continue
				}
				named = append(named, here...)
				for _, declaration := range rule.Declarations {
					specificity := AlternativeSpecificity(alternative, declaration.Value)
					if underControl && IsHeldByControl(declaration.Property, NormalizeValue(declaration.Value), inControl) || !(own && len(landed) == 0) && IsOwnedByDesign(declaration.Property, declaration.Value, specificity, tag, landed, design) {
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

// ReadCompound reads the tag and the design classes a compound names, those inside :is() and :where() among them, as IsControl takes them.
func ReadCompound(compound compoundSelector, design Design) (string, []string, Design) {
	tag, classes := "", []string{}
	for _, simple := range compound.simples {
		switch {
		case simple.kind == 't':
			tag = simple.name
		case simple.kind == 'c' && IsDesignClass(simple.name, design.Classes):
			classes = append(classes, simple.name)
		case simple.kind == 'p' && (simple.name == "is" || simple.name == "where"):
			for _, argument := range simple.args {
				_, inner, _ := ReadCompound(argument.parts[len(argument.parts)-1], design)
				classes = append(classes, inner...)
			}
		}
	}
	return tag, classes, design
}
