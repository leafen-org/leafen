package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What databases a part of pages has, by their names, gathered of the lines
// that are counted (countBroughtPages): each with its properties, its views and
// what of it runs by itself. A line names others by the file's own numbers for
// them, so they are told once all have been read.

// broughtNameMost is how much of a name is kept: each is told on a line.
const broughtNameMost = 80

// broughtJoinedMost is how many names are told one after another, and
// broughtStepsMost how many steps: those after them are counted, not read, as a
// line may have as many as it likes.
const (
	broughtJoinedMost = 10
	broughtStepsMost  = 20
)

type broughtInside struct {
	databases []broughtDatabase
	// at is where each database is in databases, and properties what each property is called, by the file's numbers.
	at         map[string]int
	properties map[string]string
	// lines are what hangs on a database, in the file's order.
	lines []broughtOfDatabase
}

type broughtDatabase struct{ id, name string }

// broughtOfDatabase is a property, a view, an automation or a template that
// repeats (line), before what it names is known.
type broughtOfDatabase struct {
	database, line, name, kind string
	// relation is where a relation leads, or what a rollup goes by, and target what a rollup reads there.
	relation, target string
	starts           broughtStarts
	steps            []broughtStep
	// more is how many steps come after those.
	more int
	off  bool
}

// broughtStarts is when something runs: every so often, or as any or all of
// these happen, more of which come after those kept.
type broughtStarts struct {
	every      string
	interval   int
	all        bool
	conditions []databaseAutomationTriggerCondition
	more       int
}

// broughtStep is what is told of a step: what it does, and to what. What it
// writes or sends isn't kept.
type broughtStep struct {
	does, property, database string
	// here is a step on the page the automation runs of, and changes the properties it edits, more of which come after those.
	here    bool
	changes []string
	more    int
}

// broughtFirst are the first of a list in a line, and how many come after them.
func broughtFirst(value map[string]any, field string, most int) ([]map[string]any, int) {
	all, _ := value[field].([]any)
	first := []map[string]any{}
	for _, raw := range all[:min(len(all), most)] {
		one, _ := raw.(map[string]any)
		first = append(first, one)
	}
	return first, len(all) - len(first)
}

func broughtSteps(document map[string]any) ([]broughtStep, int) {
	actions, more := broughtFirst(document, "actions", broughtStepsMost)
	steps := []broughtStep{}
	for _, action := range actions {
		step := broughtStep{does: mapString(action, "type"), property: mapString(action, "propertyId"), database: mapString(action, "databaseId")}
		if step.does == interactiveAutomationActionEditPages || step.does == interactiveAutomationActionArchivePages {
			target, _ := action["target"].(map[string]any)
			step.here, step.database = mapString(target, "type") == interactiveAutomationTargetThisPage, mapString(target, "databaseId")
		}
		changes, rest := broughtFirst(action, "changes", broughtJoinedMost)
		for _, change := range changes {
			step.changes = append(step.changes, mapString(change, "propertyId"))
		}
		step.more = rest
		steps = append(steps, step)
	}
	return steps, more
}

func broughtStartsOf(trigger map[string]any) broughtStarts {
	if mapString(trigger, "type") == databaseAutomationTriggerSchedule {
		every, _ := jsonNumberInt(trigger["interval"])
		return broughtStarts{every: mapString(trigger, "frequency"), interval: every}
	}
	conditions, more := broughtFirst(trigger, "conditions", broughtJoinedMost)
	starts := broughtStarts{all: mapString(trigger, "mode") == "all", more: more}
	for _, condition := range conditions {
		starts.conditions = append(starts.conditions, databaseAutomationTriggerCondition{Type: mapString(condition, "type"), PropertyID: mapString(condition, "propertyId")})
	}
	return starts
}

func newBroughtInside() *broughtInside {
	return &broughtInside{at: map[string]int{}, properties: map[string]string{}}
}

// read takes what a line says of a database, as the door left it.
func (inside *broughtInside) read(line *broughtLine) {
	name := func(field string) string { return meant.OneLine(mapString(line.value, field), broughtNameMost) }
	of := broughtOfDatabase{database: mapString(line.value, "dataSourceId"), line: line.kind, name: name("name"), kind: mapString(line.value, "type")}
	// What the door took out of it that ran by itself where the file was made.
	ran := slices.IndexFunc(line.held, func(held broughtHeld) bool { return held.What == bringin.HeldAutomation })
	switch line.kind {
	case workspaceExportItemDataSource:
		if _, twice := inside.at[line.id]; !twice {
			inside.at[line.id] = len(inside.databases)
			inside.databases = append(inside.databases, broughtDatabase{line.id, name("title")})
		}
		return
	case workspaceExportItemProperty:
		if mapString(line.value, "deletedAt") != "" {
			return
		}
		inside.properties[line.id] = of.name
		if config, _ := line.value["config"].(map[string]any); of.kind == graphValueTypeRelation {
			of.relation = mapString(config, "relationDatabaseId")
		} else if of.kind == graphValueTypeRollup {
			of.relation, of.target, _ = databaseComputedConfig{
				RelationPropertyID: mapString(config, "relationPropertyId"), RollupRelationPropertyID: mapString(config, "rollupRelationPropertyId"),
				TargetPropertyID: mapString(config, "targetPropertyId"), RollupTargetPropertyID: mapString(config, "rollupTargetPropertyId"),
			}.rollupFields()
		}
	case workspaceExportItemView:
	case workspaceExportItemDatabaseAutomation:
		trigger, _ := line.value["trigger"].(map[string]any)
		document, _ := line.value["actionDocument"].(map[string]any)
		of.starts, of.off = broughtStartsOf(trigger), ran < 0
		of.steps, of.more = broughtSteps(document)
	case workspaceExportItemTemplate:
		if ran < 0 {
			return
		}
		held := struct {
			Repeat databaseToolbarTemplateRepeatWire `json:"repeat"`
		}{}
		// dropped error: one that isn't in that shape is told as with nothing that starts it; whether it comes in is told as it is brought in
		_ = json.Unmarshal(line.held[ran].Value, &held)
		of.starts = broughtStarts{every: held.Repeat.Frequency, interval: held.Repeat.Interval}
	default:
		return
	}
	inside.lines = append(inside.lines, of)
}

// told is what was gathered, each database in the order the file has them.
func (inside *broughtInside) told() bringin.Inside {
	tables := make([]bringin.Table, len(inside.databases))
	for at, database := range inside.databases {
		tables[at].Name = database.name
	}
	for _, line := range inside.lines {
		at, there := inside.at[line.database]
		if !there {
			continue
		}
		table := &tables[at]
		switch line.line {
		case workspaceExportItemProperty:
			table.Columns = append(table.Columns, bringin.Column{Name: line.name, Type: cmp.Or(broughtPropertyTypes[line.kind], "Other"), Leads: inside.leads(line)})
		case workspaceExportItemView:
			view := bringin.View{Name: line.name, Type: "Other"}
			if _, known := graphViewTypes[line.kind]; known {
				view.Type = strings.ToUpper(line.kind[:1]) + line.kind[1:]
			}
			table.Views = append(table.Views, view)
		default:
			table.Runs = append(table.Runs, inside.runs(line))
		}
	}
	// Its lines come in the order of numbers each file has its own of.
	for _, table := range tables {
		slices.SortStableFunc(table.Runs, func(one, other bringin.Run) int { return strings.Compare(one.Name, other.Name) })
	}
	slices.SortStableFunc(tables, func(one, other bringin.Table) int { return strings.Compare(one.Name, other.Name) })
	return bringin.Inside{Tables: tables}
}

// broughtPropertyTypes are what the screens call the types of a property.
var broughtPropertyTypes = map[string]string{
	graphValueTypeTitle: "Title", graphValueTypeRichText: "Text", graphValueTypeNumber: "Number", graphValueTypeSelect: "Select",
	graphValueTypeMultiSelect: "Multi-select", graphValueTypeStatus: "Status", graphValueTypeDate: "Date", graphValueTypePerson: "Person",
	graphValueTypeFiles: "Files & media", graphValueTypeCheckbox: "Checkbox", graphValueTypeURL: "URL", graphValueTypeEmail: "Email",
	graphValueTypePhone: "Phone", graphValueTypeFormula: "Formula", graphValueTypeRelation: "Relation", graphValueTypeRollup: "Rollup",
	graphValueTypeCreatedTime: "Created time", graphValueTypeCreatedBy: "Created by", graphValueTypeLastEditedTime: "Last edited time",
	graphValueTypeLastEditedBy: "Last edited by", graphValueTypeUniqueID: "ID", graphValueTypeButton: "Button", graphValueTypeLocation: "Location",
	graphValueTypeVerification: "Verification", graphValueTypeLastVisitedTime: "Last visited time", graphValueTypePlace: "Place",
}

func insideTold(words string, names ...string) bringin.Told {
	return bringin.Told{Words: words, Names: names}
}

// database names a database of the file, in words that take its name.
func (inside *broughtInside) database(words, id string) bringin.Told {
	if at, there := inside.at[id]; there {
		return insideTold(words, inside.databases[at].name)
	}
	return insideTold(fmt.Sprintf(words, "a database that isn’t in it"))
}

// property names a property of the file, in words that take its name.
func (inside *broughtInside) property(words, id string) bringin.Told {
	if name, there := inside.properties[id]; there {
		return insideTold(words, name)
	}
	return insideTold(fmt.Sprintf(words, "a property that isn’t in it"))
}

// joinedInsideTold is several, one after another, and how many more there are.
func joinedInsideTold(between string, more int, several ...bringin.Told) bringin.Told {
	if more > 0 {
		several = append(several, insideTold(fmt.Sprintf("%d more", more)))
	}
	words, names := []string{}, []string{}
	for _, one := range several {
		words, names = append(words, one.Words), append(names, one.Names...)
	}
	return insideTold(strings.Join(words, between), names...)
}

func (inside *broughtInside) leads(property broughtOfDatabase) bringin.Told {
	switch property.kind {
	case graphValueTypeRelation:
		return inside.database("%s", property.relation)
	case graphValueTypeRollup:
		return joinedInsideTold(", by ", 0, inside.property("%s", property.target), inside.property("%s", property.relation))
	}
	return bringin.Told{}
}

func (inside *broughtInside) runs(line broughtOfDatabase) bringin.Run {
	run := bringin.Run{Name: line.name, Starts: inside.starts(line.starts), More: line.more, Off: line.off}
	if line.line == workspaceExportItemTemplate {
		run.Does = append(run.Does, insideTold("adds a page of this template"))
	}
	for _, step := range line.steps {
		run.Does = append(run.Does, inside.does(step))
	}
	return run
}

var broughtEvery = map[string][2]string{
	"daily": {"every day", "every %d days"}, "weekly": {"every week", "every %d weeks"},
	"monthly": {"every month", "every %d months"}, "yearly": {"every year", "every %d years"},
}

// starts is when an automation, or a template's repeat, runs.
func (inside *broughtInside) starts(runs broughtStarts) bringin.Told {
	if every, known := broughtEvery[runs.every]; known {
		if runs.interval > 1 {
			return insideTold(fmt.Sprintf(every[1], runs.interval))
		}
		return insideTold(every[0])
	}
	several := []bringin.Told{}
	for _, condition := range runs.conditions {
		switch {
		case condition.Type == databaseAutomationTriggerRowAdded:
			several = append(several, insideTold("a page is added"))
		case condition.PropertyID == "":
			several = append(several, insideTold("any property is edited"))
		default:
			several = append(several, inside.property("%s is edited", condition.PropertyID))
		}
	}
	if len(several) == 0 {
		return insideTold("with nothing that starts it")
	}
	between := " or "
	if runs.all {
		between = " and "
	}
	starts := joinedInsideTold(between, runs.more, several...)
	return insideTold("when "+starts.Words, starts.Names...)
}

// broughtStepDoes says what a step does, for one that names nothing of the file here.
var broughtStepDoes = map[string]string{
	interactiveAutomationActionDefineVariables: "works out values for its next steps", interactiveAutomationActionInsertBlocks: "adds blocks to the page",
	interactiveAutomationActionSetPageIcon: "changes the page’s icon", interactiveAutomationActionShowConfirmation: "asks before it goes on",
	interactiveAutomationActionOpenPage: "opens a page", interactiveAutomationActionOpenForm: "opens a form", interactiveAutomationActionOpenUrl: "opens a web address",
	interactiveAutomationActionSendNotification: "sends a notification", interactiveAutomationActionSendEmail: "sends an email",
	interactiveAutomationActionSendWebhook: "sends a webhook", interactiveAutomationActionSendSlack: "sends a Slack message",
	interactiveAutomationActionRunAppAction: "runs an app’s action",
}

func (inside *broughtInside) does(step broughtStep) bringin.Told {
	switch step.does {
	case interactiveAutomationActionEditProperty:
		return inside.property("edits %s", step.property)
	case interactiveAutomationActionAddPage:
		return inside.database("adds a page to %s", step.database)
	case interactiveAutomationActionEditPages, interactiveAutomationActionArchivePages:
		does, where := []bringin.Told{insideTold("archives")}, insideTold("the page")
		if !step.here {
			where = inside.database("pages in %s", step.database)
		}
		if step.does == interactiveAutomationActionEditPages {
			does[0] = insideTold("edits")
			if len(step.changes) > 0 {
				edited := []bringin.Told{}
				for _, property := range step.changes {
					edited = append(edited, inside.property("%s", property))
				}
				does = append(does, joinedInsideTold(", ", step.more, edited...), insideTold("of"))
			}
		}
		return joinedInsideTold(" ", 0, append(does, where)...)
	}
	return insideTold(cmp.Or(broughtStepDoes[step.does], "does something this Leafen doesn’t know"))
}
