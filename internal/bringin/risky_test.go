package bringin

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

const (
	pngBytes = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"
	pdfBytes = "%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"
)

// windowsBytes are the first bytes of a Windows program.
func windowsBytes() string {
	head := make([]byte, 256)
	copy(head, "MZ\x90\x00\x03")
	binary.LittleEndian.PutUint32(head[60:], 128)
	copy(head[128:], "PE\x00\x00")
	return string(head)
}

type named struct{ name, bytes string }

func zipOf(t *testing.T, files ...named) string {
	t.Helper()
	var written bytes.Buffer
	to := zip.NewWriter(&written)
	for _, file := range files {
		entry, err := to.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = entry.Write([]byte(file.bytes))
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return written.String()
}

const wordTypes = `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`

func wordOf(t *testing.T, more ...named) string {
	return zipOf(t, append([]named{{"[Content_Types].xml", wordTypes}, {"word/document.xml", "<w:document/>"}}, more...)...)
}

// oleOf is an old document of these streams, each whole in sectors of its own.
func oleOf(class string, streams ...named) string {
	const sector = 512
	sectors, next := [][]byte{}, []uint32{}
	add := func(held []byte) uint32 {
		first := uint32(len(sectors))
		for at := 0; at < max(len(held), 1); at += sector {
			one := make([]byte, sector)
			copy(one, held[min(at, len(held)):])
			sectors = append(sectors, one)
			next = append(next, uint32(len(sectors)))
		}
		next[len(next)-1] = oleEnd
		return first
	}
	directory := []byte{}
	entry := func(name string, kind byte, start uint32, size int) {
		one := make([]byte, 128)
		letters := utf16.Encode([]rune(name))
		for index, letter := range letters {
			binary.LittleEndian.PutUint16(one[index*2:], letter)
		}
		binary.LittleEndian.PutUint16(one[64:], uint16(len(letters)*2+2))
		one[66] = kind
		if kind == 5 {
			copy(one[80:], class)
		}
		binary.LittleEndian.PutUint32(one[116:], start)
		binary.LittleEndian.PutUint32(one[120:], uint32(size))
		directory = append(directory, one...)
	}
	entry("Root Entry", 5, oleEnd, 0)
	for _, stream := range streams {
		if stream.bytes == "" {
			entry(stream.name, 1, 0, 0)
			continue
		}
		entry(stream.name, 2, add([]byte(stream.bytes)), len(stream.bytes))
	}
	directoryAt := add(directory)
	table := make([]byte, 0, sector)
	next = append(next, 0xfffffffd)
	for _, one := range next {
		table = binary.LittleEndian.AppendUint32(table, one)
	}
	for len(table) < sector {
		table = binary.LittleEndian.AppendUint32(table, 0xffffffff)
	}
	head := bytes.Repeat([]byte{0xff}, sector)
	copy(head, oleMagic)
	clear(head[8:76])
	binary.LittleEndian.PutUint16(head[30:], 9)
	binary.LittleEndian.PutUint16(head[32:], 6)
	binary.LittleEndian.PutUint32(head[44:], 1)
	binary.LittleEndian.PutUint32(head[48:], directoryAt)
	binary.LittleEndian.PutUint32(head[60:], oleEnd)
	binary.LittleEndian.PutUint32(head[68:], oleEnd)
	binary.LittleEndian.PutUint32(head[76:], uint32(len(sectors)))
	return string(head) + string(bytes.Join(append(sectors, table), nil))
}

// sheetRecords are an old workbook's first records: a sheet of a kind, then what comes after.
func sheetRecords(sheet byte, more ...byte) string {
	return "\x09\x08\x04\x00\x00\x06\x05\x00" + "\x85\x00\x0a\x00\x00\x00\x00\x00\x00" + string(sheet) + "\x01\x00\x00A" + string(more) + "\x0a\x00\x00\x00"
}

// hangulScript is a script as a Hangul document keeps it, not packed.
func hangulScript(texts ...string) string {
	held := []byte{}
	for index := range 4 {
		letters := []uint16{}
		if index < len(texts) {
			letters = utf16.Encode([]rune(texts[index]))
		}
		held = binary.LittleEndian.AppendUint32(held, uint32(len(letters)))
		for _, letter := range letters {
			held = binary.LittleEndian.AppendUint16(held, letter)
		}
	}
	return string(binary.LittleEndian.AppendUint32(held, 0xffffffff))
}

// twoBytes is a text as UTF-16 writes it.
func twoBytes(text string) string {
	written := []byte{0xff, 0xfe}
	for _, letter := range utf16.Encode([]rune(text)) {
		written = binary.LittleEndian.AppendUint16(written, letter)
	}
	return string(written)
}

func riskySamples(t *testing.T) map[RiskyKind][]named {
	word := wordOf(t)
	photos := zipOf(t, named{"사진/1.png", pngBytes}, named{"사진/2.png", pngBytes})
	setup := zipOf(t, named{"setup.exe", "x"})
	locked := []byte(photos)
	locked[6] |= 1
	locked[bytes.Index(locked, []byte("PK\x01\x02"))+8] |= 1
	renamed := bytes.Replace([]byte(setup), []byte("setup.exe"), []byte("setup.txt"), 1)
	return map[RiskyKind][]named{
		RiskyProgram: {
			{"설치.exe", windowsBytes()}, {"영수증.pdf", windowsBytes()}, {"사진\u202egnp.exe", windowsBytes()}, {"README", "\x7fELF\x02\x01\x01"},
			{"a.pdf.exe", pdfBytes}, {"a.exe.", "x"}, {"a.exe ", "x"}, {"a.exe .\u00a0", "x"}, {"A.EXE", "x"}, {"a.e\u200bxe", "x"}, {"a.e\u200dxe", "x"},
			{"run", "#!/bin/sh\necho hi\n"}, {"바로가기.lnk", "x"}, {"바로가기", "\x4c\x00\x00\x00\x01\x14\x02\x00\x00"}, {"열기.url", "[InternetShortcut]\n"},
			{"열기.webloc", "<plist/>"}, {"설정.reg", "x"}, {"화면.scr", "x"}, {"도구.command", "echo"}, {"앱.jar", photos}, {"확장.oxt", photos}, {"갱신.msu", "x"},
			{"글.docx", zipOf(t, named{"META-INF/MANIFEST.MF", "x"}, named{"A.class", "\xca\xfe\xba\xbe"})}, {"게임.zip", zipOf(t, named{"AndroidManifest.xml", "x"})},
			{"디스크", strings.Repeat("\x01", 4096) + "koly" + strings.Repeat("\x00", 508)}, {"맥", "\xcf\xfa\xed\xfe\x07"}, {"둘", "\xca\xfe\xba\xbe\x00"},
			{"설치.doc", oleOf("\x84\x10\x0c\x00" + installerRest)},
			{"오래된", "MZ\x01\x00\x02\x00" + strings.Repeat("\x00", 100)}, {`..\..\a.exe`, "x"}, {"dir/a.exe", "x"},
		},
		RiskyMacro: {
			{"가계부.docm", word}, {"가계부.docx", wordOf(t, named{"word/vbaProject.bin", "x"})}, {"표.xlsx", wordOf(t, named{"xl/macrosheets/sheet1.xml", "x"})},
			{"글.docx", zipOf(t, named{"[Content_Types].xml", strings.ReplaceAll(wordTypes, "document.main", "document.macroEnabled.main")})},
			{"글.docx", zipOf(t, named{"[Content_Types].xml", strings.ReplaceAll(wordTypes, "document.main", "document.macro&#x45;nabled.main")})},
			{"글.docx", zipOf(t, named{"[Content_Types].xml", twoBytes(strings.ReplaceAll(wordTypes, "document.main", "document.macroEnabled.main"))})},
			{"글.docx", wordOf(t, named{"word/other.bin", "x"}, named{"word/_rels/document.xml.rels", `<Relationship Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" Target="other.bin"/>`})},
			{"글.docx", wordOf(t, named{"word/_rels/settings.xml.rels", `<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/attachedTemplate" Target="https://a.test/t.dotm" TargetMode="External"/>`})},
			{"계산.xls", oleOf("", named{"Workbook", sheetRecords(0)}, named{"_VBA_PROJECT_CUR", ""}, named{"VBA", ""}, named{"_VBA_PROJECT", "x"})},
			{"글.doc", oleOf("", named{"WordDocument", "x"}, named{"Macros", ""})}, {"옛 매크로.xls", oleOf("", named{"Workbook", sheetRecords(1)})},
			{"발표.ppt", oleOf("", named{"PowerPoint Document", "\x0f\x00\xff\x03\x14\x00\x00\x00\x02\x00\x00\x04\x0c\x00\x00\x00\x01\x00\x00\x00\x01\x00\x00\x00\x02\x00\x00\x00"})},
			{"표.ods", zipOf(t, named{"mimetype", "application/vnd.oasis.opendocument.spreadsheet"}, named{"Basic/Standard/Module1.xml", "Sub Main"})},
			{"표.odt", zipOf(t, named{"mimetype", "application/vnd.oasis.opendocument.text"}, named{"Scripts/python/a.py", "print()"})},
			{"공문.hwp", oleOf("", named{"FileHeader", "x"}, named{"DocInfo", "x"}, named{"Scripts", ""}, named{"DefaultJScript", hangulScript("", "function OnDocument_Open()\r\n{\r\n\tRun(1);\r\n}")})},
		},
		RiskyPacked: {
			{"앱.zip", setup}, {"둘.zip", zipOf(t, named{"in.zip", setup})}, {"셋.zip", zipOf(t, named{"a.zip", zipOf(t, named{"b.zip", photos})})},
			{"속.zip", zipOf(t, named{"영수증.pdf", windowsBytes()})}, {"앱 묶음.zip", zipOf(t, named{"도구.app/Contents/a", "x"})},
			{"이름.zip", string(renamed)}, {"매크로.zip", zipOf(t, named{"가계부.docx", wordOf(t, named{"word/vbaProject.bin", "x"})})},
			{"자료.zip", string(locked)}, {"자료.7z", "7z\xbc\xaf\x27\x1c"}, {"자료.rar", "Rar!\x1a\x07\x01\x00"}, {"자료.txt", "7z\xbc\xaf\x27\x1c"}, {"자료.tar.gz", "\x1f\x8b\x08"},
			{"사진.png", pngBytes + photos}, {"목록이 망가진.zip", photos[:len(photos)-30]}, {"빈.zip", "not a zip"}, {"붙인.zip", "junk before" + photos},
			{"암호.docx", oleOf("", named{"EncryptionInfo", "x"}, named{"EncryptedPackage", "x"})}, {"깨진.doc", oleMagic + strings.Repeat("\x00", 600)},
		},
		"": {
			{"사진.png", pngBytes}, {"안내.pdf", pdfBytes}, {"메모.txt", "MZ세대\n둘째 줄도 글이다\n"}, {"메모.txt", "MZ"}, {"설명.exe에 대하여.docx", word}, {"README", "read me\n"},
			{"exe.txt", "x"}, {"제목.md", "# !중요\n"}, {"제목.md", "#!중요한 것\n"}, {"사진.png", pngBytes + "PK\x05\x06 and no archive"},
			{"글.docx", wordOf(t, named{"word/_rels/document.xml.rels", `<Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://a.test" TargetMode="External"/>`})}, {"사진.zip", photos}, {"보고서.docx", word}, {"표.xlsx", wordOf(t, named{"xl/worksheets/sheet1.xml", "<f>SUM(A1)</f>"})},
			{"계산.xls", oleOf("", named{"Workbook", sheetRecords(0)})}, {"링크 모음.md", "[a](https://example.test)"},
			{"그림.svg", "<svg><script>alert(1)</script></svg>"}, {"칸.html", "<script>fetch('/')</script>"}, {"둘.zip", zipOf(t, named{"사진.zip", photos})},
			{"빈 것.txt", ""}, {"빈.zip", "PK\x05\x06" + strings.Repeat("\x00", 18)}, {"발표.ppt", oleOf("", named{"PowerPoint Document", "\x02\x00\x00\x04\x0c\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x00\x00"})},
			{"자료.zip", zipOf(t, named{"발표.pptx", wordOf(t, named{"ppt/embeddings/표.xlsx", wordOf(t)})}, named{"example.com/index.html", "<p>"})},
			{"공문.hwp", oleOf("", named{"FileHeader", "x"}, named{"DocInfo", "x"}, named{"Scripts", ""}, named{"DefaultJScript", hangulScript()})},
			{"공문.hwp", oleOf("", named{"FileHeader", "x"}, named{"DocInfo", "x"}, named{"Scripts", ""}, named{"DefaultJScript",
				hangulScript("var Documents = XHwpDocuments;\r\nvar Document = Documents.Active_XHwpDocument;\r\n", "function OnDocument_New()\r\n{\r\n\t//todo : \r\n}\r\n\r\nfunction OnDocument_Open()\r\n{\r\n\t//todo : \r\n}\r\n")})},
			{"표.ods", zipOf(t, named{"mimetype", "x"}, named{"Basic/script-lc.xml", "x"}, named{"Basic/Standard/script-lb.xml", "x"})},
			{"누리집.zip", zipOf(t, named{"scripts/읽기.txt", "x"}, named{"가족 👨‍👩‍👧.png", pngBytes})},
		},
	}
}

func TestAFileThatCouldRunIsTold(t *testing.T) {
	for want, samples := range riskySamples(t) {
		for _, sample := range samples {
			why, err := Risky(sample.name, strings.NewReader(sample.bytes), int64(len(sample.bytes)))
			if err != nil || why != want {
				t.Errorf("%q is %q, not %q (%v)", sample.name, why, want, err)
			}
		}
	}
}

func TestAFileThatDoesNotReadIsNotSaidToBeSafe(t *testing.T) {
	for _, samples := range riskySamples(t) {
		for _, sample := range samples {
			if len(sample.bytes) == 0 || programEndings[endingOf(sample.name)] {
				continue
			}
			for _, at := range []int64{0, int64(len(sample.bytes)) - 1} {
				broken := errors.New("the disk")
				why, err := Risky(sample.name, failsAt{strings.NewReader(sample.bytes), at, broken}, int64(len(sample.bytes)))
				if !errors.Is(err, broken) || why != "" {
					t.Errorf("%q, unread from %d, is said to be %q, %v", sample.name, at, why, err)
				}
			}
			// Cut short of what it is said to be.
			if why, err := Risky(sample.name, strings.NewReader(sample.bytes[1:]), int64(len(sample.bytes))); err == nil {
				t.Errorf("%q, shorter than it was said to be, is said to be %q", sample.name, why)
			}
		}
	}
}

func TestALargeFileCutShortIsNotSaidToBeSafe(t *testing.T) {
	held := strings.Repeat("a line of a letter\n", 5000)
	if why, err := Risky("편지.txt", strings.NewReader(held), int64(len(held))+1); err == nil {
		t.Fatalf("said to be %q", why)
	}
}

func TestWhatHidesAnEndingIsTakenOut(t *testing.T) {
	for name, want := range map[string]string{
		"사진\u202egnp.exe": "사진gnp.exe", "a.exe. . ": "a.exe", "\u2066a\u2069.txt": "a.txt", "a.e\u200dxe": "a.exe", "\n a.txt": "a.txt", "한글\u3164.exe": "한글.exe",
		"가족 👨‍👩‍👧.png": "가족 👨‍👩‍👧.png", "보고서 (최종).docx": "보고서 (최종).docx", "...": "_", "../../etc/passwd": ".._.._etc_passwd", `a\b.txt`: "a_b.txt", "a\u2028b.txt": "ab.txt", "\u200b": "_", "": "_", "نامه‌ها.txt": "نامه‌ها.txt",
	} {
		if shown := ShownName(name); shown != want {
			t.Errorf("%q is shown as %q, not %q", name, shown, want)
		}
	}
}

// An archive that unpacks to more than is looked at is one that can't be looked into, and is told soon.
func TestAnArchiveThatUnpacksWithoutEnd(t *testing.T) {
	inside := zipOf(t, named{"zeros.bin", strings.Repeat("\x00", 4<<20)})
	many := []named{}
	for range 80 {
		many = append(many, named{"a.zip", inside + strings.Repeat("\x00", 4<<20)})
	}
	bomb := zipOf(t, many...)
	if why, err := Risky("자료.zip", strings.NewReader(bomb), int64(len(bomb))); why != RiskyPacked || err != nil {
		t.Fatalf("%q, %v", why, err)
	}
}

func FuzzRisky(f *testing.F) {
	for _, sample := range []named{{"a.xls", oleOf("", named{"Workbook", sheetRecords(0)}, named{"DefaultJScript", hangulScript("a")}, named{"FileHeader", "x"}, named{"DocInfo", "x"})}, {"a", windowsBytes()}} {
		f.Add(sample.name, []byte(sample.bytes))
	}
	f.Fuzz(func(t *testing.T, name string, held []byte) {
		if _, err := Risky(name, bytes.NewReader(held), int64(len(held))); err != nil {
			t.Fatalf("bytes that read came as %v", err)
		}
	})
}
