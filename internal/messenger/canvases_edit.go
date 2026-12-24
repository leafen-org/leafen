package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// canvasesEdit changes a canvas (canvases.edit).
func (w *web) canvasesEdit(ctx context.Context, call *slackapi.Call, places canvasdoc.Places) (slackapi.Result, error) {
	me, file, _, err := w.canvas(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	asked := []askedChange{}
	if given, err := structured(call, "changes", &asked); err != nil {
		return nil, err
	} else if !given || len(asked) == 0 || len(asked) > mostChanges || len(asked) > 1 && !slackapi.ByServer(ctx) {
		// One change a call, as in the Web API; the MCP server's tool takes several, made together.
		return nil, slackapi.Refuse("invalid_arguments")
	}
	changes := []canvasdoc.Change{}
	for _, one := range asked {
		change, err := one.read(places)
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	if len(changes) > 1 {
		// Made together or not at all: each section one names is there before any is made.
		state, err := w.canvasState(ctx, me, file)
		if err != nil {
			return nil, err
		}
		canvas, err := canvasdoc.Read(state)
		if err != nil {
			return nil, err
		}
		there := canvasdoc.Sections(canvas.Blocks)
		for _, change := range changes {
			if change.Section != "" && !there[change.Section] {
				return nil, &slackapi.Error{Code: "canvas_editing_failed", Detail: "section_id not found: " + change.Section}
			}
		}
	}
	if err := w.canvases.change(ctx, me, file, changes); errors.Is(err, canvasdoc.ErrNoSection) {
		return nil, &slackapi.Error{Code: "canvas_editing_failed", Detail: "section_id not found: " + changes[0].Section}
	} else if err != nil {
		return nil, badContent("canvas_editing_failed", err)
	}
	return slackapi.Result{}, nil
}

// mostChanges is how many changes one call makes to a canvas.
const mostChanges = 100

// askedChange is a change a call asks of a canvas.
type askedChange struct {
	Operation string   `json:"operation"`
	Section   string   `json:"section_id"`
	Document  *content `json:"document_content"`
	Title     *content `json:"title_content"`
}

func (asked askedChange) read(places canvasdoc.Places) (canvasdoc.Change, error) {
	change, err := canvasdoc.Change{Operation: asked.Operation, Section: asked.Section}, error(nil)
	switch change.Operation {
	case "rename":
		if asked.Title == nil || asked.Title.Type != "markdown" {
			return change, slackapi.Refuse("invalid_arguments")
		}
		change.Blocks, err = canvasdoc.Line(asked.Title.Markdown, places)
	case "delete":
		if change.Section == "" {
			return change, slackapi.Refuse("invalid_arguments")
		}
	case "insert_after", "insert_before", "insert_at_start", "insert_at_end", "replace":
		beside := change.Operation == "insert_after" || change.Operation == "insert_before"
		if asked.Document == nil || asked.Document.Type != "markdown" || beside && change.Section == "" {
			return change, slackapi.Refuse("invalid_arguments")
		}
		change.Markdown = true
		change.Blocks, err = canvasdoc.FromMarkdown(asked.Document.Markdown, places)
	default:
		return change, slackapi.Refuse("invalid_arguments")
	}
	if err != nil {
		return change, badContent("canvas_editing_failed", err)
	}
	return change, nil
}
