package app

import (
	"context"
	"fmt"
	"io"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/csvcell"
)

// writeWorkspaceExportDatabaseCSV writes a database alone as the CSV a
// Markdown & CSV export holds beside it: its "_all" file, every property and
// every row, values as the database shows them (2026-11-12: this file alone
// wrote the stored values — a status's "done",
// a date's {"start":…}, a select's "option-0").
func writeWorkspaceExportDatabaseCSV(
	ctx context.Context, app core.App, output io.Writer, job storedJob, payload workspaceExportJobPayload,
) error {
	document, err := collectWorkspaceExportDocument(ctx, app, job, payload)
	if err != nil {
		return err
	}
	text, err := document.databaseCSV(payload.Scope.TargetID, true)
	if err != nil {
		return err
	}
	_, err = io.WriteString(output, text)
	return err
}

func workspaceExportCSVValue(raw any) string {
	value := raw
	if wrapper, ok := raw.(map[string]any); ok {
		value = wrapper["value"]
	}
	var text string
	switch typed := value.(type) {
	case nil:
		text = ""
	case string:
		text = typed
	case float64, bool:
		text = fmt.Sprint(typed)
	default:
		text = workspaceExportJSONText(typed)
	}
	return csvText(text)
}

// csvText is a CSV cell as Leafen's CSV files write it (exports, the members
// file): a value a spreadsheet would run as a formula is kept as text, by the
// one rule of them all (csvcell.Text).
func csvText(text string) string { return csvcell.Text(text) }
