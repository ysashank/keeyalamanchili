package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var symbolPattern = regexp.MustCompile(`<symbol id="([^"]+)"`)

var bemPattern = regexp.MustCompile(`\.([a-z][a-z0-9]*(?:(?:--|__|-)[a-z0-9]+)*(?:__|--)[a-z0-9-]+)`)
var attributeBracketPattern = regexp.MustCompile(`\[[^\]]*\]`)

type Design struct {
	Classes    map[string]bool
	Symbols    map[string]bool
	Contexts   map[string]map[string]bool
	FreeParts  map[string]bool
	Properties map[string]bool
	Sizes      map[string]map[string]int
	Sets       map[string]map[string]int
	Holds      map[string]map[string]int
	Drawn      []DrawnRule
	Restates   map[string]bool
}

// Sets holds, per class, the least specificity of the design rules that set each property on it, in any state; Holds the same for the rules that set it always.

// DrawnRule is a design rule that styles an element by its place under a design class, not by a class of its own: the look and token sizes it owns there.
type DrawnRule struct {
	Selector complexSelector
	Owned    []string
}

// How the design sizes an element on an axis: fixed from a token, clamped there with equal min- and max-, a token floor, or from its content; none of them is open. Exact marks a rule that names the axis itself, so a modifier's own size replaces its block's; inline marks a width an inline box takes from its content.
const (
	sizeContent = 1 << iota
	sizeFloor
	sizeFixed
	sizeClamped
	sizeExact
	sizeInline
)

// Lower keeps in levels the least specificity seen for a class and property.
func Lower(levels map[string]map[string]int, class, property string, specificity int) {
	if levels[class] == nil {
		levels[class] = map[string]int{}
	}
	if least, found := levels[class][property]; !found || specificity < least {
		levels[class][property] = specificity
	}
}

// SizeOf is how the design sizes an element of tag carrying class on axis; a tag's own rule speaks before the class's.
func (design Design) SizeOf(tag, class, axis string) int {
	for _, key := range []string{tag + "." + class, "." + class} {
		if state, found := design.Sizes[key][axis]; found {
			return state
		}
	}
	return 0
}

func ReadDesign(directory string) (Design, error) {
	components, err := os.ReadFile(filepath.Join(directory, "components.css"))
	if err != nil {
		return Design{}, err
	}
	icons, err := os.ReadFile(filepath.Join(directory, "icons.svg"))
	if err != nil {
		return Design{}, err
	}
	design := Design{CollectSelectorClasses(string(components)), map[string]bool{}, map[string]map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]map[string]int{}, map[string]map[string]int{}, map[string]map[string]int{}, nil, map[string]bool{}}
	for _, match := range propertyDefinitionPattern.FindAllStringSubmatch(string(components), -1) {
		design.Properties[match[1]] = true
	}
	for _, match := range symbolPattern.FindAllStringSubmatch(string(icons), -1) {
		design.Symbols[match[1]] = true
	}
	for _, rule := range ParseStyleRules(string(components), 1) {
		values := map[string]string{}
		var properties, owned []string
		for _, declaration := range rule.Declarations {
			value := strings.TrimSpace(declaration.Value)
			values[declaration.Property] = value
			properties = append(properties, declaration.Property)
			if !IsLayout(declaration.Property, design.Properties) || sizeAxes[declaration.Property] != "" && strings.Contains(value, "var(--") {
				owned = append(owned, declaration.Property)
			}
		}
		for _, alternative := range SplitTopLevel(rule.Selector) {
			selector, ok := parseComplex(alternative)
			if strings.HasPrefix(rule.Selector, "@") || !ok {
				continue
			}
			for _, declaration := range rule.Declarations {
				if len(rule.Contexts) == 0 {
					design.Restates[RestateKey(alternative, declaration.Property, declaration.Value)] = true
				}
			}
			targets := FindTargets(LastCompound(alternative))
			for _, target := range targets {
				always := len(rule.Contexts) == 0 && strings.TrimSpace(alternative) == "."+target
				for _, property := range properties {
					Lower(design.Sets, target, property, selector.specificity)
					if always {
						Lower(design.Holds, target, property, selector.specificity)
					}
				}
			}
			if len(targets) == 0 && len(owned) > 0 && classSelectorPattern.MatchString(attributeBracketPattern.ReplaceAllString(alternative, "")) {
				design.Drawn = append(design.Drawn, DrawnRule{DropPseudoElements(selector), owned})
			}
		}
		for _, axis := range []string{"width", "height"} {
			logical := map[string]string{"width": "inline-size", "height": "block-size"}[axis]
			exact, set := values[axis]
			if !set {
				exact, set = values[logical]
			}
			minimum := values["min-"+axis]
			if minimum == "" {
				minimum = values["min-"+logical]
			}
			inline := axis == "width" && !set && strings.HasPrefix(values["display"], "inline-")
			if !set && !sizeTokenPattern.MatchString(minimum) && !inline {
				continue
			}
			state := 0
			if values[axis] != "" || values[logical] != "" {
				state = sizeExact
			}
			if inline {
				state |= sizeInline
			}
			switch {
			case strings.Contains(exact, "var(--") || axis == "height" && strings.HasSuffix(exact, "-content"):
				state |= sizeFixed
				if minimum == exact && (values["max-"+axis] == exact || values["max-"+logical] == exact) {
					state |= sizeClamped
				}
			case strings.HasSuffix(exact, "-content"):
				state |= sizeContent
			}
			if sizeTokenPattern.MatchString(minimum) {
				state |= sizeFloor
			}
			for _, alternative := range SplitTopLevel(rule.Selector) {
				alternative = strings.TrimSpace(alternative)
				if strings.Contains(alternative, "::") || combinatorPattern.MatchString(parenthesesPattern.ReplaceAllString(alternative, "()")) {
					continue
				}
				tag := tagPattern.FindString(alternative)
				for _, target := range FindTargets(alternative) {
					if strings.HasPrefix(target, "#") {
						continue
					}
					key := tag + "." + target
					if design.Sizes[key] == nil {
						design.Sizes[key] = map[string]int{}
					}
					design.Sizes[key][axis] |= state
				}
			}
		}
		for _, alternative := range SplitTopLevel(rule.Selector) {
			matches := classSelectorPattern.FindAllStringSubmatch(alternative, -1)
			free := strings.ContainsAny(attributeBracketPattern.ReplaceAllString(alternative, ""), "+~")
			for index, match := range matches {
				if !strings.Contains(match[1], "__") {
					continue
				}
				design.FreeParts[match[1]] = design.FreeParts[match[1]] || free
				for _, before := range matches[:index] {
					if design.Contexts[match[1]] == nil {
						design.Contexts[match[1]] = map[string]bool{}
					}
					design.Contexts[match[1]][before[1]] = true
				}
			}
		}
	}
	for _, name := range []string{"readme.md", filepath.Join("skill", "readme.md"), "behaviors.js", "document.js"} {
		if text, err := os.ReadFile(filepath.Join(directory, name)); err == nil {
			for _, match := range bemPattern.FindAllStringSubmatch(string(text), -1) {
				design.Classes[match[1]] = true
			}
		}
	}
	return design, nil
}

func CheckClasses(root, designDirectory string, exclusions []string) ([]string, error) {
	design, err := ReadDesign(designDirectory)
	if err != nil {
		return nil, err
	}
	var problems []string
	err = WalkFiles(root, exclusions, markupExtensions, func(relative, extension, text string) {
		problems = append(problems, ReportFindings(relative, FindClassProblems(ParseMarkup(text, extension), design))...)
	})
	return problems, err
}

func FindClassProblems(markup *Markup, design Design) []Finding {
	designClasses := design.Classes
	var findings []Finding
	for _, element := range markup.Elements {
		for _, class := range element.Classes {
			base, _, _ := strings.Cut(class, "--")
			block, _, part := strings.Cut(base, "__")
			switch {
			case designClasses[class]:
			case !designClasses[block]:
			case part && !designClasses[base]:
				findings = append(findings, Finding{element.Line, fmt.Sprintf("class %s: %s is not a part of .%s: closed sets (Components: BEM)", class, class, block)})
			case class != base:
				findings = append(findings, Finding{element.Line, fmt.Sprintf("class %s: .%s has no such modifier: closed sets (Components: BEM)", class, base)})
			}
			if part && designClasses[block] && designClasses[base] && !design.FreeParts[base] && element.Parent != nil && element.IsWhole() && !HasPlace(element, block, design.Contexts[base]) {
				findings = append(findings, Finding{element.Line, fmt.Sprintf("class %s: no .%s around it: a part sits inside its block (Components: BEM)", class, block)})
			}
		}
	}
	return findings
}

func HasPlace(element *Element, block string, contexts map[string]bool) bool {
	for current := element; current != nil; current = current.Parent {
		if current.Has(block) {
			return true
		}
		for context := range contexts {
			if current.Has(context) {
				return true
			}
		}
	}
	return false
}
