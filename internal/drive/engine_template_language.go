package drive

// A new Word file starts in the language its person reads Leafen in: the blank
// file's default language, in its styles, is theirs where it isn't English, and
// its paragraphs read from the right where the language does (Arabic, Hebrew). A
// new spreadsheet's first sheet is named in it (시트1), and a new presentation's
// empty boxes ask for a title and text in it (engine_template_prompts.go). The
// office's home, its File › New, the drive's New menu and a device keeping the
// blank file to start one without a connection all ask the server for it, so it
// is decided here once.

import (
	"archive/zip"
	"bytes"
	"io"
	"regexp"

	"golang.org/x/text/language"
)

// docxType is the type a Word file is kept as.
const docxType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"

// xlsxType is the type a spreadsheet is kept as.
const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// firstSheetNames is a new spreadsheet's first sheet's name by language;
// English keeps the blank file's Sheet1. The spreadsheet engine names the
// sheets added after it the same way (its catalog's "Sheet name|Sheet{n}",
// craft-patches/gridcraft/0003).
var firstSheetNames = map[string]string{"ko": "시트1"}

// blankFirstSheet is the blank spreadsheet's one sheet in its workbook.
var blankFirstSheet = regexp.MustCompile(`<sheet name="Sheet1"`)

// defaultLanguage is the first language a Word file's styles name: their
// defaults', which every paragraph without its own takes.
var defaultLanguage = regexp.MustCompile(`<w:lang\b[^>]*/>`)

// paragraphDefaults is where a Word file's styles say what every paragraph
// without its own starts as, up to where its direction stands among them.
var paragraphDefaults = regexp.MustCompile(`<w:pPrDefault><w:pPr>(?:<w:widowControl/>)?`)

// readsFromRight says whether a language's lines start at the right.
func readsFromRight(code string) bool {
	tag, err := language.Parse(code)
	if err != nil {
		return false
	}
	script, _ := tag.Script()
	return script.String() == "Arab" || script.String() == "Hebr"
}

// wordLanguage is a Leafen language code ("ko", "zh-Hans") as Word names one,
// with its region ("ko-KR", "zh-CN"), and whether it is written in East Asian
// letters, which Word keeps a language of their own for; "" for English, which
// the blank file already is, and for a code that isn't one.
func wordLanguage(code string) (string, bool) {
	tag, err := language.Parse(code)
	if err != nil {
		return "", false
	}
	base, _ := tag.Base()
	region, _ := tag.Region()
	if base.String() == "en" || base.String() == "und" || region.String() == "ZZ" {
		return "", false
	}
	name := base.String()
	return name + "-" + region.String(), name == "ko" || name == "ja" || name == "zh"
}

// blankInLanguage is a blank file (blank.docx, blank.xlsx, blank.pptx) in the
// language a person reads Leafen in — the Word file's default language, the
// spreadsheet's first sheet's name, the presentation's prompts — its other
// parts as they are; nil where it stays as it is (English, a language without
// its own words, or a file this can't read).
func blankInLanguage(name string, blank []byte, code string) []byte {
	if name == "blank.pptx" {
		return blankPresentationInLanguage(blank, code)
	}
	part, find, said := "", (*regexp.Regexp)(nil), ""
	switch name {
	case "blank.docx":
		tag, eastAsian := wordLanguage(code)
		if tag == "" {
			return nil
		}
		part, find, said = "word/styles.xml", defaultLanguage, `<w:lang w:val="`+tag+`"/>`
		if eastAsian {
			said = `<w:lang w:val="` + tag + `" w:eastAsia="` + tag + `"/>`
		}
		if readsFromRight(code) {
			// A file of these languages names them as its complex-script language, and its paragraphs start at the right.
			said = `<w:lang w:val="` + tag + `" w:bidi="` + tag + `"/>`
			return rewriteParts(blank, func(name string, content []byte) ([]byte, bool) {
				if name != part || !find.Match(content) || !paragraphDefaults.Match(content) {
					return content, false
				}
				at := find.FindIndex(content)
				next := append(append(append([]byte{}, content[:at[0]]...), said...), content[at[1]:]...)
				at = paragraphDefaults.FindIndex(next)
				return append(append(append([]byte{}, next[:at[1]]...), "<w:bidi/>"...), next[at[1]:]...), true
			})
		}
	case "blank.xlsx":
		tag, err := language.Parse(code)
		if err != nil {
			return nil
		}
		base, _ := tag.Base()
		sheet := firstSheetNames[base.String()]
		if sheet == "" {
			return nil
		}
		part, find, said = "xl/workbook.xml", blankFirstSheet, `<sheet name="`+sheet+`"`
	default:
		return nil
	}
	return rewriteParts(blank, func(name string, content []byte) ([]byte, bool) {
		if name != part {
			return content, false
		}
		at := find.FindIndex(content)
		if at == nil {
			return content, false
		}
		return append(append(append([]byte{}, content[:at[0]]...), said...), content[at[1]:]...), true
	})
}

// rewriteParts is a blank file with each of its parts as change answers it,
// its others as they are; nil where change changed none or the file can't be
// read.
func rewriteParts(blank []byte, change func(name string, content []byte) ([]byte, bool)) []byte {
	read, err := zip.NewReader(bytes.NewReader(blank), int64(len(blank)))
	if err != nil {
		return nil
	}
	var out bytes.Buffer
	write := zip.NewWriter(&out)
	changed := false
	for _, file := range read.File {
		opened, err := file.Open()
		if err != nil {
			return nil
		}
		content, err := io.ReadAll(opened)
		_ = opened.Close()
		if err != nil {
			return nil
		}
		if next, did := change(file.Name, content); did {
			content, changed = next, true
		}
		header := file.FileHeader
		into, err := write.CreateHeader(&header)
		if err != nil {
			return nil
		}
		if _, err := into.Write(content); err != nil {
			return nil
		}
	}
	if write.Close() != nil || !changed {
		return nil
	}
	return out.Bytes()
}
