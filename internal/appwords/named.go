package appwords

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Words are named by dots — status.done, mail.booked — and stand in their file
// as tables within tables: {"status": {"done": "Done"}}. A name written into
// the file with its dots is found by no one, and reads there as if it were
// right, so what looks for a word says that of it.

// Why says why a language's file (named file, its bytes in raw, nil for none)
// hasn't the words an app says at a name, each part of them — a mail's subject
// and text —, and how to write them.
func Why(file string, raw []byte, name string, parts ...string) string {
	if raw == nil {
		return fmt.Sprintf("the app has no %s: write one, with them as %s", file, shape(name, parts))
	}
	table := map[string]any{}
	if err := json.Unmarshal(raw, &table); err != nil {
		at := ""
		if syntax := (*json.SyntaxError)(nil); errors.As(err, &syntax) {
			at = fmt.Sprintf(" at line %d", 1+strings.Count(string(raw[:min(int(syntax.Offset), len(raw))]), "\n"))
		}
		return fmt.Sprintf("%s doesn't read as a JSON object%s: %v", file, at, err)
	}
	for _, dots := range dotted(table) {
		if whole := dots.within + dots.key; strings.HasPrefix(whole+".", name+".") || strings.HasPrefix(name+".", whole+".") {
			return fmt.Sprintf("%s has %q as one name, which nothing finds: a dot is a table, so write them as %s", file, dots.key, shape(name, parts))
		}
	}
	return fmt.Sprintf("write them in %s as %s", file, shape(name, parts))
}

// shape is how the words at a name are written in a file.
func shape(name string, parts []string) string {
	said := make([]string, len(parts))
	for index, part := range parts {
		said[index] = fmt.Sprintf(`%q: "…"`, part)
	}
	inner := strings.Join(said, ", ")
	tables := strings.Split(name, ".")
	slices.Reverse(tables)
	for _, table := range tables {
		inner = fmt.Sprintf("%q: {%s}", table, inner)
	}
	return "{" + inner + "}"
}

// dottedKey is a key with a dot in it, and the tables it is within.
type dottedKey struct{ within, key string }

// dotted are a file's keys that no one finds, in order.
func dotted(table map[string]any) []dottedKey {
	found := []dottedKey{}
	var walk func(node map[string]any, within string)
	walk = func(node map[string]any, within string) {
		for key, value := range node {
			if strings.Contains(key, ".") {
				found = append(found, dottedKey{within, key})
			} else if inner, is := value.(map[string]any); is {
				walk(inner, within+key+".")
			}
		}
	}
	walk(table, "")
	slices.SortFunc(found, func(a, b dottedKey) int { return strings.Compare(a.within+a.key, b.within+b.key) })
	return found
}

// dottedNote says which of a file's keys no one finds, "" for none.
func dottedNote(file string, table map[string]any) string {
	names := []string{}
	for _, each := range dotted(table) {
		names = append(names, each.key)
	}
	if len(names) == 0 {
		return ""
	}
	name, part := names[0], ""
	if at := strings.LastIndex(name, "."); at > 0 && at < len(name)-1 {
		name, part = name[:at], name[at+1:]
	}
	return fmt.Sprintf("%s has names with a dot in them, which nothing finds (%s): a dot is a table, so write %s", file, listed(names, 5), shape(name, []string{part}))
}
