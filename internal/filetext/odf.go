package filetext

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"strings"
)

// The words of OpenDocument files — LibreOffice's text, spreadsheet and
// presentation — are read as those of Office files are
// (filetext.go): each is a zip whose content.xml holds the
// paragraphs and headings of the text, the cells of the sheets and the text
// of the slides, each a paragraph, and a spreadsheet's sheet names, as an
// xlsx's are read. A file locked by a password keeps its words.

// odfText reads an OpenDocument file's content, a paragraph a line.
func odfText(archive *zip.Reader, kind string, collected *textCollector) error {
	parts := zipParts(archive)
	if manifest, ok := parts["META-INF/manifest.xml"]; ok {
		if locked, err := odfEncrypted(manifest, collected); err != nil || locked {
			return err
		}
	}
	content, ok := parts["content.xml"]
	if !ok {
		return nil
	}
	reader, err := content.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	part := collected.part(reader)
	decoder := xml.NewDecoder(part)
	decoder.Strict = false
	line := strings.Builder{}
	depth := 0
	for !collected.done() {
		token, err := decoder.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			if part.stopped {
				break
			}
			return err
		}
		switch element := token.(type) {
		case xml.StartElement:
			if suggestedEdits[element.Name.Space+":"+element.Name.Local] {
				collected.suggested = true
			}
			switch element.Name.Local {
			case "table":
				for _, attribute := range element.Attr {
					if kind == "ods" && attribute.Name.Local == "name" {
						collected.add(attribute.Value)
					}
				}
			case "p", "h":
				depth++
			// Spaces, tabs and line breaks are elements of their own.
			case "s", "tab":
				line.WriteByte(' ')
			case "line-break":
				line.WriteByte('\n')
			}
		case xml.EndElement:
			if (element.Name.Local == "p" || element.Name.Local == "h") && depth > 0 {
				depth--
				if depth == 0 {
					collected.add(line.String())
					line.Reset()
				}
			}
		case xml.CharData:
			if depth > 0 {
				line.Write(element)
				// A paragraph that runs on without end is taken in pieces.
				if line.Len() > maxLineBytes {
					collected.add(line.String())
					line.Reset()
				}
			}
		}
	}
	collected.add(line.String())
	return nil
}

// odfEncrypted is whether an OpenDocument file's manifest says its parts are
// encrypted.
func odfEncrypted(manifest *zip.File, collected *textCollector) (bool, error) {
	reader, err := manifest.Open()
	if err != nil {
		return false, err
	}
	defer reader.Close()
	data, err := io.ReadAll(collected.part(reader))
	return strings.Contains(string(data), "encryption-data"), err
}
