package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type storedFileTypeAdmissionError struct {
	code string
}

func (failure *storedFileTypeAdmissionError) Error() string {
	return failure.code
}

// admitStoredFileType is the type Leafen keeps a file of this name as. Any
// file is kept: what a browser could run is never served
// as it is, which product_file_served_type.go decides for every stored file.
// Only a type that isn't a valid media type is refused. Two kinds keep their
// type only where the server serves them safely: HTML, named so, in a build
// with the app platform, to open only in a frame with no origin
// (docs/app-platform.md 14), and an SVG drawing, served as the drawing the
// server cleans (servedfiles.CleanDrawing). HTML otherwise is a plain file.
func admitStoredFileType(name string, contentType string) (string, error) {
	normalized, err := normalizeStoredFileContentType(contentType)
	if err != nil {
		return "", err
	}
	if _, html := sandboxedHTMLExtensions[storedFileExtension(name)]; html && appPlatformAvailable &&
		(normalized == sandboxedHTMLContentType || normalized == defaultFileContentType) {
		return sandboxedHTMLContentType, nil
	}
	if svgDrawingFile(name, normalized) {
		return cleanedSVGContentType, nil
	}
	if normalized == sandboxedHTMLContentType {
		return defaultFileContentType, nil
	}
	return normalized, nil
}

// storedFileExtension is a file name's extension, lowercase, without its dot.
func storedFileExtension(name string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(name))), ".")
}

func normalizeStoredFileContentType(contentType string) (string, error) {
	base, _, _ := strings.Cut(contentType, ";")
	normalized := strings.ToLower(strings.TrimSpace(base))
	if normalized == "" {
		normalized = defaultFileContentType
	}
	if len(normalized) > maxFileContentTypeLength || !validStoredFileContentType(normalized) {
		return "", &storedFileTypeAdmissionError{code: errorCodeFileContentTypeInvalid}
	}
	return normalized, nil
}

func validStoredFileContentType(value string) bool {
	major, minor, found := strings.Cut(value, "/")
	return found && validStoredFileContentTypeToken(major) && validStoredFileContentTypeToken(minor)
}

func validStoredFileContentTypeToken(value string) bool {
	if value == "" {
		return false
	}
	for index, current := range value {
		if current >= 'a' && current <= 'z' || current >= '0' && current <= '9' {
			continue
		}
		if index > 0 && (current == '.' || current == '+' || current == '-') {
			continue
		}
		return false
	}
	return true
}

// storedFileTypeRefusal is what a file sent with a type that isn't one is told.
var storedFileTypeRefusal = refusalMessage("Check the file type.",
	fmt.Sprintf("contentType is a media type such as image/png, up to %d characters, or left out", maxFileContentTypeLength))

func storedFileTypeAdmissionCode(err error) string {
	var failure *storedFileTypeAdmissionError
	if errors.As(err, &failure) {
		return failure.code
	}
	return ""
}
