# Built-in apps

The apps Leafen ships inside its executable (docs: app platform, section 16).
The executable vouches for their bytes, so they are trusted as "builtin". None
is installed at first: an administrator turns them on from "Browse apps", on
a closed network too. A build without the app platform (`leafen_noapps`)
leaves this folder out. The office's Word, Excel, PowerPoint and Hangul
editors aren't among them: they are the office's own, in every build
(`leafen-drive/drive/engine_packages.go`; their packages are in
`leafen-office/office-editor` and `leafen-office/hwp-viewer`). Leafen's other apps — Drive,
Mail, Approvals, Daily Briefing and Team Quiz — aren't built in: they ship
through Leafen's app catalog (`catalog-apps/README.md`).

- Each folder here holds one app's package files exactly as a `.leafenapp`
  holds them: `leafen-app.json`, `ui/`, `workers/`, `data/`, `templates/`.
- `builtin.json` lists the folders in order (`{"folder": "…"}`) and marks the
  featured ones (`"featured": true`) and examples (`"example": true`).
- An app's worker source lives in `builtin-apps/<app>/worker/` (a Go module
  outside the executable). `node scripts/build-builtin-apps.mjs` builds it to
  `workers/main.wasm` here and copies into `ui/` the shared screen modules
  (`builtin-apps/shared-ui`) its `shared-ui.json` names; `--check` fails when
  they are stale (wasm builds match only from the same Go release). The app
  SDK's screen module, `ui/leafen-app-sdk.js` in each app's package, isn't
  kept here: the executable adds its one copy (`sdk/app/dist/index.js`).
- A server that installed an app moves to the executable's newer version of
  it only, so a changed package — the SDK's module in it too — needs a new
  `version`: `node scripts/check-app-package-versions.mjs`, among the web
  build's checks, fails until it has one, and `--write` keeps that version's
  fingerprint (`catalog-apps/README.md`).
- PDF Documents (`document-viewer`): opens PDF files from a file block's
  "Open with" in pdf.js's viewer, to read them and, for someone who may change
  the page, fill their forms, add annotations and save them back
  (`builtin-apps/document-viewer/README.md`).
- Web Clips (`web-clip`): a clipper that posts to a webhook (MarkSnip, a
  phone's shortcut) sends each clip to the app's endpoint `clip` with the
  person's app password, and it becomes a page in their own "웹 클립"
  database — title, address and summary as values, the markdown as its text.
