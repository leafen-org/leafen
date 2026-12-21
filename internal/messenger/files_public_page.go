package messenger

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/servedfiles"
)

// The page a file's link for anyone opens, as Slack's public file page
// (slack-files.com): the file's name over the file — a text's lines
// numbered, with a box that wraps them; a picture, a video or a sound as
// itself; anything else to download — and along the foot its name, size and
// kind, and that it is a public file shared from Leafen Messenger. It is
// the server's own page, logged in or not, in the reader's language as the
// browser asks for it. The file's bytes are at the page's address and its
// name after (files-pub/<key>/<name>), opened in place as the server opens
// a file safely, or downloaded.

// publicTextMost is the most of a text the page shows as lines; a longer one
// is downloaded.
const publicTextMost = 512 << 10

// publicTextTypes are the kinds, besides text/*, a page shows as lines.
var publicTextTypes = map[string]bool{
	"application/json": true, "application/xml": true, "application/javascript": true, "application/x-sh": true,
	"application/x-yaml": true, "application/yaml": true, "application/toml": true, "application/sql": true,
}

// publicPictureTypes are the pictures a page shows as themselves.
var publicPictureTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true, "image/bmp": true}

type publicPageWords struct{ Wrap, Download, SharedFrom string }

var publicWords = map[string]publicPageWords{
	"en": {Wrap: "Wrap", Download: "Download", SharedFrom: "Public file shared from Leafen Messenger"},
	"ko": {Wrap: "래핑", Download: "다운로드", SharedFrom: "리펜 메신저에서 공유한 공개 파일"},
}

type publicPage struct {
	Language, Title, Name, Size, Kind, Raw string
	Lines                                  []string
	Picture, Video, Sound                  bool
	Words                                  publicPageWords
}

var publicPageHTML = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Language}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} | Leafen</title>
<link rel="icon" type="image/png" sizes="32x32" href="/service-icons/messenger-32.png">
<style>
*{box-sizing:border-box}
html,body{margin:0;height:100%}
body{display:flex;flex-direction:column;background:#fff;color:#1d1c1d;font:15px/1.46668 Lato,"Noto Sans KR",-apple-system,"Segoe UI",sans-serif}
main{flex:1;display:flex;flex-direction:column;justify-content:center;padding:32px 48px 72px}
header{display:flex;align-items:flex-end;justify-content:space-between;gap:16px;margin-bottom:8px}
h1{margin:0;font-size:32px;font-weight:900;line-height:1.25;overflow-wrap:anywhere}
label{display:flex;align-items:center;gap:6px;color:#616061;font-size:13px;white-space:nowrap;cursor:pointer}
.code{border:1px solid #dddddd;border-radius:4px;background:#f8f8f8;overflow:auto}
pre{margin:0;padding:6px 0;counter-reset:line;font:12px/1.5 Monaco,Menlo,Consolas,"Courier New",monospace;white-space:pre}
main:has(#wrap:checked) pre{white-space:pre-wrap;overflow-wrap:anywhere}
.l{display:block;padding:0 12px 0 52px;position:relative;min-height:1.5em}
.l::before{counter-increment:line;content:counter(line);position:absolute;left:0;width:36px;padding-right:8px;text-align:right;color:#868686;border-right:1px solid #dddddd;user-select:none}
.media{max-width:100%;max-height:70vh;align-self:flex-start;border-radius:4px}
.download{align-self:flex-start;padding:8px 14px;border:1px solid #bbbabb;border-radius:4px;color:#1d1c1d;font-weight:700;text-decoration:none}
.download:hover{background:#f8f8f8}
footer{position:fixed;left:0;right:0;bottom:0;display:flex;align-items:center;justify-content:space-between;gap:16px}
footer{height:40px;padding:0 16px;border-top:1px solid #dddddd;background:#fff;font-size:13px;color:#616061}
footer b{color:#1d1c1d}
footer span{display:flex;align-items:center;gap:8px;min-width:0;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
footer img{width:20px;height:20px}
</style>
</head>
<body>
<main>
<header>
<h1>{{.Title}}</h1>
{{if .Lines}}<label><input type="checkbox" id="wrap">{{.Words.Wrap}}</label>{{end}}
</header>
{{if .Lines}}<div class="code"><pre>{{range .Lines}}<span class="l">{{.}}</span>{{end}}</pre></div>
{{else if .Picture}}<img class="media" src="{{.Raw}}" alt="{{.Name}}">
{{else if .Video}}<video class="media" src="{{.Raw}}" controls></video>
{{else if .Sound}}<audio src="{{.Raw}}" controls></audio>
{{else}}<a class="download" href="{{.Raw}}?download=1">{{.Words.Download}}</a>
{{end}}
</main>
<footer>
<span><b>{{.Name}}</b> {{.Size}} {{.Kind}}</span>
<span>{{.Words.SharedFrom}} <img src="/service-icons/messenger-32.png" alt=""></span>
</footer>
</body>
</html>
`))

// publicLanguage is the page's language for the reader's browser: Korean
// where it asks for Korean first, English otherwise.
func publicLanguage(request *http.Request) string {
	first, _, _ := strings.Cut(request.Header.Get("Accept-Language"), ",")
	first, _, _ = strings.Cut(strings.TrimSpace(first), ";")
	if strings.HasPrefix(strings.ToLower(first), "ko") {
		return "ko"
	}
	return "en"
}

// publicSize is a file's size as Slack's page says it: 52b, 12KB, 3.4MB.
func publicSize(size int64) string {
	switch {
	case size < 1<<10:
		return fmt.Sprintf("%db", size)
	case size < 1<<20:
		return fmt.Sprintf("%dKB", (size+1<<9)>>10)
	case size < 1<<30:
		return fmt.Sprintf("%.1fMB", float64(size)/(1<<20))
	default:
		return fmt.Sprintf("%.1fGB", float64(size)/(1<<30))
	}
}

// publicHeaders keep a link's page and bytes to themselves: never kept by a
// browser or a proxy, so a link taken away stops at once, and never named
// to another site.
func publicHeaders(response http.ResponseWriter) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Referrer-Policy", "no-referrer")
	response.Header().Set("X-Content-Type-Options", "nosniff")
}

// servePublicPage answers a file's link for anyone with its page.
func (w *web) servePublicPage(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if data == nil || area == nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	file, ok := w.publicFileOf(ctx, data, request.PathValue("key"))
	if !ok {
		http.NotFound(response, request)
		return
	}
	language := publicLanguage(request)
	page := publicPage{Language: language, Title: file.Name, Name: file.Name, Size: publicSize(file.Size), Kind: strings.ToUpper(file.Filetype),
		Raw: Prefix + "files-pub/" + request.PathValue("key") + "/" + url.PathEscape(file.Name), Words: publicWords[language]}
	if file.Title != "" {
		page.Title = file.Title
	}
	media, _, _ := strings.Cut(file.Mimetype, ";")
	switch {
	case (strings.HasPrefix(media, "text/") || publicTextTypes[media]) && file.Size <= publicTextMost:
		content, err := area.Open(ctx, file.StoredKey)
		if err != nil {
			http.NotFound(response, request)
			return
		}
		text, err := io.ReadAll(io.LimitReader(content, publicTextMost+1))
		content.Close()
		if err != nil {
			guard.Failed("file answered", err)
			http.Error(response, "file_unreadable", http.StatusInternalServerError)
			return
		}
		if utf8.Valid(text) {
			page.Lines = strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n")
		}
	case publicPictureTypes[media]:
		page.Picture = true
	case strings.HasPrefix(media, "video/"):
		page.Video = true
	case strings.HasPrefix(media, "audio/"):
		page.Sound = true
	}
	var written bytes.Buffer
	if err := publicPageHTML.Execute(&written, page); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "page_unwritten", http.StatusInternalServerError)
		return
	}
	publicHeaders(response)
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	response.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = response.Write(written.Bytes())
}

// servePublicFile answers a file's bytes at its link for anyone.
func (w *web) servePublicFile(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if data == nil || area == nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	file, ok := w.publicFileOf(ctx, data, request.PathValue("key"))
	if !ok {
		http.NotFound(response, request)
		return
	}
	content, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer content.Close()
	publicHeaders(response)
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype, Modified: content.ModTime()},
		request.URL.Query().Get("download") != "", content); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}
