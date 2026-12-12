# Office Editor

A catalog app that opens Word, Excel and PowerPoint files (docx, xlsx, pptx)
in WordCraft, GridCraft and DeckCraft — the Craft apps' web builds (MIT OR
Apache-2.0, <https://github.com/storytold>) — to read and edit them in the
browser, and saves them back in their own format through Leafen's save.

An administrator installs it from "Browse apps"; it is not part of Leafen's
executable. Without it, a pressed Word, Excel or PowerPoint file opens in
Leafen's own preview, to read and download.

## Package

`node catalog-apps/office-editor/build-package.mjs [<package.leafenapp>]
[--leafen <leafen binary>]` packs it: this folder's package files with the
ones it takes from elsewhere in Leafen's source, which keeps each once — the
file preview's light view (`internal/app/documentpreview`: `light.js`, its
sheet view and style, and the engines in `vendor/`) and the Hangul app's Noto
Sans KR WOFF2, which goes in `ui/fonts/`. A release runs it and signs the
package. `node scripts/build-builtin-apps.mjs` keeps the copies in `ui/` of
the shared screen modules (`shared-ui.json`) and of the app SDK.

## How it works

`ui/app.js` reads the file through the app SDK and runs the format's engine
(`ui/craft-host.js`) on its page's own canvas in the Craft apps' page host
mode: `data-host="page"` on the canvas, the engine saying
`<app>:ready`, `<app>:save`, `<app>:dirty` and `<app>:failed` in events on
it, and the page handing it the file with `<app>:open`. That needs no frame
of the engine's own — the Craft apps' framed way (`?host=parent`) never
connects where frames have no origin, as an app's frame in Leafen has none.

- Hangul: the word processor and the presentations carry no Hangul for a
  document's text, so the page hands them Noto Sans KR before the file
  opens — the word processor the Hangul app's WOFF2 copy (`ui/fonts/` in the
  package), the presentations, whose engine takes only TrueType or OpenType,
  `ui/vendor/noto-sans-kr-2.004`.
- Saving: the engine's Save, Ctrl+S and the bar's Save hand the file over,
  and it goes back through Leafen's save in its own format (a save over a
  newer version offers overwrite, save as a copy or open the latest). The
  bar says what Leafen has (`ui/saving.js`): an engine counts its document
  saved the moment it hands it over. An export to PDF prints (the engines'
  Print hands one over too); other exports and copies download through
  Leafen (`downloadFile`, at the person's press), and a Leafen without
  downloads for apps says where to get the file. The word processor's and
  the spreadsheet's Print (and the spreadsheet's Ctrl+P) load the PDF they
  make in a hidden frame of the page to print it, which the app's frame
  can't: the page takes that PDF and Leafen prints it (`ui/craft-host.js`).
  The spreadsheet's PDF sets every letter its standard fonts lack in one
  font it doesn't embed, of the Chinese collection (Adobe-GB1), full-width:
  it has no Hangul and lacks the kanji and traditional characters outside
  the simplified set, so those printed blank, and Cyrillic and Greek came
  out an em apart, Thai and Devanagari not at all. Before Leafen prints it,
  each such letter is set in the first of these fonts that has it: Noto
  Sans KR (Hangul, kana, its eight thousand han characters, Cyrillic, much
  of Greek), then Noto Sans (Latin, Greek and Cyrillic whole), Noto Sans
  Thai and Noto Sans Devanagari — a word of Latin, Greek or Cyrillic in the
  first that has all of it — the part of the font the text draws embedded
  at the font's own widths, each line kept where its cell's alignment puts
  it, its underline and strikethrough moved and shortened with its text
  (`ui/cff-font.js`, `ui/pdf-embed.js`, `ui/pdf-lines.js`). The letters are
  set one after another as each font draws them alone, without the
  shaping a script whose letters join or reorder needs (Devanagari's joined
  consonants and its vowel sign written before the consonant). A letter
  none has is set in the Korean collection (Adobe-Korea1) if its run has
  Hangul, else the Japanese one (Adobe-Japan1) if it has kana or is a
  Japanese kanji outside the simplified set, else it stays in the Chinese
  one — all in an update appended to the PDF (`ui/pdf-fonts.js`). The
  fonts are read the first time a sheet prints. The engine
  sets those letters in one face, a bold or italic cell's too, though it
  sets the cell's other letters in the standard fonts' bold and oblique
  faces: a run takes the style its cell's standard-font letters show, or,
  for a cell with none (a word of Hangul alone), the style the engine's
  print preview and its HTML of the active sheet (its workbook as JSON when
  the print holds another sheet) give the cell of that text
  (`ui/pdf-cells.js`). A bold run is set in the fonts' bold faces, read the
  first time a print has one, its letters they lack filled and outlined;
  an italic one leans 12°, as the oblique faces do. The spreadsheet counts what is being typed into
  a cell only once the cell is entered, and its Save does nothing until
  then, so the page holds it as not saved and enters the cell before saving
  (`ui/cell-editing.js`). Keys go to what shows: the editor once it shows,
  else the light view they scroll, also when the frame gets the focus back,
  as after the question about a newer version. Before anything in the window
  is typed or pressed, Escape closes it (`ui/closing-key.js`).
- What the spreadsheet handles differently in a file (an Excel extension it
  drops, such as LibreOffice's calculation setting, or a data bar it draws
  plainer) it says in a message that takes every key and in a bar above the
  sheet; the message closes as the editor shows and has the focus, so the
  first keys go into the sheet, and the bar keeps saying it
  (`ui/opening-message.js`).
- The light view: someone who may change the page sees the file with
  Leafen's file preview's light view (`internal/app/documentpreview`, put in
  the package as above) while the engine loads under it; once the
  engine has the file open and the person rests (no key or button held, no
  scrolling, no words chosen), it takes the view's place with what was read
  still in view — the paragraph, the sheet and its cells, the slide
  (`ui/handover.js`). A new or empty document, with nothing to show, waits
  for the engine instead. A phone, someone who may not change the page, a
  browser with neither WebGPU nor WebGL2 and a file the engine couldn't open
  read with the light view alone; a wider touch screen and a narrow window
  read first, with the editor a press away.
- Inside Leafen (`ui/outside.js`): the engines' buttons to their makers'
  community, site and source go nowhere, a link in the document opens in a
  new tab once the person agrees, and the engines' Open — which would put
  another file in place of the page's — closes with a word on where files
  open. The engines start in the person's language and Leafen's theme where
  they take them: the word processor both from the page's address, the
  spreadsheet the language through its own command, the presentations the
  dark theme through theirs (they have no Korean words). The word
  processor's Zotero tab is hidden — its commands reach the Zotero desktop
  app, which the frame can't — and a document the engines' File › New (or
  one of its templates) opens beside the page's file closes as it opens,
  with a word on making new documents from Leafen's Library → Documents
  (`ui/engine-fit.js`).

## Engines

`ui/vendor` holds the engines built from their releases' tags, and Noto Sans
KR, put there by
`node catalog-apps/office-editor/build-craft.mjs <work folder>`, which builds
each as its release did (`trunk build --release` with the release's version,
date and commit, and the craft-i18n and craft-fonts commits it took) but with
serde_json 1.0.157 in place of the 1.0.154 their lockfiles pin, which has
known vulnerabilities; the About window's credits are the tag's, as the
release's refreshed list isn't kept. The other fonts were taken from their
release archives as they are (each archive's SHA-256 in
`scripts/vendored-libraries.json`):

| Folder | From | Kept |
| --- | --- | --- |
| `wordcraft-web-0.19.1` | WordCraft's tag `v0.19.1` (commit `5d658dc033f3139926839bffd6ae0eef558c210c`), with craft-i18n `e56d26244bbac099bfd42e23fb12f78a4be418a7` and craft-fonts `b076417b5880bd4154bd22f00695b1d28c6bea83` | the glue module and its snippet as built, the WebAssembly gzip-compressed, `LICENSE-APACHE`, `LICENSE-MIT`, `NOTICE`, `ATTRIBUTION.md` and the licenses of the fonts it carries (`licenses/`) |
| `gridcraft-web-0.20.0` | GridCraft's tag `v0.20.0` (commit `fc9fd456b70041e7beced6d295085b83349c3ea3`) | the same |
| `deckcraft-web-0.20.0` | DeckCraft's tag `v0.20.0` (commit `99f845c691382f9d6e38d224cd19b617ac49096d`) | the same |
| `noto-sans-kr-2.004` | Noto Sans KR Regular and Bold from `notofonts/noto-cjk` at `Sans2.004` (SIL OFL 1.1) | the two OpenType files gzip-compressed, with the license, for the presentations' Hangul: their engine takes no WOFF2 (the word processor gets the Hangul app's WOFF2 copy, smaller) |
| `noto-sans-2.015` | Noto Sans Regular and Bold from `notofonts/latin-greek-cyrillic`'s release `NotoSans-v2.015` (SIL OFL 1.1) | the two static unhinted OpenType files of the release archive gzip-compressed, with its license, for the spreadsheet's print |
| `noto-sans-thai-2.002` | Noto Sans Thai Regular and Bold from `notofonts/thai`'s release `NotoSansThai-v2.002` (SIL OFL 1.1) | the same |
| `noto-sans-devanagari-2.007` | Noto Sans Devanagari Regular and Bold from `notofonts/devanagari`'s release `NotoSansDevanagari-v2.007` (SIL OFL 1.1) | the same |

The WebAssembly and the fonts are kept gzip-compressed — about a third of
their size in the package and on the wire — and the app unpacks them in
the browser (`DecompressionStream`). Each build's page and icon stay out:
the app has its own page.
