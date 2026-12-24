package delivery

import (
	"html"
	"strings"
)

// A mail's link to have no more of its kind opens a page of Leafen's own
// look, as its sign-in screens are drawn (AuthGate): Leafen's mark and name
// over a column of 360, the step's title and its line, and the step's button
// full width, in the person's light or dark look — not a browser's bare white
// page, which read as broken (2026-12-09). It asks first, so a link scanner
// that follows the link changes nothing.

// StopPage is such a page.
type StopPage struct {
	// Language is the one its words are in.
	Language    string
	Title, Line string
	// Button sends the page's form to its own address, with Sends as its
	// field mails; none without a label.
	Button, Sends string
	// Link leads on to somewhere else; none without a label.
	Link MailAction
	// Icon is the page's icon element.
	Icon string
}

// StopPagePolicy is the Content-Security-Policy the page is answered with,
// for the nonce it was written with.
func StopPagePolicy(nonce string) string {
	return "default-src 'none'; img-src 'self'; style-src 'nonce-" + nonce + "'; script-src 'nonce-" + nonce +
		"'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
}

// HTML is the page. The look the person chose in Leafen comes from the
// browser's own keeping of it (lib/theme.ts, "leafen:theme"), the system's
// look while none is kept.
func (page StopPage) HTML(nonce string) string {
	lang := Korean
	if page.Language != Korean {
		lang = English
	}
	var out strings.Builder
	out.WriteString(`<!doctype html><html lang="` + lang + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark">` +
		`<title>` + html.EscapeString(page.Title) + ` | Leafen</title>` + page.Icon +
		`<script nonce="` + nonce + `">try{const p=localStorage.getItem("leafen:theme")||"system";` +
		`document.documentElement.dataset.theme=p==="dark"||(p==="system"&&matchMedia("(prefers-color-scheme: dark)").matches)?"dark":"light"}catch{}</script>` +
		`<style nonce="` + nonce + `">` + stopPageStyle + `</style></head><body><main>` +
		`<div class="brand"><img src="/icon-96.png" alt="" width="48" height="48"><h1>Leafen</h1></div>` +
		`<div class="step"><strong>` + html.EscapeString(page.Title) + `</strong>`)
	if page.Line != "" {
		out.WriteString(`<p>` + html.EscapeString(page.Line) + `</p>`)
	}
	out.WriteString(`</div>`)
	if page.Button != "" {
		out.WriteString(`<form method="post">`)
		if page.Sends != "" {
			out.WriteString(`<input type="hidden" name="mails" value="` + html.EscapeString(page.Sends) + `">`)
		}
		out.WriteString(`<button class="primary" type="submit">` + html.EscapeString(page.Button) + `</button></form>`)
	}
	if page.Link.Label != "" {
		class := "primary"
		if page.Button != "" {
			class = "quiet"
		}
		out.WriteString(`<a class="` + class + `" href="` + html.EscapeString(page.Link.URL) + `">` + html.EscapeString(page.Link.Label) + `</a>`)
	}
	out.WriteString(`</main></body></html>`)
	return out.String()
}

// stopPageStyle is the sign-in screen's look: its
// colours, light and dark (globals.css), its column and its button.
const stopPageStyle = `:root{--bg:#ffffff;--ink:#2c2c2b;--muted:#7d7a75;--hover:rgba(33,27,23,.05)}` +
	`:root[data-theme="dark"]{--bg:#191919;--ink:#f0efed;--muted:#ada9a3;--hover:rgba(255,255,255,.055)}` +
	`@media (prefers-color-scheme:dark){:root:not([data-theme]){--bg:#191919;--ink:#f0efed;--muted:#ada9a3;--hover:rgba(255,255,255,.055)}}` +
	`body{margin:0;background:var(--bg);color:var(--ink);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI Variable Display","Segoe UI",` +
	`"Apple SD Gothic Neo","Noto Sans KR",Helvetica,Arial,sans-serif}` +
	`main{box-sizing:border-box;width:min(100%,408px);margin:0 auto;padding:max(24px,12vh) 24px 24px;display:grid;gap:10px}` +
	`main:lang(ko){word-break:keep-all}` +
	`.brand{display:flex;align-items:center;justify-content:center;gap:12px;margin-bottom:24px;direction:ltr}` +
	`.brand img{width:48px;height:48px;object-fit:contain}` +
	`.brand h1{margin:0;font-size:22px;line-height:1.15;font-weight:650}` +
	`.step{display:grid;gap:8px;margin-bottom:8px;text-align:center}` +
	`.step strong{font-size:20px;line-height:26px;font-weight:600}` +
	`.step p{margin:0;color:var(--muted)}` +
	`form{margin:0}` +
	`.primary,.quiet{box-sizing:border-box;display:flex;align-items:center;justify-content:center;width:100%;min-height:40px;` +
	`border:0;border-radius:6px;font:inherit;font-weight:550;text-decoration:none;cursor:pointer}` +
	`.primary{background:var(--ink);color:var(--bg)}` +
	`.quiet{min-height:32px;background:none;color:var(--muted)}` +
	`.quiet:hover{color:var(--ink)}`
