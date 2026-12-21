package app

import (
	"encoding/json"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property made a relation reads its cells' rows by what they name, and a
// relation made text writes its pages as mentions. One made a relation to the
// same database again has the links its cells had, whatever types it was made
// in between and whether by an undo or by hand, but for a cell written since.

// relationElsewhere reports whether a property made a relation by hand points
// to another database than the links a cell had, which are none of its rows.
func relationElsewhere(conversion storedDatabasePropertyConversion, from databasePropertyConversionStored, target map[string]any) bool {
	return conversion.ToType == graphValueTypeRelation && from.valueType == graphValueTypeRelation && !conversion.RestoreOf.Valid &&
		from.config["relationDatabaseId"] != target["relationDatabaseId"]
}

// linked are the links these rows' cells last had, of the newest conversion
// before that kept one's.
func (history databasePropertyConversionHistory) linked(rowIDs []string) map[string]databasePropertyConversionStored {
	linked := map[string]databasePropertyConversionStored{}
	for _, rowID := range rowIDs {
		for _, past := range history.past {
			if kept, found := past.kept[rowID]; found && kept.Type == graphValueTypeRelation {
				linked[rowID] = databasePropertyConversionStored{valueType: kept.Type, value: json.RawMessage(kept.Value), config: past.config}
				break
			}
		}
	}
	return linked
}

// settleDatabasePropertyConversionLinks takes a cell's row off the other side
// of a two-way relation made one again where the cell, written meanwhile, has
// the link no more: that side kept it while this one was of another type.
func settleDatabasePropertyConversionLinks(app core.App, turn databasePropertyConversionTurn) error {
	if len(turn.linked) == 0 {
		return nil
	}
	conversion := turn.conversion
	property, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists {
		return err
	}
	pair := databaseRelationPairOf(conversion.PropertyID, conversion.DataSourceID, property.Type, property.Config)
	if pair == nil || pair.selfPaired(conversion.PropertyID) {
		return nil
	}
	links := []databaseRelationPairLink{}
	for _, cell := range turn.cells() {
		had, found := turn.linked[cell.RowID]
		if !found || had.config["relationDatabaseId"] != property.Config["relationDatabaseId"] {
			continue
		}
		previous, next := []string{}, []string{}
		if json.Unmarshal(had.value, &previous) != nil {
			continue
		}
		if left := turn.produced[cell.RowID]; len(left) > 0 && json.Unmarshal(left, &next) != nil {
			continue
		}
		if _, gone := databaseRelationPairDiff(previous, next); len(gone) > 0 {
			links = append(links, databaseRelationPairLink{RowID: cell.RowID, Remove: gone})
		}
	}
	if len(links) == 0 {
		return nil
	}
	return admitDatabaseRelationPairWork(app, conversion.Owner, conversion.WorkspaceID, conversion.ActorID,
		"property-conversion-links:"+conversion.ID+":"+strconv.Itoa(conversion.Processed),
		[]databaseRelationPairWork{{Kind: databaseRelationPairLinks, Payload: databaseRelationPairPayload{
			SourceDataSourceID: conversion.DataSourceID, PropertyID: conversion.PropertyID,
			TargetDataSourceID: pair.TargetDataSourceID, PairPropertyID: pair.PairPropertyID, Links: links,
		}}})
}

// RelationFrom gives a cell made a relation the rows of the related data
// source its value names (a relation made text and made a relation again
// takes its pages back): the rows its page mentions
// point at, then the rows whose titles its comma-separated words are. What
// names no such row is not kept, so no cell is left holding what a relation
// can't read.
func (conversion *databasePropertyConversion) RelationFrom(raw, spans json.RawMessage) (json.RawMessage, error) {
	mentioned, words, names := conversion.relationNames(raw, spans)
	if !names {
		return nil, nil
	}
	conversion.knowRelationNames(mentioned, words)
	ids, seen := []string{}, map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, id := range mentioned {
		if conversion.relationRows[id] {
			add(id)
		}
	}
	for _, word := range words {
		add(conversion.relationTitles[word])
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return json.Marshal(ids)
}

// relationNames are the pages a cell made a relation mentions and the words
// of the rest of its text, each by itself between commas; names is false
// for a cell that can name no row.
func (conversion *databasePropertyConversion) relationNames(raw, spans json.RawMessage) (mentioned, words []string, names bool) {
	if conversion.relationSource == "" || conversion.names.Rows == nil || len(raw) == 0 || string(raw) == "null" {
		return nil, nil, false
	}
	parsed := []graphTextSpan{}
	_ = json.Unmarshal(spans, &parsed)
	var text strings.Builder
	for _, span := range parsed {
		if span.Mention == "page" {
			mentioned = append(mentioned, span.PageID)
		} else {
			text.WriteString(span.Text)
		}
	}
	read := text.String()
	if len(parsed) == 0 {
		read, _ = conversion.sourceText(raw)
	}
	for _, word := range strings.Split(read, ",") {
		if word = strings.TrimSpace(word); word != "" {
			words = append(words, word)
		}
	}
	return mentioned, words, true
}

// knowRelationNames finds the rows of these ids and titles not looked for
// yet, those of a turn's cells at once (databasePropertyConversionOperations).
func (conversion *databasePropertyConversion) knowRelationNames(ids, titles []string) {
	if conversion.relationRows == nil {
		conversion.relationRows, conversion.relationTitles = map[string]bool{}, map[string]string{}
	}
	ids, titles = unknownNames(ids, conversion.relationRows), unknownNames(titles, conversion.relationTitles)
	if len(ids) == 0 && len(titles) == 0 {
		return
	}
	found := conversion.names.Rows(conversion.relationSource, ids, titles)
	for _, id := range ids {
		conversion.relationRows[id] = found.held[id]
	}
	for _, title := range titles {
		conversion.relationTitles[title] = found.titled[title]
	}
}

// unknownNames are the names, each once, a map holds no answer for.
func unknownNames[Answer any](names []string, known map[string]Answer) []string {
	unknown, seen := []string{}, map[string]bool{}
	for _, name := range names {
		if _, answered := known[name]; !answered && !seen[name] {
			seen[name] = true
			unknown = append(unknown, name)
		}
	}
	return unknown
}

// relationText is a relation's cell as text: its pages' names, which are its
// mentions' and so for a text alone (database_property_conversion_mentions.go).
func (conversion *databasePropertyConversion) relationText(raw json.RawMessage) string {
	if conversion.to != graphValueTypeRichText {
		return ""
	}
	return strings.Join(conversion.relatedPages(raw), ", ")
}

// relatedPages names the pages a relation's value holds, those with a title.
func (conversion *databasePropertyConversion) relatedPages(raw json.RawMessage) []string {
	ids := []string{}
	names := []string{}
	if json.Unmarshal(raw, &ids) != nil || conversion.names.Page == nil {
		return names
	}
	for _, id := range ids {
		if name := conversion.names.Page(id); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// relationSpans gives a relation made text page mentions joined by ", ".
func (conversion *databasePropertyConversion) relationSpans(raw json.RawMessage) []graphTextSpan {
	ids := []string{}
	spans := []graphTextSpan{}
	if json.Unmarshal(raw, &ids) != nil || conversion.names.Page == nil {
		return nil
	}
	for _, id := range ids {
		name := conversion.names.Page(id)
		if name == "" {
			continue
		}
		if len(spans) > 0 {
			spans = append(spans, graphTextSpan{Text: ", "})
		}
		spans = append(spans, graphTextSpan{Text: name, Mention: "page", PageID: id})
	}
	return spans
}
