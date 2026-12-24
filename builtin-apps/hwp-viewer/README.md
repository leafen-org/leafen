# Hangul Documents

The office's Hangul engine package: it opens Hangul documents (HWP 5 and
HWPX) with rhwp (MIT, <https://github.com/edwardkim/rhwp>), in the office's
Hangul editor and for a page's HWP and HWPX files. It is the office's own,
not an app: its package lives in this folder (`leafen-app.json`, `ui/`,
`templates/`, carried by `embed.go`), the office serves it to everyone with
the drive (`internal/drive/engine_packages.go`), and `ui/app.js` is the whole
screen. Before 0.10.0 it was a built-in page plugin, installed at first.

- Reading: `@rhwp/core` draws the pages as SVG. It runs in any frame — one
  with no origin, a phone, or a person who may only read.
- Editing: a person who may change the page edits in rhwp-studio, embedded
  from the app's own files with `@rhwp/editor`'s protocol in the frame with
  no origin apps open in. The studio's frame has no origin either: the app
  sends the handshake without naming an origin, and `studio-bridge.js`, the
  studio page's first script (`leafen-bridge.js`), hands it on with the page's
  address and hides IndexedDB; everything after travels on the handshake's
  ports. What was typed over the pages while the studio came it writes where
  they were pressed. The bridge also tells the app each press that may change the
  document as it comes, so closing right after typing asks about it, and
  after the app's Save it focuses again what was typed in when the app's bar
  took the focus, so the next key lands at the caret; as the file opens,
  Leafen's word that the frame has the focus (`ui/frame-keys.js`) has the
  first key land there too. A file a password keeps shut the office's page, or
  the app (`ui/shut-file.js`), asks the password of, and the bridge answers
  the studio's own window with it. What is written in a box of the studio's
  own, Find's say, is told as no edit. An Enter pressed within a Korean letter
  makes its line, which the studio dropped. The studio's windows
  (its dialogs, Find, the document's history) have the keys while they are
  up — what is typed goes into them, not the document behind, and Escape
  closes them — and give them back to the document as the last one goes. Saving
  puts the file back in its own format: an HWPX as HWPX, an HWP as HWP when
  rhwp reads its own writing back whole (`exportHwpVerify`), else as HWPX
  with a notice. That frame opens no window or print dialog and downloads
  nothing, so the studio's own outputs go through the bridge
  (`window.leafenHost`): its print and "PDF로 저장" lay the pages out in a
  frame of the studio's page (its print preview over the studio, with the
  preview's Print and Close) and hand them to the app, which has Leafen print
  them (`printPages`); its exports and "save as" in a format hand the file
  to the app, which has Leafen download it (`downloadFile`) under the name
  chosen once; its own Save (its menu's and Ctrl+S) is the app's bar's.
  The studio opens in its embed profile (`?chrome=embed`), where the host
  holds the one document: it has no new document, File > Open, recent
  documents or Edit > Compare, and a document file dropped on it or a draft
  to restore opens nothing, so the app's Save only ever writes the page's
  own document back. The browser shows no alert, confirm or prompt in that
  frame either (its sandbox has no `allow-modals`), so the studio asks in
  dialogs of its own there (`studio-dialogs.ts`), and its questions take
  their answers. Nor does it start a worker from an address, so the bridge
  starts the studio's workers (a form's command button, a PDF brought in)
  from copies of their scripts, read as the frame reads the studio's other
  files, and what they read of their folder goes through the bridge too.
  A file saved for distribution is read by everyone, with copying and printing
  held back as whoever made it chose (`ui/held-back.js`).
  A phone (a touch screen under 600px) only reads, and so
  does a frame where the studio didn't start within 30 seconds; a wider touch
  screen reads first, with "Open in the editor".
- Formulas: rhwp writes a formula's letters, digits and signs in Hancom's own
  formula fonts (HyhwpEQ, HancomEQN), by the private code points those have
  them at, which without those fonts drew boxes. `formula-font/` holds a font
  that has them, made from Latin Modern Math by `build-formula-font.py` under
  the GUST Font License (its license and what was changed beside it), and the
  build puts it with the studio's fonts. `studio-formulas.js`, a script of the
  studio's page (`leafen-formulas.js`), draws them with it there and puts it in
  the pages that go to print; `ui/style.css` names it for the pages to read, and
  the office's own reader takes it on itself (`office-web/src/formulaFont.ts`).
- New documents: the library's "New document" starts an HWPX from
  `templates/blank.hwpx`, rhwp's own blank document written as HWPX, which
  `build-rhwp.mjs` makes along with the rest.

`ui/vendor` holds rhwp 0.9.2, put there by
`node builtin-apps/hwp-viewer/build-rhwp.mjs <work folder>`, which also names
that version in `ui/app.js` and in the fonts of `ui/style.css`, which the
reader's pages are drawn with:

- `rhwp-core-0.9.2/rhwp.js` and `rhwp-editor-0.9.2/` are the npm packages as
  published (tarball SHA-256 `607faece75f24926e4264573a1507969e49991759a8a644801cdf211e221712b`
  and `1f3a7fc71c0e4aaa078377cf45468274dcab6e79239bff762d95e1fd9245032a`), with the
  notices of what the WebAssembly holds as `@rhwp/core` publishes them
  (`rhwp-core-0.9.2/notices`, its serde_json row naming the version built).
- `rhwp-studio-0.9.2/` is rhwp-studio built from the tag `v0.9.2` (commit
  `c5208776a4d6c53eb228ad240a5253f79934eb19`) with the WebAssembly built from
  that tag too, as `@rhwp/core`'s is (`build-rhwp-wasm.mjs`:
  `wasm-pack build --target web --release`) but with serde_json 1.0.157 in
  place of the 1.0.154 its lockfile pins, which has known vulnerabilities.
  rhwp reads and writes its own files on zip 9 since 0.9; its PDF import
  still takes zip 8.6.0 through office_oxide 0.1.9, which rhwp pins and which
  only writes DOCX and PPTX with it, built with deflate alone, so zip 8's
  advisories (extracting to files, AES entries, the legacy decoders) don't
  reach it; it keeps no source path in the module, so the module's crates in
  `scripts/vendored-libraries.json` don't name it.
  Its glue is `@rhwp/core`'s as published.
  It is without hwpctrl, the AI helper (built out, its SDK not installed —
  Leafen's agents come in through its own connections), external web fonts,
  the service worker, the sample documents or the CanvasKit renderer, with
  stable file names (so the reader, the editor and the studio's workers share
  `assets/rhwp_bg.wasm`) and the SIL OFL 1.1 fonts the HWP fallbacks name,
  and the bridge first in `index.html`. Its WebAssembly is kept
  zstd-compressed as `assets/rhwp_bg.wasm.zst` (level 19, an 8 MB window, its
  size and a checksum named; 8.2 MB of its 29.1 MB, where gzip made 12.3), as
  the Office Editor keeps its engines': the server answers
  `assets/rhwp_bg.wasm` from it (`internal/keptzstd`), the bytes kept to a
  browser that takes zstd and the module unpacked to another. Leafen's changes
  go into its source first: a save that renames the file refreshes the
  studio's status line, and its print, print preview, downloads and Save ask
  the bridge where it offers `window.leafenHost` (`studio-bridge.js` says
  more), where its embed profile keeps them; its alert, confirm and
  prompt show as its own dialogs there; what is typed, pasted, deleted,
  copied, given a look or found beside a picture or an equation in the text is
  the letters the caret is by (`studio-caret.ts`, put in by
  `build-rhwp-caret.mjs`): the studio's caret counts such an object as one
  place, where most of the engine's ways in and out count letters alone;
  several paragraphs copied whose first holds a picture or a table are pasted
  whole, and words with a picture go on in the line they are pasted in, where
  the studio put the first paragraph in alone, as one of its own; a letter
  typed is drawn without going through the whole document for letters to
  measure, which waits until the typing rests (`build-rhwp-typing.mjs`); and a
  font it loads is drawn from `document.fonts` alone, without the
  `@font-face` line with a `blob:` address an app's frame refuses. Its
  licenses are `LICENSE`, `THIRD_PARTY_LICENSES.md` (its serde_json row names
  the version built) and `fonts/LICENSE-OFL-1.1.txt`, with the
  fonts' list in `fonts/FONTS.md`; Leafen's formula font's is
  `fonts/LICENSE-GUST.txt`.
- rhwp files its security advisories in its own GitHub repository, which the
  known-vulnerability check reads (`scripts/vendored-libraries.json`'s
  `advisories`).
