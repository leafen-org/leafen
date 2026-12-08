# Hangul Documents

A built-in app that opens Hangul documents (HWP 5 and HWPX) from a file
block's menu ("Open with"), with rhwp (MIT, <https://github.com/edwardkim/rhwp>).
It has no worker; its package lives in `internal/app/builtinapps/hwp-viewer`
(the folder keeps its first name), and `ui/app.js` is the whole app.

- Reading: `@rhwp/core` draws the pages as SVG. It runs in any frame — one
  with no origin, a phone, or a person who may only read.
- Editing: a person who may change the page edits in rhwp-studio, embedded
  from the app's own files with `@rhwp/editor`'s protocol in the frame with
  no origin apps open in. The studio's frame has no origin either: the app
  sends the handshake without naming an origin, and `studio-bridge.js`, the
  studio page's first script (`leafen-bridge.js`), hands it on with the page's
  address and hides IndexedDB; everything after travels on the handshake's
  ports. The bridge also tells the app each press that may change the
  document as it comes, so closing right after typing asks about it, and
  after the app's Save it focuses again what was typed in when the app's bar
  took the focus, so the next key lands at the caret. Saving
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
  their answers.
  A phone (a touch screen under 600px) only reads, and so
  does a frame where the studio didn't start within 30 seconds; a wider touch
  screen reads first, with "Open in the editor".
- New documents: the library's "New document" starts an HWPX from
  `templates/blank.hwpx`, rhwp's own blank document written as HWPX, which
  `build-rhwp.mjs` makes along with the rest.

`ui/vendor` holds rhwp 0.8.7, put there by
`node builtin-apps/hwp-viewer/build-rhwp.mjs <work folder>`:

- `rhwp-core-0.8.7/rhwp.js` and `rhwp-editor-0.8.7/` are the npm packages as
  published (tarball SHA-256 `30e8a17400583570afec9169baeef3f0785e023e2a51344ed44eb8539a60e6a6`
  and `3cb59e9de066fd976578a465da4d31272433b5e1c70c8b2584a89aa11448b61c`).
- `rhwp-studio-0.8.7/` is rhwp-studio built from the tag `v0.8.7` (commit
  `1a76570e833917d15817415a53c09ad61ab3203f`) with the WebAssembly built from
  that tag too, as `@rhwp/core`'s is (`build-rhwp-wasm.mjs`:
  `wasm-pack build --target web --release`) but with serde_json 1.0.157 and
  zip 9.8.2 in place of the 1.0.151 and 8.6.0 its lockfile pins, which have
  known vulnerabilities; zip 9 is a new major release, so the script also
  changes the few lines of rhwp's source that read an entry's name, which
  zip 9 hands back as a result. Its glue is `@rhwp/core`'s as published.
  It is without hwpctrl, external web fonts, the service worker, the sample
  documents or the CanvasKit renderer, with stable file names (so the reader
  and the editor share `assets/rhwp_bg.wasm`) and the SIL OFL 1.1 fonts the HWP fallbacks name,
  and the bridge first in `index.html`. Leafen's changes
  go into its source first: a save that renames the file refreshes the
  studio's status line, and its print, print preview, downloads and Save ask
  the bridge where it offers `window.leafenHost` (`studio-bridge.js` says
  more), where its embed profile keeps them; and its alert, confirm and
  prompt show as its own dialogs there. Its
  licenses are `LICENSE`, `THIRD_PARTY_LICENSES.md` (its serde_json and zip
  rows name the versions built) and `fonts/LICENSE-OFL-1.1.txt`, with the
  fonts' list in `fonts/FONTS.md`.
- rhwp files its security advisories in its own GitHub repository, which the
  known-vulnerability check reads (`scripts/vendored-libraries.json`'s
  `advisories`).
