package v3

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/pdfpages"
)

// What givePages is given. The PDF comes as the body alone, or, with what its
// pages are of (seen_sheets.go), as the second part of a multipart/related
// body whose first is {"sheets": …, "cut": …}, as an upload's metadata comes
// before its content. A workbook of a hundred sheets names them in more than
// an address holds on its way through a proxy or a tunnel; a few may still
// come there (?sheets=…&cut=…).

// pagesWordsMost is the most the sheets and the cut may be written in.
const pagesWordsMost = 8 << 20

// errPagesLarge is a PDF larger than the drive reads.
var errPagesLarge = errors.New("drive: the pages are larger than the drive reads")

// givenWords are the sheets and the cut as they came, "" for none.
type givenWords struct{ sheets, cut string }

// readGivenWords reads what the pages given are of, and where their PDF is read from.
func readGivenWords(request *http.Request) (givenWords, io.Reader, error) {
	query := request.URL.Query()
	words := givenWords{sheets: query.Get("sheets"), cut: query.Get("cut")}
	kind, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "multipart/") {
		return words, request.Body, nil
	}
	parts := multipart.NewReader(request.Body, params["boundary"])
	var wanted struct {
		Sheets json.RawMessage `json:"sheets"`
		Cut    json.RawMessage `json:"cut"`
	}
	first, err := parts.NextPart()
	if err == nil {
		err = json.NewDecoder(io.LimitReader(first, pagesWordsMost)).Decode(&wanted)
	}
	if err != nil {
		return words, nil, invalid("The first part is what the pages are of, {\"sheets\": …, \"cut\": …}.")
	}
	media, err := parts.NextPart()
	if err != nil {
		return words, nil, invalid("The second part is the pages, a PDF.")
	}
	return givenWords{sheets: string(wanted.Sheets), cut: string(wanted.Cut)}, media, nil
}

// readGivenPages reads the PDF, of the most the drive reads.
func readGivenPages(body io.Reader) ([]byte, error) {
	given, err := io.ReadAll(io.LimitReader(body, pdfpages.BytesMost+1))
	if err == nil && len(given) > pdfpages.BytesMost {
		err = errPagesLarge
	}
	return given, err
}
