package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A line of text turned into a block equation keeps its words as the
// formula, and its line's text goes. Before the editor carried them across,
// the turn left the formula empty and the words hidden in the line's text:
// the page drew an empty equation while the block API read those words as
// the formula. Migration 970 gives each such equation the formula the turn
// gives now — the words as plain text, an inline equation its TeX, a date as
// a date is written, a range "start → end" — and lets its line's text go, as
// a turn made today leaves it. An equation that has a formula, or whose
// line holds no words, stays as it is, and so does each block's last edit:
// no one edited it.

type equationHiddenWords struct {
	ID           string `db:"id"`
	Owner        string `db:"owner"`
	WorkspaceID  string `db:"workspace_id"`
	PageID       string `db:"page_id"`
	ParentID     string `db:"parent_id"`
	Position     string `db:"position"`
	LastEditedBy string `db:"last_edited_by"`
	Updated      int64  `db:"updated"`
}

// formulaFromHiddenEquationWords is migration 970's content.
func formulaFromHiddenEquationWords(app core.App) error {
	equations := []equationHiddenWords{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[page_id]], [[parent_id]], [[position]], [[last_edited_by]], [[updated]]
		FROM {{leafen_blocks}}
		WHERE [[type]] = {:type}
			AND COALESCE(CASE WHEN json_valid([[content]]) THEN json_extract([[content]], '$.expression') END, '') = ''
		ORDER BY [[page_id]], [[id]]
	`).Bind(dbx.Params{"type": graphBlockTypeEquation}).All(&equations); err != nil {
		return err
	}
	given := 0
	for start := 0; start < len(equations); {
		end := start + 1
		for end < len(equations) && equations[end].PageID == equations[start].PageID {
			end++
		}
		count, err := formulaFromHiddenEquationWordsOnPage(app, equations[start:end])
		if err != nil {
			return fmt.Errorf("equations of page %s: %w", equations[start].PageID, err)
		}
		given += count
		start = end
	}
	if given > 0 {
		app.Logger().Info("equations given the words their lines kept as their formulas", "equations", given)
	}
	return nil
}

// equationFormulaOfWords is a line's words as the formula a turn into an
// equation makes of them: each piece as plain text, its marks and link
// dropped, an inline equation its TeX, a date as a date is written and a
// range "start → end", the lines between kept.
func equationFormulaOfWords(spans []graphTextSpan) string {
	var formula strings.Builder
	for _, span := range spans {
		switch {
		case span.Mention == "date" && span.Date != "":
			formula.WriteString(span.Date)
			if span.DateEnd != "" {
				formula.WriteString(" → " + span.DateEnd)
			}
		case span.Equation != "":
			formula.WriteString(span.Equation)
		default:
			formula.WriteString(span.Text)
		}
	}
	return formula.String()
}

// formulaFromHiddenEquationWordsOnPage gives a page's equations the words
// their lines hold, and says how many it gave.
func formulaFromHiddenEquationWordsOnPage(app core.App, equations []equationHiddenWords) (int, error) {
	first := equations[0]
	documents := map[string]*notionYgoDocument{}
	document, err := loadNotionYgoDocument(app, first.PageID, documents)
	if err != nil || !document.found {
		return 0, err
	}
	batch, err := loadStructuralMutationBatch(app, first.PageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return 0, err
	}
	metadata := newStructuralMetadataView(batch.doc)
	operations, given := []graphOperation{}, []equationHiddenWords{}
	for _, equation := range equations {
		stands, exists, err := metadata.get(equation.ID)
		if err != nil {
			return 0, err
		}
		if !exists || stands.Type != graphBlockTypeEquation {
			continue
		}
		if expression, _ := stands.Content["expression"].(string); expression != "" {
			continue
		}
		spans, _ := rowPageBlockTextAsItStands(document.doc, equation.ID, false)
		formula := equationFormulaOfWords(spans)
		if formula == "" {
			continue
		}
		content := make(map[string]any, len(stands.Content)+1)
		for key, value := range stands.Content {
			content[key] = value
		}
		content["expression"] = formula
		encoded, err := json.Marshal(content)
		if err != nil {
			return 0, err
		}
		var parentID *string
		if stands.ParentID != "" {
			parent := stands.ParentID
			parentID = &parent
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: equation.ID, ParentID: parentID, Position: equation.Position, Type: graphBlockTypeEquation, Content: encoded,
		}})
		given = append(given, equation)
	}
	if len(given) == 0 {
		return 0, nil
	}
	if _, err := applyStructuralGraphMutation(
		app, batch.doc, first.Owner, first.WorkspaceID, first.PageID, first.Owner, operations, false, nil,
	); err != nil {
		return 0, err
	}
	if err := saveServerStructuralBatch(app, first.Owner, first.PageID, first.Owner, "equation-hidden-words", batch, nil); err != nil {
		return 0, err
	}
	// The words are the formula now: no copy of them stays behind it.
	document.doc.Transact(func(transaction *crdt.Transaction) {
		for _, equation := range given {
			text := transaction.GetText(ygoBlockTextRootPrefix + equation.ID)
			text.Delete(transaction, 0, text.Len())
		}
	})
	if err := saveNotionYgoDocuments(app, leafenSystemAuthorID, documents); err != nil {
		return 0, err
	}
	for _, equation := range given {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_blocks}} SET [[last_edited_by]] = {:by}, [[updated]] = {:updated}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[id]] = {:id}
		`).Bind(dbx.Params{
			"by": equation.LastEditedBy, "updated": equation.Updated,
			"owner": equation.Owner, "pageId": equation.PageID, "id": equation.ID,
		}).Execute(); err != nil {
			return 0, err
		}
	}
	// Its history keeps the blocks as they now stand.
	return len(given), recordPageHistoryRewrite(app, first.PageID, leafenSystemAuthorID, true)
}

// validateEquationHiddenWordsFormula is its check: the tables it reads and
// writes are there.
func validateEquationHiddenWordsFormula(app core.App) error {
	for _, table := range []string{"leafen_blocks", "leafen_ygo_structural_documents", "leafen_ygo_document_states", "leafen_ygo_updates"} {
		if !app.HasTable(table) {
			return fmt.Errorf("equations given their lines' words: the table %s is missing", table)
		}
	}
	return nil
}
