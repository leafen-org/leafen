package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What a block whose content has its own shape says to fix
// (request_refusal.go): the key of the content as the change names it and
// what it takes, after the block's own words — "Check the table width." and
// "content.tableWidth is 0 to 2000, not 5000". Whether a content is taken is
// each kind's own check to say; these say why it wasn't.

// graphContentRefused refuses a block's content for the reason given.
func graphContentRefused(message, reason string) error {
	return graphRefused(errorCodeGraphInvalid, message, "%s", reason)
}

// graphColorsSaid lists the colors a block or a span takes, as a refusal
// says them.
const graphColorsSaid = "default, gray, brown, orange, yellow, green, blue, purple, pink or red, or one of them with _background"

// jsonFieldNames are the keys a JSON object of record's type takes.
func jsonFieldNames(record any) string {
	kind := reflect.TypeOf(record)
	names := []string{}
	for index := range kind.NumField() {
		if name, _, _ := strings.Cut(kind.Field(index).Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// strictJSONProblem is why a JSON value the request names field doesn't read
// as record, whose keys are all it takes: err is its decoder's, or none where
// more than one value came.
func strictJSONProblem(field string, record any, err error) string {
	if err == nil {
		return field + " is one JSON object, with nothing after it"
	}
	if name, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); unknown {
		return fmt.Sprintf("%s holds %.80s, which it doesn't take: its keys are %s", field, name, jsonFieldNames(record))
	}
	var wrongKind *json.UnmarshalTypeError
	if errors.As(err, &wrongKind) && wrongKind.Field != "" {
		return field + "." + bodyRefusalReason("", err)
	}
	return field + " is a JSON object with the keys " + jsonFieldNames(record)
}

// graphCaptionProblem says why a caption a block's content names field isn't
// one: the span refused and why, or that it is longer than one holds.
func graphCaptionProblem(field string, caption []graphTextSpan) string {
	for index, span := range caption {
		if problem := graphContentTextSpanProblem(span); problem != "" {
			return fmt.Sprintf("%s[%d] %s", field, index, problem)
		}
	}
	return fmt.Sprintf("%s holds at most %s", field, graphRichTextMost(maxGraphTextCharacters))
}

// graphValueSpansProblem says why the formatting beside a property's value
// isn't one: a property of another type takes none.
func graphValueSpansProblem(valueType string, spans []graphTextSpan) string {
	words := maxGraphTextCharacters
	switch valueType {
	case graphValueTypeTitle:
		words = maxGraphTitleRunes
	case graphValueTypeRichText:
	default:
		return "spans go with a title's or a text's value, not a " + valueType + "'s"
	}
	for index, span := range spans {
		if problem := graphContentTextSpanProblem(span); problem != "" {
			return fmt.Sprintf("spans[%d] %s", index, problem)
		}
	}
	return "spans hold at most " + graphRichTextMost(words)
}

// graphDescriptionSpansProblem says why a database's description isn't
// written in its spans: a span refused and why, more than a text holds, or
// texts that don't spell it.
func graphDescriptionSpansProblem(spans []graphTextSpan) string {
	if validGraphBlockCaption(spans) {
		return "descriptionSpans' texts must spell description"
	}
	return "descriptionS" + strings.TrimPrefix(graphValueSpansProblem(graphValueTypeRichText, spans), "s")
}

// graphCaptionOrColorProblem says which of a file block's two the request
// has wrong.
func graphCaptionOrColorProblem(caption []graphTextSpan, color string) string {
	if color != "" && !validNotionBlockColor(color) {
		return fmt.Sprintf("content.color is %s, not %.80q", graphColorsSaid, color)
	}
	return graphCaptionProblem("content.caption", caption)
}

// graphExternalFileProblem says why a file block's link isn't one.
func graphExternalFileProblem(content graphExternalFileBlockContent) string {
	switch {
	case content.Source != graphExternalFileSource:
		return fmt.Sprintf("content.source is %q with the file's address in content.url; a file uploaded here is content.fileId instead", graphExternalFileSource)
	case !validGraphStoredFileAddress(content.URL):
		return graphStoredFileAddressProblem("content.url", content.URL)
	case len([]rune(content.GivenName)) > maxGraphExternalFileNameRunes:
		return fmt.Sprintf("content.givenName is over %d characters", maxGraphExternalFileNameRunes)
	}
	return fmt.Sprintf("content.name is over %d characters", maxGraphExternalFileNameRunes)
}

// graphStoredFileAddressProblem says why an address isn't one a block or a
// value keeps (validGraphStoredFileAddress).
func graphStoredFileAddressProblem(field, address string) string {
	switch {
	case strings.TrimSpace(address) == "":
		return field + " is empty: give the file's web address"
	case len(address) > maxGraphExternalFileURLBytes:
		return fmt.Sprintf("%s is %d bytes, over %d", field, len(address), maxGraphExternalFileURLBytes)
	}
	return fmt.Sprintf("%s is a web address, not %.80q", field, address)
}

// graphFileContentProblem says why an uploaded file's block or value doesn't
// describe it: its name, size, type and hash as the upload gave them, or none
// where a write may leave them to the file (fromFile).
func graphFileContentProblem(content graphFileBlockContent, fromFile bool) string {
	hash, err := hex.DecodeString(content.SHA256)
	problem := ""
	switch {
	case content.Name == "" && !fromFile:
		return "content.name is empty"
	case content.Size < 0:
		problem = "content.size is the file's size in bytes, 0 or more"
	case content.ContentType == "":
		problem = "content.contentType is empty"
	case err != nil || len(hash) != 32 || content.SHA256 != strings.ToLower(content.SHA256):
		problem = "content.sha256 is the file's SHA-256 hash, 64 characters of 0–9 and a–f"
	}
	if fromFile {
		problem += "; leave size, contentType and sha256 out and they are taken from the file"
	}
	return problem
}

// graphImagePresentationProblem says which of how a picture or a PDF is shown
// is out of its bounds (validGraphImagePresentation).
func graphImagePresentationProblem(content graphFileBlockContent) string {
	switch {
	case content.Width != 0 && (content.Width < 1 || content.Width > 1000):
		return fmt.Sprintf("content.width is a number from 1 to 1000, not %v", content.Width)
	case content.SizedWidth != 0 && (content.SizedWidth <= 16 || content.SizedWidth > maxGraphImagePixelSide):
		return fmt.Sprintf("content.sizedWidth is over 16 pixels and at most %d, not %v", maxGraphImagePixelSide, content.SizedWidth)
	case content.BlockWidth != 0 && (content.BlockWidth <= 16 || content.BlockWidth > maxGraphImagePixelSide):
		return fmt.Sprintf("content.blockWidth is over 16 pixels and at most %d, not %v", maxGraphImagePixelSide, content.BlockWidth)
	case !validGraphImagePixelSize(content.PixelWidth, content.PixelHeight):
		return fmt.Sprintf("content.pixelWidth and content.pixelHeight go together, each from 1 to %d", maxGraphImagePixelSide)
	case content.Height != 0 && (content.Height < minGraphBlockBoxHeight || content.Height > maxGraphBlockBoxHeight):
		return fmt.Sprintf("content.height is %d to %d pixels, not %v", minGraphBlockBoxHeight, maxGraphBlockBoxHeight, content.Height)
	case content.Align != "" && content.Align != "left" && content.Align != "center" && content.Align != "right":
		return fmt.Sprintf("content.align is left, center or right, not %.80q", content.Align)
	case utf8.RuneCountInString(content.AltText) > maxGraphTextCharacters:
		return fmt.Sprintf("content.altText is over %d characters", maxGraphTextCharacters)
	}
	return fmt.Sprintf("content.imageLink is an http:// or https:// address, not %.80q", content.ImageLink)
}

// graphExternalPDFProblem says why a linked PDF's block isn't one.
func graphExternalPDFProblem(content graphExternalPDFBlockContent) string {
	switch {
	case !validGraphStoredFileAddress(content.URL):
		return graphStoredFileAddressProblem("content.url", content.URL)
	case !validGraphBlockCaption(content.Caption):
		return graphCaptionProblem("content.caption", content.Caption)
	}
	return graphImagePresentationProblem(graphFileBlockContent{
		Width: content.Width, SizedWidth: content.SizedWidth, Height: content.Height, Align: content.Align,
	})
}

// graphExternalFileValueProblem says why an entry of a files value naming a
// file by its address isn't one.
func graphExternalFileValueProblem(index int, item graphFileValueItem) string {
	at := fmt.Sprintf("value[%d]", index)
	switch {
	case item.FileID != "" || item.Size != 0 || item.ContentType != "" || item.SHA256 != "":
		return at + ` with "source": "external" takes url and name alone; an uploaded file is its fileId without source`
	case item.Name == "":
		return at + ".name is empty"
	case len([]rune(item.Name)) > maxGraphExternalFileNameRunes:
		return fmt.Sprintf("%s.name is over %d characters", at, maxGraphExternalFileNameRunes)
	}
	return graphStoredFileAddressProblem(at+".url", item.URL)
}

// graphAppEmbedProblem says why an app block names no app's block.
func graphAppEmbedProblem(content graphAppEmbedContent, err error) string {
	switch {
	case err != nil:
		return strictJSONProblem("content", content, err)
	case !appIDPattern.MatchString(content.App) || len(content.App) > 200:
		return fmt.Sprintf("content.app is an app's ID, such as com.example.chart, not %.80q", content.App)
	case !appKeyPattern.MatchString(content.Block):
		return fmt.Sprintf("content.block is the key of one of the app's blocks, not %.80q", content.Block)
	case utf8.RuneCountInString(content.Name) > graphAppEmbedNameMaxRunes:
		return fmt.Sprintf("content.name is over %d characters", graphAppEmbedNameMaxRunes)
	}
	return graphCaptionProblem("content.caption", content.Caption)
}

// graphTableProblem says why a table's width, its columns' widths or their
// colors aren't a table's.
func graphTableProblem(content graphTableBlockContent, err error) string {
	switch {
	case err != nil:
		return strictJSONProblem("content", content, err)
	case content.TableWidth < 0 || content.TableWidth > maxGraphTableWidth:
		return fmt.Sprintf("content.tableWidth is the number of columns, 0 to %d, not %d", maxGraphTableWidth, content.TableWidth)
	case len(content.ColumnWidths) > content.TableWidth:
		return fmt.Sprintf("content.columnWidths names %d columns, over content.tableWidth, %d", len(content.ColumnWidths), content.TableWidth)
	}
	for index, width := range content.ColumnWidths {
		if width != 0 && (width < minGraphTableColumnWidth || width > maxGraphTableColumnWidth) {
			return fmt.Sprintf("content.columnWidths[%d] is %d to %d pixels, or 0 to fit its text, not %v",
				index, minGraphTableColumnWidth, maxGraphTableColumnWidth, width)
		}
	}
	return graphTableColorsProblem("content.columnColors", "", content.ColumnColors, content.TableWidth)
}

// graphTableRowProblem says why a row's cells aren't a table's.
func graphTableRowProblem(content graphTableRowBlockContent, err error) string {
	if err != nil {
		return strictJSONProblem("content", content, err)
	}
	return fmt.Sprintf("content.cells holds %d cells, over %d", len(content.Cells), maxGraphTableWidth)
}

// todoDueProblem says why a to-do's due date isn't one.
func todoDueProblem(due graphTodoDue, err error) string {
	switch {
	case err != nil:
		return strictJSONProblem("content.due", due, err)
	case !todoDueDateValue.MatchString(due.Date):
		return fmt.Sprintf("content.due.date is YYYY-MM-DD or YYYY-MM-DDTHH:MM, not %.80q", due.Date)
	case due.DateEnd != "" && !todoDueDateValue.MatchString(due.DateEnd):
		return fmt.Sprintf("content.due.dateEnd is YYYY-MM-DD or YYYY-MM-DDTHH:MM, or left out, not %.80q", due.DateEnd)
	case utf8.RuneCountInString(due.DateTimeZone) > todoDueTimeZoneMaxLen:
		return fmt.Sprintf("content.due.dateTimeZone is over %d characters", todoDueTimeZoneMaxLen)
	}
	return "content.due.dateReminder is " + dateReminderChoices(due.Date) + ", or left out"
}

// dateReminderChoices are the reminders a date takes (validDateMentionReminder),
// as a refusal says them.
func dateReminderChoices(date string) string {
	allowed, day := allDayReminderMinutes, ""
	if dateMentionHasTime(date) {
		allowed, day = timedReminderMinutes, ", or day for 9:00 that day"
	}
	minutes := make([]string, 0, len(allowed))
	for _, minute := range allowed {
		minutes = append(minutes, strconv.Itoa(minute))
	}
	return "the minutes before it, as text: " + strings.Join(minutes, ", ") + day
}

// graphTableColorsProblem says which of a row's own color, the request's
// content.color, or a list of colors isn't one a table takes, or that the
// list names more than the table has.
func graphTableColorsProblem(field, own string, colors []string, most int) string {
	at, wrong := "content.color", own
	if validGraphTableColor(own) {
		if len(colors) > most {
			return fmt.Sprintf("%s names %d, over the %d there are", field, len(colors), most)
		}
		for index, color := range colors {
			if !validGraphTableColor(color) {
				at, wrong = fmt.Sprintf("%s[%d]", field, index), color
				break
			}
		}
	}
	return fmt.Sprintf(`%s is "" for none, or gray, brown, orange, yellow, green, blue, purple, pink or red, or one of them with _background, not %.80q`, at, wrong)
}

// graphTableCellSpanProblem says why a piece of a cell's text isn't one a cell
// keeps: the comments and suggestions on its words are the server's to write.
func graphTableCellSpanProblem(column, index int, span graphTextSpan) string {
	at := fmt.Sprintf("content.cells[%d][%d] ", column, index)
	span.CommentID, span.Suggestion, span.SuggestionID, span.SuggestionBefore, span.SuggestionAlso = "", "", "", "", ""
	return at + firstNonempty(graphContentTextSpanProblem(span), "has a comment or a suggestion that isn't as it was read")
}

// graphTableCellSpansProblem says what a row's merged cells hold.
func graphTableCellSpansProblem(width int) string {
	return fmt.Sprintf("content.cellSpans lists the row's merged cells in their order, apart from one another and within its %d cells: "+
		`{"column": its first cell, from 0, "columns": 1 or more, "rows": 1 to %d}, two cells or more each`, width, maxGraphTableCellSpanRows)
}
