package filetext

import (
	"path"
	"slices"
	"sort"
	"strings"
)

// types and extensions are the files whose words are read, and the reader
// each takes, by type or else by name.
var (
	types = map[string]string{
		"application/pdf": "pdf",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   "docx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         "xlsx",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
		"application/hwp+zip": "hwpx", "application/vnd.hancom.hwpx": "hwpx", "application/haansofthwpx": "hwpx",
		"application/x-hwp": "hwp", "application/haansofthwp": "hwp", "application/vnd.hancom.hwp": "hwp",
		"application/vnd.oasis.opendocument.text":         "odt",
		"application/vnd.oasis.opendocument.spreadsheet":  "ods",
		"application/vnd.oasis.opendocument.presentation": "odp",
		"application/msword":                              "doc", "application/vnd.ms-excel": "xls", "application/vnd.ms-powerpoint": "ppt",
	}
	extensions = []string{".pdf", ".docx", ".xlsx", ".pptx", ".hwp", ".hwpx", ".odt", ".ods", ".odp", ".doc", ".xls", ".ppt"}
)

// KindOf is which reader a file takes, by its content type or else its
// name's ending, "" for a file no reader takes.
func KindOf(contentType, name string) string {
	if kind, known := types[strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))]; known {
		return kind
	}
	extension := strings.ToLower(path.Ext(name))
	for _, known := range extensions {
		if extension == known {
			return extension[1:]
		}
	}
	return ""
}

// ContentTypes are the content types KindOf gives a reader, sorted, for
// picking a store's files to read.
func ContentTypes() []string {
	names := make([]string, 0, len(types))
	for name := range types {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Extensions are the name endings KindOf gives a reader, each with its dot.
func Extensions() []string {
	return slices.Clone(extensions)
}
