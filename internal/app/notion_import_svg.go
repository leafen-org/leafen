package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"path"
	"strings"

	"leafen.org/leafen/internal/servedfiles"
)

// A Notion migration cleans an SVG drawing of what could run or reach out as
// it brings it (servedfiles.CleanDrawing), so the file it keeps is the
// drawing. The scan names each one a migration brings beforehand.

// svgDrawingFile is a file named or typed as an SVG drawing (not a
// compressed one, which is a plain file).
func svgDrawingFile(name, contentType string) bool {
	base, _, _ := strings.Cut(contentType, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	_, named := cleanedSVGExtensions[strings.TrimPrefix(strings.ToLower(path.Ext(strings.TrimSpace(name))), ".")]
	return base == cleanedSVGContentType ||
		named && (base == "" || base == defaultFileContentType || base == "text/xml" || base == "application/xml")
}

// readNotionImportSVG reads an SVG whole and gives its cleaned drawing, typed
// as one; one too large to clean, or not an SVG drawing, comes as the plain
// file it is, as any file is kept.
func readNotionImportSVG(body io.Reader) (io.Reader, string, error) {
	data, err := io.ReadAll(io.LimitReader(body, servedfiles.MaxDrawing+1))
	if err != nil {
		return nil, "", &notionFileFetchFailure{code: errorCodeNotionImportFileTransient, kind: "transient"}
	}
	if cleaned, err := servedfiles.CleanDrawing(data); err == nil {
		return bytes.NewReader(cleaned), cleanedSVGContentType, nil
	}
	return io.MultiReader(bytes.NewReader(data), body), defaultFileContentType, nil
}

// notionMigrationSVGIssue names, in the scan, an SVG file and its page, so a
// person knows before the import it comes cleaned.
func notionMigrationSVGIssue(change *notionMigrationScanChange, pageID string, block notionProviderObject) {
	if !notionImportFileSourceKind(block.Type) || len(block.Payload) == 0 {
		return
	}
	fields := struct {
		Name string `json:"name"`
		File struct {
			URL string `json:"url"`
		} `json:"file"`
	}{}
	if json.Unmarshal(block.Payload, &fields) != nil {
		return
	}
	name := strings.TrimSpace(fields.Name)
	if name == "" {
		if parsed, err := url.Parse(fields.File.URL); err == nil {
			name = path.Base(parsed.Path)
		}
	}
	if !strings.EqualFold(path.Ext(name), ".svg") {
		return
	}
	change.issues = append(change.issues, notionMigrationIssue{Code: notionImportIssueSVGCleaned, SourceID: pageID, Detail: name})
}

func init() {
	notionMigrationReportText[accountLanguageKo]["issue:"+notionImportIssueSVGCleaned] = "스크립트·외부 연결을 빼고 옮긴 SVG 파일 %d개"
	notionMigrationReportText[accountLanguageEn]["issue:"+notionImportIssueSVGCleaned] = "%d SVG files brought without their scripts and outside links"
}
