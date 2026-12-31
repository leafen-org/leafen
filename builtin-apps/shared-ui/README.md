# Shared screen modules

Modules more than one built-in app's screen uses, kept here once. The build
(`node scripts/build-builtin-apps.mjs`) copies each into the `ui/` of the
apps whose `builtin-apps/<app>/shared-ui.json` names it, and `--check` fails
when a copy differs. A name with a folder in it is a file kept elsewhere in
the source, by its path from the top.

| Module | What it does | Used by |
| --- | --- | --- |
| `zip.js` | Reads a ZIP someone chose (stored or deflated, no ZIP64); writes one of stored entries | import-toolbox, webdav |
| `closing-key.js` | The file window's Escape while an editing app's screen has the focus: it closes the window (asking about unsaved changes) while the screen only reads or nothing in it has been used | document-viewer, hwp-viewer, office-editor |
| `frame-keys.js` | Whether what is typed comes to an editing app's screen: Leafen says so as it gives the screen's frame the focus, which a browser tells a frame of another process only as the first key comes, so that the editor's caret is in place for the first letter; and what was typed over the window before the screen was there, which Leafen hands over with the keys | hwp-viewer, office-editor |
| `left-open.js` | The window that says a file its password opened will be kept without it, before anything goes in a format no password shuts: with the words the office's own editor says it with | hwp-viewer, office-editor |
| `typed-ahead.js` | What a person types over a file while its editor still opens, kept till the editor has it and counted as unsaved meanwhile, by the keys the office's own editors keep (`shared-web/src/keptKeys.js`) | hwp-viewer, office-editor |
| `bundle.js` | Writes a Leafen workspace bundle (docs/bundle.md) — pages, blocks, databases, files — with its SHA-256s and losses | import-toolbox, webdav |
| `losses.js` | What a tool couldn't carry, counted by kind with the page, the block and the name of each, for its bundle's `losses` | import-toolbox, webdav |
| `line-runs.js` | A line's words as text runs, with the pictures and files it shows kept where they stood, so that each comes right after its line | import-toolbox, webdav |
| `markdown.js` | A Markdown line as Leafen's text runs, with each tool's own syntax added | import-toolbox, webdav |
| `notes-convert.js` | A folder of Markdown notes as a bundle: folders and notes as pages, [[links]], embeds, callouts, front matter | import-toolbox, webdav |
| `notes-blocks.js` | A Markdown note's front matter and its lines as blocks, for `notes-convert.js` | import-toolbox, webdav |
| `unopened.js` | A file a document app couldn't open, said whole: that it couldn't, and, where the file read but its engine couldn't make it out, why (damaged, or not the kind its name says) and what to do (download it to open it with another app) | document-viewer, hwp-viewer, office-editor |
| `page-files.js` | A service's screen's large files — an editor's engine, its fonts — read through the page around its frame, whose browser keeps them from one opening to the next; the frame, having no origin, has them kept for one opening alone | hwp-viewer, office-editor |
| `outside-address.js` | Whether an address an outside program takes is https (or public https), and the note under one that isn't: what the program takes and the next step — the way to Access from outside for the server's administrator, who to ask for anyone else | vault, webdav, web-clip |
| `app-failure.js` | What an app's screen says when something it asked of Leafen failed: the SDK's error read by its code (or the app's own reason) in the person's words from the catalogs (`appFailure`), never the SDK's English, with what to do — try again, and tell the server's administrator if it keeps happening — and a button that tries again | approvals, briefing, team-quiz, web-clip |
| `dates.js` | A day as the person writes days: their date format in Leafen's settings (`context.dateFormat`, with Leafen's words for days near today in `context.dateWords`), in their language, as Leafen's own screens write it | briefing |
| `screen-words.js` | The app's screen words in the person's language, from Leafen's catalogs (`web/src/locales/<language>/appScreens.json`, translated with the rest of Leafen): Leafen hands its own apps theirs as they connect (`context.words` — the app's under `app`, the shared modules' under `shared`), and an app's screen rebuilds its table from them; a counted word takes its language's form; and the screen's language and title, which its file can't know before Leafen connects it | approvals, briefing, document-viewer, hwp-viewer, import-toolbox, mail, team-quiz, vault, web-clip, webdav |
