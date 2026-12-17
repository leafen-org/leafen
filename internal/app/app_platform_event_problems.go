package app

import "strings"

// appEventProblems checks what a data event says it runs on: the kinds of
// change, and the rows of a data source it narrows to — table names the
// field that does, as the app declares it.
func appEventProblems(event appManifestEvent, table string, add func(format string, args ...any)) {
	if len(event.Types) == 0 {
		add("event %q names the changes it runs on", event.Key)
	}
	for _, kind := range event.Types {
		if !appOneOf(kind, eventWebhookTypes) {
			add("event %q type %q isn't one of %s", event.Key, kind, strings.Join(eventWebhookTypes, ", "))
		}
		if event.DataSource != "" && !strings.HasPrefix(kind, "page.") {
			add("event %q with a %s runs on page changes only, not %q", event.Key, table, kind)
		}
	}
	if (len(event.Properties) > 0 || len(event.Where) > 0) && event.DataSource == "" {
		add("event %q properties and where need its %s", event.Key, table)
	}
	if len(event.Properties) > 20 || len(event.Where) > 10 {
		add("event %q names at most 20 properties and 10 conditions", event.Key)
	}
	for _, condition := range event.Where {
		set := 0
		for _, given := range []bool{condition.Equals != nil, condition.NotEquals != nil, condition.Empty != nil} {
			if given {
				set++
			}
		}
		if strings.TrimSpace(condition.Property) == "" || set != 1 {
			add("event %q where: each condition names a property and one of equals, notEquals or empty", event.Key)
		}
	}
}
