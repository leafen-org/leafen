# Office Editor

The office's Word, Excel and PowerPoint engine package: it opens Word, Excel
and PowerPoint files (docx, xlsx, pptx) in WordCraft, GridCraft and DeckCraft
— the Craft apps' web builds (MIT OR Apache-2.0,
<https://github.com/storytold>) — to read and edit them in the browser, and
saves them back in their own format through Leafen's save. The office's
editors (`office-web`) run its engines, and a page's Word, Excel and
PowerPoint files open in its screen (`ui/index.html`, which speaks the app
SDK's file opening).

It is the office's own, not an app: the executable carries it (`embed.go`)
and the office serves it to everyone with the drive, on every server and in
every build (`internal/drive/engine_packages.go`), and offers a page's files
of its kinds to open in it after any page plugin installed for them
(`internal/drive/engine_openers.go`, `internal/app/service_file_openers.go`).
Nobody installs, removes or turns it off. Before 0.10.0 it was a page plugin,
installed at first or from the catalog; an update makes those installs the
office's (`internal/app/office_engines_taken_from_apps.go`).

## Package

`node catalog-apps/office-editor/build-package.mjs [<package.leafenapp>]
[--leafen <leafen binary>]` packs it: this folder's package files with the
ones it takes from elsewhere in Leafen's source, which keeps each once — the
file preview's light view (`internal/app/documentpreview`: `light.js`, its
sheet view, the cell formats it draws and its style — the files named
`light*` — and the engines in `vendor/`) and the Hangul app's Noto
Sans KR WOFF2, which goes in `ui/fonts/`. A release ran it and signed the
package for the official catalog, which no longer offers it to new installs
and carried it to the servers that installed it from there before 0.10.0. The
office takes the same files the same way (`internal/drive/engine_packages.go`). `node scripts/build-builtin-apps.mjs` keeps the copies in `ui/` of
the shared screen modules (`shared-ui.json`) and of the app SDK.

## How it works

`ui/app.js` reads the file through the app SDK and runs the format's engine
(`ui/craft-host.js`) on its page's own canvas in the Craft apps' page host
mode: `data-host="page"` on the canvas, the engine saying
`<app>:ready`, `<app>:save`, `<app>:dirty` and `<app>:failed` in events on
it, and the page handing it the file with `<app>:open`. That needs no frame
of the engine's own — the Craft apps' framed way (`?host=parent`) never
connects where frames have no origin, as an app's frame in Leafen has none.

- Fonts (`ui/fonts.js`): the word processor and the presentations carry no
  Hangul, Japanese or Chinese for a document's text, few other scripts and
  few of the fonts Office files are written in, so the page reads which a
  file needs before it opens and hands the engine those first: the faces of
  the letters it has (`ui/file-letters.js`: its text, its lists' numbers and
  what else an engine draws of it), of the kinds of the fonts it names. A
  font's name, or a language marked, asks for no script's face by itself
  (1.0.136): Word marks an English document in the Chinese or Japanese its
  writer's computer has, and one a tool made names a Japanese font for all
  of East Asia, and each took 7 to 25 MB of faces nothing was drawn with. Calibri, Cambria, Arial, Times New Roman and Courier
  New are drawn with the faces as wide, letter for letter — Carlito, Caladea
  and Liberation —, which both engines know by name: lines break where they
  do in Office, and the file keeps the fonts' own names. One the person sets
  something in later is handed over as the file is next saved. Hangul and the
  Chinese characters among it are drawn in Noto Sans KR and, for the fonts
  with serifs (바탕, 함초롬바탕, 명조), Noto Serif KR: the engines draw text in
  a font they haven't in the face of the kind its name says (Leafen's patch,
  `craft-patches/`, 1.0.29), else in the first font handed to them that has
  the letters, so a file gets the face most of its Hangul is in first and
  the other after it where some is in that. The word
  processor had the Hangul app's WOFF2 copy of Noto Sans KR until 1.0.20,
  which has no Chinese character: they showed as boxes. Japanese is drawn in
  Noto Sans JP, Chinese in Noto Sans SC or TC, by whose characters they are:
  the language the file marks or names a font of, where its set has them all,
  else the first whose set has (`ui/east-asian.js`). Beside Hangul or kana,
  only those the faces of these lack ask for one more; where some of it is set
  in Mincho, Song or Ming, Noto Serif JP, SC or TC too, first where most of
  it is, and the plain face after it either way. The package doesn't carry those three (about
  50 MB): `ui/fetched-fonts.json` lists each file's place among the
  package's, its maker's address at a fixed commit, its size and SHA-256,
  and the server reads it from there the first time a page asks for it,
  keeps it when it is those bytes and serves it as the package's own
  (`internal/drive/engine_fetched.go`, 1.0.27) — the page never asks
  elsewhere; a server that can't reach it answers that it has none, and
  the plain face draws the text. Each lists the languages whose files want
  it, and a server set up in one of them reads it ahead
  (`ReadFontsAhead`). A file waits for all its fonts, their progress shown,
  unless they stop coming for half a minute; one whose fonts couldn't all
  be had says so in a line (`failed`, 1.0.28). Where a file has more than one of Korean,
  Japanese and Chinese, the one most of its text is in comes first. A file
  with none of them gets the face of its person's screen language, where that
  is one of the three, and nothing otherwise but where it has a sign the
  engine's own faces lack (㎡, wide letters; in slides → and ■ too), which
  Noto Sans KR draws. Beside another's letters, that of the person's language
  is read ahead once the file is open. The spreadsheet's engine takes
  no font and draws with its own. Where files are chosen, the fonts most
  files in the screen's language need are read ahead (`readAhead`): its
  script's face and the faces as wide as Calibri, Arial and Times New Roman;
  and the engines, the kind's of a home first, one after another and each
  only where the browser hasn't it yet, unless the line saves data or is
  slow (1.0.45).
- Other scripts: the word processor and the presentations also get, as
  TrueType, the Noto face of each other script a file's text has —
  Devanagari, Thai, Arabic (Naskh; Nastaliq where the file is Urdu, Noto
  Sans Arabic first where it names Tahoma, Segoe UI or a Persian sans font
  such as B Yekan), Hebrew, Ethiopic, Bengali, Gujarati, Gurmukhi, Kannada,
  Malayalam, Tamil, Telugu, Sinhala, Khmer and Myanmar — and that of its
  person's screen language, for what they type, and draw those letters in
  them wherever a run names a font without them (Mangal, Nirmala UI, Arial,
  Calibri, none). Thai, Hebrew and Devanagari also get a face with serifs,
  Noto Serif Thai, Hebrew or Devanagari, where the file names a font of that
  kind (Angsana New, David, Kokila…), and Arabic Naskh beside the sans face
  where it names a Naskh font too (Traditional Arabic, B Nazanin…): the
  engines draw each such font in the face of its kind (1.0.29).
- Emoji and signs: a file whose text has emoji also gets Noto Color Emoji,
  which both engines draw in colour as it is (its COLR tables) — skin tones,
  joined ones and flags too —, and one with a sign their own faces lack (➢, ☒,
  ♞; in slides ☐ and the frame of 1️⃣) Noto Sans Symbols 2. A file without
  them asks for neither. The word processor draws one whose plain form is a
  sign (❤️, ☀️) as that sign, and ❤️‍🔥 as the two it is joined of.
- What is written once a file is open (`ui/written-letters.js`): an emoji
  picked, or a word in a script none of the file's faces has, typed or pasted,
  drew as boxes till the file was opened again. The fonts such letters need
  are read and handed over as they are written (`filesWritten`), the regular
  face first and the bold one after it, and once the writing rests those of
  the kind of the font they are set in; the engine then draws them again — the
  presentations, which keep a slide's picture till it changes, by its size
  going off by a hair for one frame. Till they come the letters are blank, not
  boxes: the engine is handed a face of blank letters made in the page, the
  heaviest there is, which it looks for a letter in last
  (`ui/waiting-face.js`); one that can't be had shows as the box it is. The
  face of the first of Korean, Japanese and Chinese the browser is set to is
  read ahead once a file is open, as is the emoji's as its window opens
  (`control.wordsSoon`).
- Emoji Word wrote (`ui/word-emoji.js`): Word keeps an emoji it put in itself
  twice, in a form of its own and as text, and the font it is in so too. The
  word processor reads the text but not the font, which a save left out of the
  file. It is handed both plainly.
- A new document's lines: a line grows to the tallest font it is drawn in,
  so Hangul typed after Latin letters pushed what is below it down. A document
  made new (`templates/blank.docx`, the document home's templates) says by a
  document variable, `LeafenLineHeightFromRunFont`, that its lines go by the
  fonts its text names, which the word processor (0028 of `craft-patches/`) and
  the light view read. A file without it, or one another program saved without
  it, is laid out as before, its text and look the same.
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
  set one after another as each font draws them alone, but Devanagari and
  Thai, whose letters join, reorder and stack, as the font's own rules shape
  them: Devanagari's joined consonants, its vowel sign written before the
  consonant and the reph above the next, Thai's tone marks raised above a
  vowel above — each glyph where HarfBuzz (harfbuzzjs, loaded only for a
  print with such letters) puts it, and the words they stand for kept in
  their order for a viewer that copies or searches them (`ui/pdf-shaping.js`).
  A letter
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
  (`ui/cell-editing.js`). A save the page makes by itself ends no cell: it is
  made under one opened and not typed in yet, which stays open with its caret
  (`ui/open-cell.js`), and waits for one that is typed in. Keys go to what shows: the editor once it shows,
  else the light view they scroll, also when the frame gets the focus back,
  as after the question about a newer version. Leafen tells the page as it
  gives its frame the focus (`ui/frame-keys.js`), which a browser tells a
  frame of another process only as the first key comes, so that the first
  letter typed is in the file. Before anything in the window
  is typed or pressed, Escape closes it (`ui/closing-key.js`). The spreadsheet
  makes its letters ready anew once a cell gives the workbook a look it had
  none of (a first date, share or bold cell), and looks at no key in the
  drawing it does so in; it is handed the next key once it has drawn all it
  still had to (`ui/late-keys.js`).
- What a sheet's protection allows goes back as the file had it
  (`ui/sheet-protection.js`): the spreadsheet's engine writes objects, links
  and scenarios shut, whatever the file said of them.
- The word processor's web build (0.21.0) asks its own clipboard for what a
  paste brings and has nothing in it, and the presentations' (0.20.0) pastes
  twice, its own last copy and what the browser brings: the words and HTML of
  the browser's paste event go to the engine's paste command instead, once
  (`ui/pasting.js`), but for a paste into one of its boxes. None of the three
  web builds puts in a picture pasted — a screenshot, an image copied on a
  page —: the same file has the engine's Insert › Picture put it in, over the
  cells in a spreadsheet. Words that bring a picture of themselves along, as
  office apps copy them, stay words.
- What the spreadsheet handles differently in a file (an Excel extension it
  drops, such as LibreOffice's calculation setting, or a data bar it draws
  plainer) it says in a message that takes every key and in a bar above the
  sheet; the message closes as the file opens (the engine closes it when
  asked; one that can't takes an Enter once the editor has the focus), here
  and in the drive's office screens, so the first keys go into the sheet,
  and the bar keeps saying it (`ui/opening-message.js`).
- What the engines don't write back is kept (`ui/keep-parts.js`): an
  engine's Save writes some parts afresh from what it read of them — the
  word processor the theme (its fonts for each script, its gradient and
  effect styles) and the styles' links to the theme's fonts and colours,
  which become fixed ones; the spreadsheet the theme's gradient and effect
  styles and the file's category and the date it was made (formatting on
  part of a cell's text it keeps with the cell, draws and prints, by the patch
  `craft-patches/gridcraft/0005-…`). So once the engine has the file open, the page has
  it save the file untouched, which goes nowhere, and on each save
  compares: a theme, or the word processor's styles, written as then goes
  back as the file had it, while what points at the styles still finds it;
  a property the engine never writes is carried over (the date it was last
  changed made now's); a cell formatted in part is the engine's to keep,
  as it keeps the runs with the cell — wherever it goes, apart from every
  other cell of the same text — and a format given to the whole cell
  reaches its runs, as in Excel; one whose runs the engine couldn't read,
  which it writes plain, gets its formatting back where its text and look
  are written as then, followed to where a row or column put in or taken
  out, a cut and paste, a sort or a sheet's new name took it, and no other
  cell takes it for holding the same text (`ui/cell-runs.js`,
  `ui/moved-cells.js`). The file as it was and
  the untouched save are read once; a save reads only itself, the browser
  packing and unpacking its parts (`ui/zip-parts.js`), so a big workbook's
  saves don't hold up the page. The drive's office screens
  (`office-web`) keep their saves the same way.
- What the spreadsheet still drops — formatting on part of a cell's text
  where the person changed that cell's text — the page asks about first, naming
  the cells, and again whenever another such cell is changed after a save
  (`ui/keep-original.js`), keeping the original by default, the changes going
  in a copy right below it (`saveFile` with `copy`), or over the original as
  chosen, whose file as it was stays in the version history. A Leafen that
  can't keep a save as a copy (`context.file.canSaveCopy`) offers saving over
  it or not saving, not saving first. Where the untouched save couldn't be
  had, it asks on the first save of any workbook with such formatting, as
  before. The word processor and the presentations keep such formatting.
- The light view: someone who may change the page sees the file with
  Leafen's file preview's light view (`internal/app/documentpreview`, put in
  the package as above) while the engine loads under it; once the
  engine has the file open and the person rests (no key or button held, no
  scrolling, no words chosen), it takes the view's place with what was read
  still in view — the paragraph, the sheet and its cells, the slide
  (`ui/handover.js`), and the keys go where the person had pressed in it
  (`ui/pressed-place.js`): the cell, the place in the paragraph, the object of
  the slide, or nowhere till the editor is pressed, where that isn't to be
  found. A new or empty document, with nothing to show, waits
  for the engine instead. A phone, someone who may not change the page, a
  browser with neither WebGPU nor WebGL2 and a file the engine couldn't open
  read with the light view alone; a wider touch screen and a narrow window
  read first, with the editor a press away. A sheet in the light view zooms
  from the bar above it, as Leafen's preview does from its head
  (`ui/sheet-zoom.js`); the editor has its own zoom. A document's and a
  deck's text in the light view is drawn in the faces the engines draw it
  with (`light-fonts.js`, by `fonts.js`'s `facesNamed`): Carlito for Calibri
  and the other faces as wide as Office's, and each East Asian font's face of
  its kind and country, its East Asian letters ahead of the Latin font named
  beside it, fetched as the text drawn wants them — so its lines break where
  the editor's do, and the engine takes its place without moving them
  (1.0.47). The drive's preview, which reads with this package, draws so
  too, and so does the pages' file preview frame, which hasn't the package
  beside it: the page that frames it names where the package's files are for
  the person (1.0.50). Where a page knows the kind of file before it has come,
  the light view's modules and what draws that kind are asked for at once and
  ahead of what else the page asks for (`light-ready.js`, 1.0.50). What draws
  the kind is asked for before the modules, a sheet's view only for a sheet,
  and a deck's first slide is drawn first, the slides after it as they come
  into view (1.0.64).
- One of each control over a page's file (`ui/engine-title.js`): the engine's
  title row — the file's name, a switch to save by itself, its own start
  screen, Save, Share and the way to its makers — is cut away, as the window in
  Leafen around it names the file, downloads it and has the one Save; undo and
  redo stand in the bar over the engine. While the engine shows its File
  screen, one of its windows or a slideshow, all of it is shown.
- Inside Leafen (`ui/outside.js`): the engines' buttons to their makers'
  community, site and source go nowhere, a link in the document opens in a
  new tab once the person agrees, and the engines' Open — which would put
  another file in place of the page's — closes with a word on where files
  open. The engines start in the person's language and Leafen's theme where
  they take them: the word processor and the spreadsheet the language
  through their own commands (`fitLanguage`), the presentations the
  dark theme through theirs (they have no catalogs: the page hands their
  empty notes field the original's words in Korean, 발표자 노트를 추가하려면
  클릭하세요., and leaves their own in English). The word
  processor records new comments and tracked changes under the person's
  display name and its initials (`context.file.author`; the drive's office
  screens hand the same name), and the spreadsheet the comments and replies
  the person writes under that name, which it reads from the page's address
  only as it starts — the name is put there before it starts and taken out
  once it has; the presentations keep their own, which no command sets. The word
  processor's Zotero tab is hidden — its commands reach the Zotero desktop
  app, which the frame can't —, and so is its tabs' Share button, which opens
  the engine's own export where the page shares the file, and a document the engines' File › New (or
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
known vulnerabilities, and Leafen's patches applied on the tag
(`craft-patches/`, whose README lists each, why, and whether it was offered
to storytold; each build keeps those it was built with in `leafen-changes/`);
the About window's credits are the tag's, as the
release's refreshed list isn't kept. The other fonts were taken from their
release archives as they are (each archive's SHA-256 in
`scripts/vendored-libraries.json`) — those of the scripts beside Latin,
Noto Sans Thai and Noto Sans Devanagari as their releases publish them on
`notofonts/notofonts.github.io` (commit
`a8831931a4448acfd28a3a2f21b128146e83a3a4`, each file's version the
release's):

| Folder | From | Kept |
| --- | --- | --- |
| `wordcraft-web-0.21.0` | WordCraft's tag `v0.21.0` (commit `261c6192c03d90fe6de6ca2ccd4beae37f865159`), with craft-i18n `02f5956811881daad9ea25c87501671b1e140a97` and craft-fonts `b076417b5880bd4154bd22f00695b1d28c6bea83`, with the patches in `craft-patches/wordcraft/` (0001 to 0005) and, on craft-i18n, `craft-patches/craft-i18n/` (0001 and 0002), listed in `craft-patches/README.md` | the glue module and its snippet as built, the WebAssembly zstd-compressed, `LICENSE-APACHE`, `LICENSE-MIT`, `NOTICE`, `ATTRIBUTION.md` and the licenses of the fonts it carries (`licenses/`), and the patches (`leafen-changes/`) |
| `gridcraft-web-0.20.0` | GridCraft's tag `v0.20.0` (commit `fc9fd456b70041e7beced6d295085b83349c3ea3`), with the patches in `craft-patches/gridcraft/` (0001 to 0015, listed there) | the glue module and its snippet as built, the WebAssembly zstd-compressed, `LICENSE-APACHE`, `LICENSE-MIT`, `NOTICE` and `ATTRIBUTION.md`, and the patches (`leafen-changes/`) |
| `deckcraft-web-0.20.0` | DeckCraft's tag `v0.20.0` (commit `99f845c691382f9d6e38d224cd19b617ac49096d`), with the patches in `craft-patches/deckcraft/` (0001 to 0008, listed there) | the same, and the patches (`leafen-changes/`) |
| `noto-sans-kr-2.004` | Noto Sans KR Regular and Bold from `notofonts/noto-cjk` at `Sans2.004` (SIL OFL 1.1) | the two OpenType files zstd-compressed, with the license, for the Hangul and Chinese characters of documents and presentations and for the spreadsheet's print |
| `noto-serif-kr-2.003` | Noto Serif KR Regular and Bold from `notofonts/noto-cjk` at `Serif2.003` (SIL OFL 1.1) | the same, for files written mostly in a Korean face with serifs |
| `carlito-1.104` | Carlito from `google/fonts`' `ofl/carlito` at commit `605c9f29dd57` (SIL OFL 1.1, Reserved Font Name Carlito) | its four TrueType files as published, only zstd-compressed, with `OFL.txt` as the license, for Calibri |
| `caladea-1.001` | Caladea from `google/fonts`' `ofl/caladea` at commit `13c010f76605` (SIL OFL 1.1) | the same, for Cambria |
| `liberation-2.1.5` | Liberation Sans, Serif and Mono from `liberationfonts/liberation-fonts`' release 2.1.5 (SIL OFL 1.1, Reserved Font Name Liberation) | their twelve TrueType files as published, only zstd-compressed, with the release's `LICENSE`, for Arial, Times New Roman and Courier New |
| `noto-sans-2.015` | Noto Sans Regular and Bold from `notofonts/latin-greek-cyrillic`'s release `NotoSans-v2.015` (SIL OFL 1.1) | the two static unhinted OpenType files of the release archive zstd-compressed, with its license, for the spreadsheet's print |
| `noto-sans-thai-2.002` | Noto Sans Thai Regular and Bold from `notofonts/thai`'s release `NotoSansThai-v2.002` (SIL OFL 1.1) | the same, and the static unhinted TrueType files zstd-compressed for the word processor's Thai |
| `noto-sans-devanagari-2.007` | Noto Sans Devanagari Regular and Bold from `notofonts/devanagari`'s release `NotoSansDevanagari-v2.007` (SIL OFL 1.1) | the same, and the static unhinted TrueType files zstd-compressed for the word processor's Devanagari |
| `noto-sans-jp-2.004` | Noto Sans JP Regular and Bold from `notofonts/noto-cjk` at `Sans2.004` (SIL OFL 1.1) | the two OpenType files zstd-compressed, with the license, for Japanese |
| `noto-sans-sc-2.004` | Noto Sans SC Regular and Bold, the same | the same, for Chinese |
| `noto-sans-tc-2.004` | Noto Sans TC Regular and Bold, the same | the same, for Taiwan's, Hong Kong's and Macao's Chinese |
| `noto-naskh-arabic-2.021` | Noto Naskh Arabic Regular and Bold, release `NotoNaskhArabic-v2.021` of `notofonts/arabic` (SIL OFL 1.1) | the static unhinted TrueType files zstd-compressed, with the release's `OFL.txt`, for Arabic |
| `noto-sans-arabic-2.013` | Noto Sans Arabic, release `NotoSansArabic-v2.013` of `notofonts/arabic` | the same, for Arabic a file sets in Tahoma or Segoe UI |
| `noto-nastaliq-urdu-4.000` | Noto Nastaliq Urdu, release `NotoNastaliqUrdu-v4.000` of `notofonts/nastaliq` | the same, for Urdu |
| `noto-sans-hebrew-3.001` | Noto Sans Hebrew, release `NotoSansHebrew-v3.001` of `notofonts/hebrew` | the same, for Hebrew |
| `noto-serif-hebrew-2.004` | Noto Serif Hebrew, release `NotoSerifHebrew-v2.004` of `notofonts/hebrew` | the same, for Hebrew a file sets in David, Frank Ruehl or Narkisim |
| `noto-serif-thai-2.002` | Noto Serif Thai, release `NotoSerifThai-v2.002` of `notofonts/thai` | the same, for Thai a file sets in Angsana New and the other Thai fonts with serifs |
| `noto-serif-devanagari-2.006` | Noto Serif Devanagari, release `NotoSerifDevanagari-v2.006` of `notofonts/devanagari` | the same, for Devanagari a file sets in Kokila or Aparajita |
| `noto-sans-ethiopic-2.102` | Noto Sans Ethiopic, release `NotoSansEthiopic-v2.102` of `notofonts/ethiopic` | the same, for Amharic and the other Ethiopic writing |
| `noto-sans-bengali-3.011` | Noto Sans Bengali, release `NotoSansBengali-v3.011` of `notofonts/bengali` | the same, for Bengali |
| `noto-sans-gujarati-2.106` | Noto Sans Gujarati, release `NotoSansGujarati-v2.106` of `notofonts/gujarati` | the same, for Gujarati |
| `noto-sans-gurmukhi-2.004` | Noto Sans Gurmukhi, release `NotoSansGurmukhi-v2.004` of `notofonts/gurmukhi` | the same, for Punjabi |
| `noto-sans-kannada-2.006` | Noto Sans Kannada, release `NotoSansKannada-v2.006` of `notofonts/kannada` | the same, for Kannada |
| `noto-sans-malayalam-2.104` | Noto Sans Malayalam, release `NotoSansMalayalam-v2.104` of `notofonts/malayalam` | the same, for Malayalam |
| `noto-sans-tamil-2.004` | Noto Sans Tamil, release `NotoSansTamil-v2.004` of `notofonts/tamil` | the same, for Tamil |
| `noto-sans-telugu-2.005` | Noto Sans Telugu, release `NotoSansTelugu-v2.005` of `notofonts/telugu` | the same, for Telugu |
| `noto-sans-sinhala-3.000` | Noto Sans Sinhala, release `NotoSansSinhala-v3.000` of `notofonts/sinhala` | the same, for Sinhala |
| `noto-sans-khmer-2.004` | Noto Sans Khmer, release `NotoSansKhmer-v2.004` of `notofonts/khmer` | the same, for Khmer |
| `noto-sans-myanmar-2.107` | Noto Sans Myanmar, release `NotoSansMyanmar-v2.107` of `notofonts/myanmar` | the same, for Burmese |
| `noto-color-emoji-2.057` | Noto Color Emoji from `googlefonts/noto-emoji` at `v2026-09-24-unicode18_0`, 2D v2.057 (SIL OFL 1.1) | its `Noto-COLRv1.ttf` as published, only zstd-compressed, with that folder's license, for emoji |
| `noto-sans-symbols-2-2.008` | Noto Sans Symbols 2, release `NotoSansSymbols2-v2.008` of `notofonts/symbols` (SIL OFL 1.1) | the static unhinted TrueType file zstd-compressed, with the release's `OFL.txt`, for signs |
| `harfbuzzjs-1.6.4` | harfbuzzjs 1.6.4 from npm (HarfBuzz 15.0.0 built for WebAssembly, MIT) | `index.mjs` and `harfbuzz.js` as published, `harfbuzz.wasm` zstd-compressed, and its `LICENSE`, for shaping the spreadsheet print's Devanagari and Thai |

The WebAssembly is kept zstd-compressed, a fifth of its size (WordCraft's
127.6 MB is 28.2 MB, where gzip made it 44.4 MB; the other two 38.8 MB,
10.1 and 9.8 MB, where gzip made them 14.4 and 14.2), at level 19 with a
window of 8 MB, the most a browser unpacks, beside the name the app reads it
at (1.0.46): the server sends the bytes kept to a browser that unpacks zstd
and the WebAssembly unpacked, gzipped, to one that doesn't
(`internal/keptzstd`). The fonts are kept so too (1.0.50): 52.5 MB where
gzip made them 58.5 — Noto Serif KR's two faces 10.3 MB where they were 12.0
—, and the app reads them by their own names, as the server answers them. Each build's page and icon stay out:
the app has its own page.
