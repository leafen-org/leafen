package v3

import (
	"strconv"
	"strings"
	"time"
)

// What a query asks of the labels on files, as Google's search has it:
// 'labels/ID' in labels, and labels/ID.FIELD with the operators its kind
// takes; a list's, 'VALUE' in labels/ID.FIELD.

// labelSeen is the condition that a file carries a label the person may
// see: a label they can't see finds nothing, rather than telling it is there.
// It is asked of each file a list comes to, not of everyone's that carry it.
func (parser *queryParser) labelSeen(id string) (string, error) {
	groups := "[]"
	if parser.groups != nil {
		var err error
		if groups, err = parser.groups(); err != nil {
			return "", err
		}
	}
	parser.args = append(parser.args, id, parser.person.UserID, groups)
	return `EXISTS (SELECT 1 FROM file_labels a WHERE a.file_id = f.id AND a.label_id = (SELECT l.id FROM labels l JOIN label_permissions p ON p.label_id = l.id
		WHERE l.id = ? AND l.in_drive = 1 AND (p.type = 'user' AND p.principal = ?
			OR p.type <> 'user' AND p.principal IN (SELECT value FROM json_each(?))) LIMIT 1))`, nil
}

// labelField reads labels/ID.FIELD, the field's query key.
func labelFieldOf(name string) (label, field string, ok bool) {
	rest, found := strings.CutPrefix(name, "labels/")
	if !found {
		return "", "", false
	}
	label, field, ok = strings.Cut(rest, ".")
	return label, field, ok && label != "" && field != ""
}

// labelTerm is labels/ID.FIELD op value: the operator is read, its value is not.
func (parser *queryParser) labelTerm(name string, operator token) (string, error) {
	id, field, ok := labelFieldOf(name)
	if !ok || operator.quoted {
		return "", errQuery
	}
	seen, err := parser.labelSeen(id)
	if err != nil {
		return "", err
	}
	value := func(condition string, args ...any) string {
		parser.args = append(append(parser.args, id, field), args...)
		return "(" + seen + ` AND EXISTS (SELECT 1 FROM file_label_values v WHERE v.file_id = f.id AND v.label_id = ? AND v.field_id = ?` + condition + "))"
	}
	if strings.EqualFold(operator.text, "is") {
		missing := !parser.keyword("not")
		if !parser.keyword("null") {
			return "", errQuery
		}
		if missing {
			return "NOT " + value(""), nil
		}
		return value(""), nil
	}
	op := operator.text
	if strings.EqualFold(op, "starts") {
		if !parser.keyword("with") {
			return "", errQuery
		}
		op = "starts"
	}
	given, err := parser.next()
	if err != nil {
		return "", err
	}
	if !given.quoted {
		number, err := strconv.ParseInt(given.text, 10, 64)
		if err != nil || !strings.Contains("= != < > <= >=", op) {
			return "", errQuery
		}
		return value(" AND typeof(v.value) = 'integer' AND v.value "+sqlOperator(op)+" ?", number), nil
	}
	switch strings.ToLower(op) {
	case "contains", "starts":
		pattern := likeEscape(given.text) + "%"
		if op != "starts" {
			pattern = "%" + pattern
		}
		return value(` AND v.value LIKE ? ESCAPE '\'`, pattern), nil
	case "=", "!=":
		text, err := parser.labelValue(given.text)
		if err != nil {
			return "", err
		}
		return value(" AND v.value "+sqlOperator(op)+" ?", text), nil
	case "<", ">", "<=", ">=":
		if _, err := time.Parse(time.DateOnly, given.text); err != nil {
			return "", errQuery
		}
		return value(" AND v.value "+sqlOperator(op)+" ?", given.text), nil
	}
	return "", errQuery
}

// labelHas is 'VALUE' in labels/ID.FIELD, and 'labels/ID' in labels.
func (parser *queryParser) labelHas(value, collection string) (string, error) {
	if collection == "labels" {
		id, found := strings.CutPrefix(value, "labels/")
		if !found || id == "" {
			return "", errQuery
		}
		id, _, _ = strings.Cut(id, "@")
		return parser.labelSeen(id)
	}
	id, field, ok := labelFieldOf(collection)
	if !ok {
		return "", errQuery
	}
	text, err := parser.labelValue(value)
	if err != nil {
		return "", err
	}
	seen, err := parser.labelSeen(id)
	if err != nil {
		return "", err
	}
	parser.args = append(parser.args, id, field, text)
	return "(" + seen + ` AND EXISTS (SELECT 1 FROM file_label_values v WHERE v.file_id = f.id AND v.label_id = ? AND v.field_id = ? AND v.value = ?))`, nil
}

// labelValue is a value as it is kept: an address, the person whose it is.
func (parser *queryParser) labelValue(value string) (string, error) {
	if value == "me" {
		return parser.person.UserID, nil
	}
	if at := strings.LastIndexByte(value, '@'); at <= 0 || strings.ContainsAny(value, " \t") || parser.who == nil {
		return value, nil
	}
	id, err := parser.who(value)
	if err != nil || id == "" {
		return value, err
	}
	return id, nil
}

func sqlOperator(op string) string {
	if op == "!=" {
		return "<>"
	}
	return op
}
