package app

import (
	"encoding/json"
	"strings"
)

// A page a relation gives knows its data source ("block@<source>"), and its
// prop() reads that source's property, by one rule for the screen's editor,
// the public API and an agent's tools (web formulaPropertyTypes.ts):
// prop("Rel").first().prop("Text") * 2 is math on text and number and
// prop("Rel").first().prop("Nope") names Nope as a property not found,
// whether Rel leads to the formula's own source or another, in a formula
// written to a data source and in a new database's alike (2026-12-27: until
// then a request naming another source's property was refused, that name as
// not found). What the writer can't see has no name here
// (notion_formula_writer.go). A value that isn't a page reading a property is
// refused as such where its name is valid — its own source's, a list of pages
// its pages' source's —, and a page's prop() with other than one written name
// as a function not found.

// notionFormulaPages gives the type of a page's property in a formula, by the
// page's source and the property's name, and whether that source has it.
type notionFormulaPages func(source, name string) (string, bool)

const notionFormulaPagePrefix = "block@"

// notionFormulaPage is the type of a page of source ("" where not known).
func notionFormulaPage(source string) string {
	if source == "" {
		return "block"
	}
	return notionFormulaPagePrefix + source
}

// notionFormulaPageSource is a page type's source, and whether it is a page's.
func notionFormulaPageSource(kind string) (string, bool) {
	if kind == "block" {
		return "", true
	}
	if strings.HasPrefix(kind, notionFormulaPagePrefix) {
		return kind[len(notionFormulaPagePrefix):], true
	}
	return "", false
}

// notionFormulaRelationTarget is the data source a relation's pages are of.
func notionFormulaRelationTarget(config string) string {
	settings := map[string]any{}
	_ = json.Unmarshal([]byte(config), &settings)
	target, _ := settings["relationDatabaseId"].(string)
	return target
}

// pageProperty checks a page's prop(name) — values its page and the name —
// and gives the property's type.
func (checker *notionFormulaChecker) pageProperty(values []*databaseFormulaNode, scope map[string]string) string {
	page := checker.check(values[0], scope)
	if checker.lost && len(values) == 2 && values[1].kind == databaseFormulaNodeString {
		return checker.named(values[1].text, "", false)
	}
	if len(values) != 2 || values[1].kind != databaseFormulaNodeString {
		for _, value := range values[1:] {
			checker.check(value, scope)
		}
		checker.problem("Cannot find function prop().")
		return ""
	}
	name := values[1].text
	source, isPage := notionFormulaPageSource(page)
	if listed, listOfPages := notionFormulaPageSource(notionFormulaItem(page)); listOfPages && !isPage {
		source, page = listed, "array"
	}
	switch {
	case page == "" || isPage && source == "" || checker.pages == nil:
		return ""
	case notionFormulaIsList(page) && source == "" || !isPage && !notionFormulaIsList(page):
		// What isn't a page reads its name in the formula's own source first
		// ("a".prop("Text2") names Text2 as not found there).
		if _, exists := checker.properties[name]; !exists {
			checker.named(name, "", false)
		} else {
			checker.problem("Properties can only be read from a page.")
		}
		return ""
	}
	kind, valid := checker.pages(source, name)
	kind = checker.named(name, kind, valid)
	switch {
	case !valid || checker.lost:
	case !isPage:
		checker.problem("Properties can only be read from a page.")
		return ""
	}
	return kind
}

// withSources lets the kinds read the pages of their own source (own) and of
// others, each source's kinds worked out once, as writer sees them.
func (kinds *notionFormulaPropertyKinds) withSources(own string, writer *notionFormulaWriter) *notionFormulaPropertyKinds {
	kinds.own, kinds.writer = own, writer
	kinds.sources = map[string]*notionFormulaPropertyKinds{own: kinds}
	return kinds
}

// ofPage is a page's property as its own source has it, by its name, or its
// ID or a name it had (named), and the page's own created and edited fields
// where no property is called so, as the formula's own page has them (a formula
// reading a related page's Created Time worked out but was refused where it was
// written, 2026-12-28); one closed to the writer that the formula named before
// is there, of a type they aren't told.
func (kinds *notionFormulaPropertyKinds) ofPage(source, name string) (string, bool) {
	if kinds.writer != nil && kinds.writer.held[name] {
		return "", true
	}
	other := kinds.source(source)
	if other == nil {
		return "", true
	}
	if index, found := other.named(name); found && !kinds.writer.closed(other.scope[index].ID) {
		return other.of(index), true
	}
	field, own := databaseFormulaPageFields[name]
	if !own {
		return "", false
	}
	return notionFormulaPropertyType(field), true
}

// source is the kinds of a source, each worked out once; nil where they
// aren't known.
func (kinds *notionFormulaPropertyKinds) source(source string) *notionFormulaPropertyKinds {
	if other, known := kinds.sources[source]; known && source == kinds.own {
		return other
	}
	if source != "" && kinds.reads != nil {
		return kinds.reads(source)
	}
	if other, known := kinds.sources[source]; known || source == "" || kinds.writer == nil {
		return other
	}
	other := newNotionFormulaPropertyKinds(kinds.writer.related(source))
	other.own, other.writer, other.sources = source, kinds.writer, kinds.sources
	kinds.sources[source] = other
	return other
}

// notionFormulaPropertyKind is a property's type in a formula; a relation's
// pages are of its target.
func notionFormulaPropertyKind(nativeType, config string) string {
	if nativeType == graphValueTypeRelation {
		return notionFormulaListOf(notionFormulaPage(notionFormulaRelationTarget(config)))
	}
	return notionFormulaPropertyType(nativeType)
}

// A property a formula names that isn't found leaves every property it names
// after it not found, a page's or its own, as Notion's check reads them (seen
// 2026-11-21 through its API: prop("Nope") + prop("Text") * 2 names both Nope
// and Text as not found, as does a chain after a page's —
// prop("Rel2").first().prop("Back").first().prop("Num") names Back and Num);
// its other problems are still named, and a refusal names the first three
// (notionFormulaProblemsSaid).

// named is the type of a property the formula names, kind where it exists
// and none was lost before, noting it not found otherwise.
func (checker *notionFormulaChecker) named(name, kind string, exists bool) string {
	if exists && !checker.lost {
		return kind
	}
	checker.lost = true
	checker.problem("There's no property called " + name + ".")
	return ""
}

// notionFormulaProblemsShown is how many problems a refusal names, as
// Notion's: "a" * 1 + foo + now() * 2 + bar names the math, foo and the date's
// math, not bar (seen 2026-11-21).
const notionFormulaProblemsShown = 3

// notionFormulaProblemsSaid are the problems a refusal names, in order.
func notionFormulaProblemsSaid(problems []string) string {
	return strings.Join(problems[:min(len(problems), notionFormulaProblemsShown)], " ")
}
