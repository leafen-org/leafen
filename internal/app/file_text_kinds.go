package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/filetext"
)

// fileTextKind is which reader a file takes, by its type or else its name
// (internal/filetext, which the services beside the documents read files
// with too).
func fileTextKind(contentType, name string) string {
	return filetext.KindOf(contentType, name)
}

// fileTextCandidateSQL picks the files fileTextKind gives a reader.
func fileTextCandidateSQL(file string, params dbx.Params) string {
	types, _ := json.Marshal(filetext.ContentTypes())
	extensions, _ := json.Marshal(filetext.Extensions())
	params["fileTextTypes"], params["fileTextExtensions"] = string(types), string(extensions)
	return `(` + file + `.[[content_type]] IN (SELECT [[value]] FROM json_each({:fileTextTypes}))
		OR EXISTS (SELECT 1 FROM json_each({:fileTextExtensions}) [[extension]]
			WHERE lower(` + file + `.[[original_name]]) LIKE '%' || [[extension]].[[value]]))`
}
