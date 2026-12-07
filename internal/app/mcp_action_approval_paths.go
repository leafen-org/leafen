package app

import "strings"

// mcpActionPathValues reads a route's path values from the path it was
// called with, in the route's order.
func mcpActionPathValues(operation, path string) [][2]string {
	_, template, _ := strings.Cut(operation, " ")
	names, values := strings.Split(strings.Trim(template, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(names) != len(values) {
		return nil
	}
	found := [][2]string{}
	for index, name := range names {
		if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
			found = append(found, [2]string{strings.Trim(name, "{}"), values[index]})
		}
	}
	return found
}

// mcpActionIDFields are body fields naming a page or a database by another
// name — where a move puts something — read as the page or database they name.
var mcpActionIDFields = map[string]string{"parentId": "pageId", "targetPageId": "pageId", "targetDataSourceId": "dataSourceId",
	"destinationPageId": "pageId"}

// mcpActionPathName is a path value's name as the words read it: a page's
// route's {id} is its page.
func mcpActionPathName(operation, name string) string {
	if name == "id" && strings.Contains(operation, " /pages/{id}") {
		return "pageId"
	}
	return name
}
