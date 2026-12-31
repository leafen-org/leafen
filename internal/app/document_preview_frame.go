package app

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/app/documentpreview"
	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/filetext"
	"leafen.org/leafen/internal/webscreens"
)

// Leafen's own preview of a Word, Excel, PowerPoint or PDF file: pressing
// such a file's row shows it on any server, before anyone
// adds a document app for the format (2026-11-05, built-in document viewing).
// The page reads nothing by itself: the Leafen page that frames it posts the
// file's bytes, and it draws them with the light engines the office's Word,
// Excel and PowerPoint editors also read with (docx-preview, SheetJS,
// pptx-renderer; documentpreview's light view, which the office's engine
// package carries as its own), and a
// PDF with the PDF app's pdf.js. It has no origin
// (sandbox), loads only its own files and is framed only by Leafen's pages.
const documentPreviewPath = "/document-preview/"

// documentPreviewEditorFiles is where the drive serves its editors' package
// files (leafen-drive/drive engine.go): a Word file's or a deck's text is drawn
// in the office's editors' faces, read from there (light-fonts.js), as the
// office's reading draws it. They are the same public files for everyone, at
// an address the framing page reads for its person.
const documentPreviewEditorFiles = "/office/engine/"

// documentPreviewFiles are the preview's own files, its light view's among
// them, which the office's engine package carries too
// (internal/app/documentpreview).
var documentPreviewFiles fs.FS = documentpreview.Files

// documentPreviewFilesPath is where the preview page and its files are.
// The page has no origin, so its scripts, pdf.js and pdf.js's words come in
// from "null": a frame's route (frame_routes.go).
const documentPreviewFilesPath = apiRoot + documentPreviewPath + "{path...}"

const documentPreviewFrameRoute = "GET " + documentPreviewFilesPath

func registerDocumentPreviewRoutes(event *core.ServeEvent) {
	// The page has no origin, so its module scripts load as cross-origin
	// requests; they are the same public files for everyone.
	event.Router.GET(documentPreviewFilesPath, serveDocumentPreview).Unbind(apis.DefaultCorsMiddlewareId)
}

// documentPreviewTags are the files' content tags: a browser asks again each
// time and keeps its copy while the file is the same, so a new version's
// script never meets the last version's styles (2026-11-05: an hour's cache
// kept a phone on the old styles).
var documentPreviewTags sync.Map

func documentPreviewTag(name string, data []byte) string {
	if tag, ok := documentPreviewTags.Load(name); ok {
		return tag.(string)
	}
	sum := sha256.Sum256(data)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	documentPreviewTags.Store(name, tag)
	return tag
}

// documentPreviewPDFJS is the PDF app's pdf.js, which the preview draws a PDF
// with: one copy in the executable, served under the preview's own path.
var documentPreviewPDFJS = sync.OnceValue(func() string {
	found, _ := fs.Glob(documentPreviewAssets, "builtinapps/document-viewer/ui/vendor/pdfjs-dist-*")
	if len(found) == 0 {
		return ""
	}
	return found[0]
})

// documentPreviewPDFWords is the PDF app's folder whose l10n/locale.json maps
// each language to pdf.js's words for it (vendor/pdfjs-locale-*) and Korean to
// the app's own first: a PDF's pdf.js words in the preview (a page's name to a
// screen reader, a note's mark) come in the person's language as in the app.
const documentPreviewPDFWords = "builtinapps/document-viewer/ui/"

// documentPreviewFile reads one of the preview's files: its own, pdf.js at
// pdfjs/, pdf.js's words at pdfjs-words/ (only l10n/ and pdf.js's translations),
// or at pdf-letters/ the letters of the fonts that name them by number alone,
// which an import reads a PDF's words with (web/src/lib/pdfLetters.ts).
func documentPreviewFile(name string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(name, "documentpreview/pdf-letters/"); ok {
		return filetext.PDFLetters(strings.TrimSuffix(rest, ".txt"))
	}
	if rest, ok := strings.CutPrefix(name, "documentpreview/pdfjs/"); ok {
		if documentPreviewPDFJS() == "" {
			return nil, fs.ErrNotExist
		}
		module, err := fs.ReadFile(documentPreviewAssets, documentPreviewPDFJS()+"/"+rest)
		if err == nil && path.Ext(rest) == ".mjs" {
			module = readsOnlyWhole(module)
		}
		return module, err
	}
	if rest, ok := strings.CutPrefix(name, "documentpreview/pdfjs-words/"); ok {
		if !strings.HasPrefix(rest, "l10n/") && !strings.HasPrefix(rest, "vendor/pdfjs-locale-") {
			return nil, fs.ErrNotExist
		}
		return fs.ReadFile(documentPreviewAssets, documentPreviewPDFWords+rest)
	}
	data, err := fs.ReadFile(documentPreviewFiles, strings.TrimPrefix(name, "documentpreview/"))
	if err == nil && path.Ext(name) == ".html" {
		// The page around hears that this one came, and what of it didn't (shared-web previewCame.ts).
		data = appframe.WithWritten(data, appframe.Came)
	}
	return data, err
}

// readsOnlyWhole is a module that gives out at its start a name said only at
// its end, as each of the web build's does (shared-web/build/wholeModules.mjs):
// pdf.js's worker cut short where a statement ends, as a browser can keep it,
// ran without a word, and a PDF was waited for with no end.
func readsOnlyWhole(module []byte) []byte {
	return slices.Concat([]byte("export{leafenWhole};"), module, []byte("\nvar leafenWhole=1;\n"))
}

func serveDocumentPreview(event *core.RequestEvent) error {
	name := path.Clean("documentpreview/" + event.Request.PathValue("path"))
	if !strings.HasPrefix(name, "documentpreview/") {
		return event.NotFoundError("", nil)
	}
	data, err := documentPreviewFile(name)
	if err != nil {
		return event.NotFoundError("", nil)
	}
	header := event.Response.Header()
	kind := mime.TypeByExtension(path.Ext(name))
	if path.Ext(name) == ".js" || path.Ext(name) == ".mjs" {
		kind = "text/javascript; charset=utf-8"
	}
	if path.Ext(name) == ".wasm" {
		kind = "application/wasm"
	}
	if kind == "" {
		kind = "application/octet-stream"
	}
	header.Set("Content-Type", kind)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Access-Control-Allow-Origin", "*")
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	header.Set("Cache-Control", "no-cache")
	tag := documentPreviewTag(name, data)
	// It may go gzipped (internal/appframe/compressed.go), the same file either way.
	if appframe.Compressible(kind, name) {
		tag = "W/" + tag
	}
	header.Set("ETag", tag)
	if path.Ext(name) == ".html" {
		origins, err := framingOrigins(event.Request)
		if err != nil {
			return event.NoContent(failedStatus(event, http.StatusInternalServerError, errorCodeFileDownloadFailed, err))
		}
		own, editors := []string{}, []string{}
		for _, origin := range origins {
			own = append(own, origin+apiRoot+documentPreviewPath)
			editors = append(editors, origin+documentPreviewEditorFiles)
		}
		files := strings.Join(own, " ")
		// The Office Editor's faces and the table naming them, where the framing page says where its files are.
		withEditors := files + " " + strings.Join(editors, " ")
		header.Set("Content-Security-Policy", strings.Join([]string{
			"sandbox allow-scripts",
			"default-src 'none'",
			// pdf.js decodes some images with WebAssembly, as in the PDF app.
			"script-src " + withEditors + " 'wasm-unsafe-eval' " + strings.Join(webscreens.OwnScriptSources(data), " "),
			"style-src " + files + " 'unsafe-inline'",
			// pdf.js's own pictures too: a PDF note's mark.
			"img-src " + files + " blob: data:",
			"font-src blob: data:",
			"media-src blob: data:",
			// Its own files only: pdf.js reads its character maps, colour profiles and decoders.
			"connect-src " + withEditors + " blob: data:",
			"worker-src blob:",
			"object-src 'none'",
			"form-action 'none'",
			"base-uri 'none'",
			frameAncestorsDirective(origins),
		}, "; "))
		// The policy says who frames it; the server's SAMEORIGIN would refuse the apps' own page.
		header.Del("X-Frame-Options")
	}
	if event.Request.Header.Get("If-None-Match") == tag {
		event.Response.WriteHeader(http.StatusNotModified)
		return nil
	}
	return appframe.WriteBody(event.Response, event.Request, kind, name, data, appframe.KeptGzip(tag, data))
}
