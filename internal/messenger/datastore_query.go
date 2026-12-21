package messenger

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// A datastore query's filter, as Slack's apps.datastore.query takes it in
// DynamoDB's words: comparisons (= <> < <= > >=), BETWEEN … AND …, IN (…),
// begins_with, contains, attribute_exists and attribute_not_exists, joined
// by AND, OR and NOT and grouped by parentheses; #names stand for attributes
// (expression_attributes) and :names for values (expression_values). Each
// item a page reads is kept or not by it, as Slack filters after reading.
// It holds as much as DynamoDB's: so long a text, so many operators and so
// many choices in an IN, so reading it and looking an item over by it take
// no more than a little, however it is nested.

const (
	mostExpression = 4 << 10
	mostOperators  = 300
	mostChoices    = 100
)

// filter is a parsed expression: whether an item is kept.
type filter func(item map[string]any) bool

type filterParser struct {
	tokens []string
	at     int
	names  map[string]any
	values map[string]any
	// operators counts what DynamoDB counts as one: a comparison, a function,
	// AND, OR, NOT, BETWEEN and IN.
	operators int
}

// counted counts one more operator, refused past the most an expression has.
func (p *filterParser) counted() error {
	if p.operators++; p.operators > mostOperators {
		return fmt.Errorf("the expression has more than %d operators", mostOperators)
	}
	return nil
}

// parseFilter reads an expression; "" keeps every item.
func parseFilter(expression string, names, values map[string]any) (filter, error) {
	if strings.TrimSpace(expression) == "" {
		return func(map[string]any) bool { return true }, nil
	}
	if len(expression) > mostExpression {
		return nil, fmt.Errorf("the expression is longer than %d bytes", mostExpression)
	}
	tokens, err := filterTokens(expression)
	if err != nil {
		return nil, err
	}
	p := &filterParser{tokens: tokens, names: names, values: values}
	kept, err := p.or()
	if err == nil && p.at < len(p.tokens) {
		err = fmt.Errorf("unexpected %q", p.tokens[p.at])
	}
	return kept, err
}

func filterTokens(expression string) ([]string, error) {
	tokens := []string{}
	runes := []rune(expression)
	for at := 0; at < len(runes); {
		r := runes[at]
		switch {
		case unicode.IsSpace(r):
			at++
		case strings.ContainsRune("(),", r):
			tokens = append(tokens, string(r))
			at++
		case strings.ContainsRune("<>=", r):
			end := at + 1
			if end < len(runes) && (runes[end] == '=' || r == '<' && runes[end] == '>') {
				end++
			}
			tokens = append(tokens, string(runes[at:end]))
			at = end
		case r == '#' || r == ':' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			end := at + 1
			for end < len(runes) && (runes[end] == '_' || runes[end] == '.' || runes[end] == '-' || unicode.IsLetter(runes[end]) || unicode.IsDigit(runes[end])) {
				end++
			}
			tokens = append(tokens, string(runes[at:end]))
			at = end
		default:
			return nil, fmt.Errorf("unexpected %q", string(r))
		}
	}
	return tokens, nil
}

func (p *filterParser) peek() string {
	if p.at < len(p.tokens) {
		return p.tokens[p.at]
	}
	return ""
}

func (p *filterParser) word(want string) bool {
	if strings.EqualFold(p.peek(), want) {
		p.at++
		return true
	}
	return false
}

func (p *filterParser) need(want string) error {
	if !p.word(want) {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func (p *filterParser) or() (filter, error) {
	left, err := p.and()
	for err == nil && p.word("OR") {
		if err = p.counted(); err != nil {
			break
		}
		var right filter
		if right, err = p.and(); err == nil {
			l, r := left, right
			left = func(item map[string]any) bool { return l(item) || r(item) }
		}
	}
	return left, err
}

func (p *filterParser) and() (filter, error) {
	left, err := p.not()
	for err == nil && p.word("AND") {
		if err = p.counted(); err != nil {
			break
		}
		var right filter
		if right, err = p.not(); err == nil {
			l, r := left, right
			left = func(item map[string]any) bool { return l(item) && r(item) }
		}
	}
	return left, err
}

func (p *filterParser) not() (filter, error) {
	if p.word("NOT") {
		if err := p.counted(); err != nil {
			return nil, err
		}
		inner, err := p.not()
		if err != nil {
			return nil, err
		}
		return func(item map[string]any) bool { return !inner(item) }, nil
	}
	if p.word("(") {
		inner, err := p.or()
		if err == nil {
			err = p.need(")")
		}
		return inner, err
	}
	return p.condition()
}

// operand is what a value of an expression is for an item: an attribute's,
// or a given value; and whether the item has it.
type operand func(item map[string]any) (any, bool)

func (p *filterParser) operand() (operand, error) {
	token := p.peek()
	if token == "" || strings.ContainsAny(token, "(),<>=") {
		return nil, fmt.Errorf("expected an attribute or a value at %q", token)
	}
	p.at++
	if strings.HasPrefix(token, ":") {
		value, ok := p.values[token]
		if !ok {
			return nil, fmt.Errorf("no value %s in expression_values", token)
		}
		return func(map[string]any) (any, bool) { return value, true }, nil
	}
	path := []string{}
	for _, part := range strings.Split(token, ".") {
		if strings.HasPrefix(part, "#") {
			name, ok := p.names[part].(string)
			if !ok {
				return nil, fmt.Errorf("no attribute %s in expression_attributes", part)
			}
			part = name
		}
		path = append(path, part)
	}
	return func(item map[string]any) (any, bool) {
		var value any = item
		for _, part := range path {
			object, ok := value.(map[string]any)
			if !ok {
				return nil, false
			}
			if value, ok = object[part]; !ok {
				return nil, false
			}
		}
		return value, true
	}, nil
}

// condition is one operator and what it is of.
func (p *filterParser) condition() (filter, error) {
	if err := p.counted(); err != nil {
		return nil, err
	}
	switch name := strings.ToLower(p.peek()); name {
	case "begins_with", "contains", "attribute_exists", "attribute_not_exists":
		p.at++
		if err := p.need("("); err != nil {
			return nil, err
		}
		path, err := p.operand()
		if err != nil {
			return nil, err
		}
		if name == "attribute_exists" || name == "attribute_not_exists" {
			if err := p.need(")"); err != nil {
				return nil, err
			}
			return func(item map[string]any) bool { _, has := path(item); return has == (name == "attribute_exists") }, nil
		}
		if err := p.need(","); err != nil {
			return nil, err
		}
		part, err := p.operand()
		if err == nil {
			err = p.need(")")
		}
		if err != nil {
			return nil, err
		}
		return func(item map[string]any) bool {
			whole, has := path(item)
			piece, _ := part(item)
			if !has {
				return false
			}
			if list, ok := whole.([]any); ok && name == "contains" {
				for _, one := range list {
					if reflect.DeepEqual(one, piece) {
						return true
					}
				}
				return false
			}
			text, ok := whole.(string)
			word, given := piece.(string)
			if !ok || !given {
				return false
			}
			if name == "contains" {
				return strings.Contains(text, word)
			}
			return strings.HasPrefix(text, word)
		}, nil
	}
	left, err := p.operand()
	if err != nil {
		return nil, err
	}
	if p.word("BETWEEN") {
		low, err := p.operand()
		if err == nil {
			err = p.need("AND")
		}
		var high operand
		if err == nil {
			high, err = p.operand()
		}
		if err != nil {
			return nil, err
		}
		return func(item map[string]any) bool {
			value, has := left(item)
			from, _ := low(item)
			to, _ := high(item)
			a, okA := compared(value, from)
			b, okB := compared(value, to)
			return has && okA && okB && a >= 0 && b <= 0
		}, nil
	}
	if p.word("IN") {
		if err := p.need("("); err != nil {
			return nil, err
		}
		choices := []operand{}
		for {
			one, err := p.operand()
			if err != nil {
				return nil, err
			}
			if choices = append(choices, one); len(choices) > mostChoices {
				return nil, fmt.Errorf("IN has more than %d values", mostChoices)
			}
			if !p.word(",") {
				break
			}
		}
		if err := p.need(")"); err != nil {
			return nil, err
		}
		return func(item map[string]any) bool {
			value, has := left(item)
			for _, choice := range choices {
				if other, _ := choice(item); has && equal(value, other) {
					return true
				}
			}
			return false
		}, nil
	}
	comparator := p.peek()
	if !comparators[comparator] {
		return nil, fmt.Errorf("expected a comparison at %q", comparator)
	}
	p.at++
	right, err := p.operand()
	if err != nil {
		return nil, err
	}
	return func(item map[string]any) bool {
		a, hasA := left(item)
		b, hasB := right(item)
		if !hasA || !hasB {
			return comparator == "<>" && hasA != hasB
		}
		switch comparator {
		case "=":
			return equal(a, b)
		case "<>":
			return !equal(a, b)
		}
		order, ok := compared(a, b)
		return ok && (comparator == "<" && order < 0 || comparator == "<=" && order <= 0 || comparator == ">" && order > 0 || comparator == ">=" && order >= 0)
	}, nil
}

var comparators = map[string]bool{"=": true, "<>": true, "<": true, "<=": true, ">": true, ">=": true}

// equal says whether two values are the same, a number however it was given.
func equal(a, b any) bool {
	if order, ok := compared(a, b); ok {
		return order == 0
	}
	return reflect.DeepEqual(a, b)
}

// compared orders two numbers or two words; false for others.
func compared(a, b any) (int, bool) {
	if x, ok := numeric(a); ok {
		if y, ok := numeric(b); ok {
			switch {
			case x < y:
				return -1, true
			case x > y:
				return 1, true
			}
			return 0, true
		}
		return 0, false
	}
	x, okA := a.(string)
	y, okB := b.(string)
	if okA && okB {
		return strings.Compare(x, y), true
	}
	return 0, false
}

func numeric(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}
