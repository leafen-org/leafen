# PDF Documents

A built-in app that opens PDF files from a file block's menu ("Open with") in
pdf.js's viewer. Someone who may change the page fills the PDF's forms and adds
annotations — text, drawings and highlights — and **Save** puts the PDF back
through Leafen's save (a save over a newer version offers overwrite, save as a
copy or open the latest). Others read it with its forms and annotations as they
are. The PDF's own text isn't edited. Cmd+P (Ctrl+P) prints the PDF as it shows,
its forms and annotations with it, through Leafen's print (`printDocument`), as
the app's frame can open no print dialog. Word, Excel and PowerPoint files open in
the Office Editor app (`leafen-office/office-editor`).

The app keeps its first id and slug (`app.leafen.docviewer`, `document-viewer`),
from when it also showed Office files read-only. It has no worker; its package
lives in `internal/app/builtinapps/document-viewer`, where `ui/app.js` drives
the viewer from `ui/vendor`, a published build, unchanged, with its license:

| Folder | From npm (tarball SHA-256) | Files |
| --- | --- | --- |
| `pdfjs-dist-6.5.438` | `pdfjs-dist@6.5.438` (`7461aefcd27c4ef0dd76f9ca5760f09466eb6b3f934432670c12132e7b3d6faa`) | the legacy build — `legacy/build/pdf.min.mjs` and `legacy/build/pdf.worker.min.mjs` as `pdf.min.mjs` and `pdf.worker.min.mjs`, `legacy/web/pdf_viewer.mjs` as `web/pdf_viewer.mjs`, with the core-js 3.51.0 methods it carries (their license as `licenses/core-js-3.51.0-LICENSE`) — and `web/pdf_viewer.css`, `web/images/`, `cmaps/`, `wasm/` (the `.wasm` modules and their licenses), `iccs/` |
| `pdfjs-locale-6.5.438` | pdf.js's release asset `pdfjs-6.5.438-dist.zip` (`fcbe9ba21d9911843e3502adc178a7f549a524a4055f887bedc942e5490c6ba1`), build `0a4153349` as the npm package's | `web/locale/<language>/viewer.ftl` but `en-US` (pdf.js's viewer carries its English), each under MPL-2.0 as its header says, with that license's text as `LICENSE` |

pdf.js's own words — a text box's "Start typing…", its editors' and buttons'
names — follow Leafen's screen language through `ui/l10n/locale.json`, which
maps each of pdf.js's languages to its file; Korean takes this app's names for
its tools (`ui/l10n/ko.ftl`) before pdf.js's Korean (`ui/l10n/language.js`
picks the file). The bar's tool names and **Save** are pdf.js's editor
buttons' words, so they come in every language pdf.js has. The app's other
words (opening, saving, the page count, **Select**) are in Leafen's catalogs
(`web/src/locales/<language>/appScreens.json`, under `document-viewer`),
translated with the rest of Leafen: Leafen hands them to the app in the
person's language as its frame connects (`context.words`, read by
`ui/screen-words.js`), and a word a language doesn't have yet is English.
Leafen's file preview reads pdf.js's words the same way as the app, from this
app's files.

pdf.js runs on the frame's own thread: its worker is a module, and a frame with
no origin starts only classic workers. It is pdf.js's legacy build, which brings
the newest JavaScript methods pdf.js calls to a browser without them and uses
the browser's own where it has them: with the standard build, a browser before
Safari 26.2, Chrome 147 or Firefox 144 drew no page, or no embedded font, and
couldn't save or print a filled form. It reads its CMaps,
WebAssembly decoders and color profiles from the app's own files. A link to an
outside address opens in a new tab once the person agrees, never in the frame.
