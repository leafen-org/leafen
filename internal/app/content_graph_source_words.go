package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's name or description written with the words its writer typed on
// (base) is refused where the database holds others by now — another person's,
// another tab's, an agent's, or some written while this writer was offline —
// as a block's content is: written whole, it took what they wrote since away
// without a word. The writer's screen puts both's words together and writes
// them over what the database holds (web/src/lib/sourceWordsOver.ts). A
// source written without a base, as before, is taken whole. One of another page
// is told nothing of here, what its name isn't either: the write is refused as
// any to it is.

var errGraphSourceWordsConflict = graphConflictError(errorCodeGraphRevisionConflict, "The database's name or description changed elsewhere. Try again.")

// graphSourceWordsHeld refuses a source's words typed on others than the
// database holds, and gives the operations without what they were typed on. The
// words are told apart as the writer reads them: a mention closed to them
// stands in marks, so what they say they typed on tells nothing of its name.
func graphSourceWordsHeld(app core.App, ownerID, writerID, pageID string, operations []graphOperation) ([]graphOperation, error) {
	resolved, copied := operations, false
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertDataSource || operation.DataSource == nil || operation.DataSource.Base == nil {
			continue
		}
		source := *operation.DataSource
		base := *source.Base
		source.Base = nil
		held, found, err := graphSourceWordsAsRead(app, ownerID, writerID, pageID, source.ID)
		if err != nil {
			return nil, err
		}
		if found {
			title := !source.TitleOmitted && base.Title != nil && !held.title.says(*base.Title, base.TitleSpans) && !held.title.says(source.Title, source.TitleSpans)
			description := source.Description != nil && base.Description != nil && !held.description.says(*base.Description, base.DescriptionSpans) &&
				!held.description.says(*source.Description, source.DescriptionSpans)
			if title || description {
				return nil, errGraphSourceWordsConflict
			}
		}
		if !copied {
			resolved, copied = append([]graphOperation(nil), operations...), true
		}
		resolved[index] = graphOperation{Kind: graphOperationKindUpsertDataSource, DataSource: &source}
	}
	return resolved, nil
}

// graphReadWords are a name's or a description's words and their formatting.
type graphReadWords struct {
	text  string
	spans any
}

// says is whether they are these words, formatted as they are; no formatting at all is told as none.
func (words graphReadWords) says(text string, spans []graphTextSpan) bool {
	return words.text == text && graphViewValuesEqual(graphReadPlain(words.spans), graphReadPlain(graphFormattedSpans(spans)))
}

// graphFormattedSpans are spans as a graph is read with them, none where they hold words alone.
func graphFormattedSpans(spans []graphTextSpan) any {
	plain := true
	for _, span := range spans {
		plain = plain && span == graphTextSpan{Text: span.Text}
	}
	encoded, err := json.Marshal(spans)
	if plain || err != nil {
		return nil
	}
	var read any
	if json.Unmarshal(encoded, &read) != nil {
		return nil
	}
	return read
}

func graphSourceWordsAsRead(app core.App, ownerID, writerID, pageID, sourceID string) (held struct{ title, description graphReadWords }, found bool, err error) {
	title, titleSpans, description, descriptionSpans := "", "", "", ""
	err = app.DB().NewQuery(`SELECT [[title]], [[title_spans]], [[description]], [[description_spans]] FROM {{leafen_data_sources}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[id]] = {:id}`).
		Bind(dbx.Params{"owner": ownerID, "page": pageID, "id": sourceID}).Row(&title, &titleSpans, &description, &descriptionSpans)
	if errors.Is(err, sql.ErrNoRows) {
		return held, false, nil
	}
	if err != nil {
		return held, false, err
	}
	closer := readerCloser(app, writerID)
	read := func(words, spans string) graphReadWords {
		formatted := []graphTextSpan{}
		if spans != "" && json.Unmarshal([]byte(spans), &formatted) != nil {
			return graphReadWords{text: words}
		}
		value := map[string]any{"words": words, "spans": graphFormattedSpans(formatted)}
		graphNameAsRead(value, "words", "spans", closer)
		text, _ := value["words"].(string)
		return graphReadWords{text: text, spans: value["spans"]}
	}
	held.title, held.description = read(title, titleSpans), read(description, descriptionSpans)
	return held, true, nil
}
