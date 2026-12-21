# Word, Excel, PowerPoint and Hangul files

<!-- guide-sources:
office-web/src/Home.tsx
office-web/src/Start.tsx
office-web/src/HomeSettings.tsx
office-web/src/Editor.tsx
office-web/src/EditorHead.tsx
office-web/src/VersionHistory.tsx
office-web/src/menus/KeysWindow.tsx
office-web/src/CompareDocuments.tsx
office-web/src/compare.ts
office-web/src/menus/engine-keys.json
office-web/src/locales/en/office.json
catalog-apps/office-editor/README.md
catalog-apps/office-editor/ui/fonts.js
internal/drive/engine_packages.go
internal/drive/lines.go
-->

This chapter shows how Leafen Drive opens, edits and saves Word, Excel,
PowerPoint and Hangul files: the home screen of each kind, templates, the
editor around a file, saving and the version history. It is for everyone who
has the drive. The office is in early access, which a small orange dot before
its name on the start screen says and a card says the first time you open it
each day: its editors open,
edit and save a file in its own format, and a person keeps a copy of what
matters.

The editors are the office's own: Craft's WordCraft, GridCraft and DeckCraft
for Word, Excel and PowerPoint files and rhwp for Hangul files come inside
Leafen, on every server and in the desktop app, ready from the first start.
No administrator installs or removes them, and since 0.10.0 every person with
the drive has them: an organization can't narrow them to some of its people or
turn them off. A server's administrator may turn the office off for everyone
on the server, as the drive with it ([Self-hosting](../self-hosting.md#services)):
the drive then opens these files in its preview, a page's Word, Excel and
PowerPoint files open in the pages' own preview and its Hangul files download,
and the office's files stay in the drive as they are. They open a page's Word, Excel, PowerPoint and
Hangul files too ([File apps](file-apps.md)). **Manage apps**
(the start screen's, also **Server admin** → **Apps**) lists the office as it
lists the pages, the messenger and the drive: the people who use it, the
drive's, and what its Word, Excel, PowerPoint and Hangul files take, which the
drive's line counts among all its files too.

The office and the drive are run together. Their organization's settings —
sharing, templates, outside editors and the rest — are in the drive's
**Drive and Office admin console**, which asks its administrator to confirm
it's them as [Drive](drive.md#opening-the-drive) says, and both call the
organization by the server's name.

## A home for each kind

Each kind of file has its own home, at its own address:

| Home | Address | Its files |
| --- | --- | --- |
| **Word files** | `/office/document` | `.docx` |
| **Excel files** | `/office/spreadsheets` | `.xlsx` |
| **PowerPoint files** | `/office/presentation` | `.pptx` |
| **Hangul files** | `/office/hwp` | `.hwp`, `.hwpx` |

`/office` alone opens **Word files**. A home lists the files of its kind in the
drive, newest first, and starts new ones; the files themselves stay in the
drive, one file in one place. **Hangul files** shows in the menus by itself
for a person whose screen is in Korean; anyone else turns it on in
**Settings** (**Show Hangul files in New and the office menu**). A Hangul file
already in the drive opens for everyone.

The **Main menu** (☰, top left) goes between the homes, opens **Settings**,
opens this chapter under **Help**, and goes back to the **Drive**. Beside
**Settings** the server's administrator has **Server admin**, the server
admin page; in a browser **Start screen** goes back to the server's start
screen.

On a home:

- **Start a new …**: a blank file, and templates beside it. **Template
  gallery** shows them all, by category, with your organization's own
  templates in their own tab. ⋮ → **Hide all templates** hides the row (turn it
  back on in **Settings** → **Show recent templates on home screens**). A
  blank file you close without writing anything in it — from here, the
  drive's **New** menu or **File** → **New** — goes to the trash by itself,
  and is back when you open it again. One you wrote in, renamed, moved,
  starred, shared or commented on stays, as does one still open in another
  tab or on another device.
- **Recent …**: **Owned by anyone**, **Owned by me** or **Not owned by me**;
  **Last opened by me**, **Last modified by me**, **Last modified** or
  **Title**; a list or a grid. Each card shows the file's first page.
- **Open a file** (the folder button): pick a file from the drive, paste its
  address, or upload one.
- Dropping files on a home uploads them to **My Drive**; one file opens in its
  editor at once.

## Settings

**Settings** in the main menu has, as Google's:

- **Language**, your account's, and **Always show right-to-left controls**: a
  document's **Format** menu then begins with **Left-to-right text** and
  **Right-to-left text**.
- **Show recent templates on home screens**, and **Show Hangul files in New
  and the office menu**.
- **Offline**: this device keeps your recent files to create, open and edit
  while it has no connection. It is turned on in the drive's settings, for
  the drive and the office at once; not on a public or shared computer. An
  editor's **File › Make available offline** keeps that one file too, and
  where this device keeps none yet it leads to those settings.
- **Activity dashboard** → **Show my view history**: whether the files'
  activity dashboards (**Tools › Activity dashboard**) show that you viewed
  them. One file's dashboard can hide your views of it alone.

## Templates

Leafen writes its own templates, in Korean and English. An organization keeps
its own: anyone submits a file (or a copy of it) to the gallery's
organization tab under one of its categories, and, as the administrator sets
it in the admin console, it shows at once or once an administrator approves
it. An administrator can also give a unit or a group a default template for
new presentations.

## The editor

A file opens in its editor from the drive, from a home, or from its address,
`/office/<kind>/d/<id>/edit`. Around the file are the drive's head and menus:
the name (rename it in place), star, move, the save state, **Version
history**, comments, **Share**, and the menu bar and toolbar of its kind; a
presentation has **Slideshow**. Inside is the editor engine: WordCraft,
GridCraft and DeckCraft for Word, Excel and PowerPoint files, rhwp for Hangul
files.

- An engine is tens of megabytes, which a browser fetches once. A file opened
  before its engine is there shows at once to read, and the head says how much
  of the editor has come; it can be edited as soon as the editor is here, which
  the head says too. Typing before then changes nothing, and the head says why.
  The drive and the office homes fetch the editors while they sit idle, so the
  first file opened is usually ready at once; not on a connection that saves
  data.
- The menus are the original's. **Help › Search the menus** (Alt+/) finds any
  of their lines, and every command of Word's, Excel's and PowerPoint's
  ribbons too, by the name the ribbon gives it in English or Korean
  ("Mail Merge", "변경 내용 추적"), and does the one chosen. A Hangul file has
  the same menu bar and toolbar, each line running the command of its editor
  that does it; the editor's own commands the original has no line for are
  found by the editor's names ("블록 합계", "찾아가기", "Paragraph Band").
  **Help**'s other lines open this chapter, the releases' notes (**Updates**)
  and the project's issues (**Help improve Leafen**); a spreadsheet's
  **Function list** opens the editor's window of its functions.
- **File › Download** keeps a document as a web page zipped with its pictures
  beside it, or as an EPUB publication, besides Word's own formats; a
  presentation as plain text or the slide shown as a JPEG picture too; a
  spreadsheet as an OpenDocument spreadsheet (.ods) as well. The .ods carries
  the values, formulas, number formats, fonts, fills, borders, merged cells,
  sheet names, column widths, row heights, hidden rows, columns and sheets,
  notes and links; charts, pictures and shapes, conditional formatting, data
  validation, pivot tables, sparklines and table styles stay out, and a formula
  the OpenDocument format has no form for keeps only its value. What stays out
  is said as the file downloads.
  **File › Language** lists the languages a document or a presentation may be
  written in, as the original does.
- **View › Comments** hides or shows a document's comments beside its pages,
  and **Show all comments** opens the file's comments in a side pane; **Show
  Drive comments** opens those kept beside the file.
- **Tools › Review suggested edits** of a document opens a box at the top
  right, as the original's (its two presses, Ctrl+Cmd+O then Ctrl+Cmd+U): it
  goes from one suggestion to the next, accepts or rejects each, and from the
  list beside **Accept** and **Reject** all of them, saying how many there are;
  it shows the document as if all were accepted, too, and as if all were
  rejected, to read only while it does, with no ruler and a short toolbar
  that keeps zoom and print. **View › Collapse tabs & outlines sidebar** has its
  two presses as well, Ctrl+Cmd+A then Ctrl+Cmd+H.
- **View › Mode** of a presentation reads it as its readers do: **Commenting**
  with its comments, and **Viewing** as it will be shown or printed, the menus
  as the original's in each; **Editing** takes you back to the slide you were
  reading. What was not yet saved is saved first, and the editor stays open
  behind, its undo kept.
- **Document tabs** stands beside a document's pages, as the original's
  sidebar: the one tab a Word file has, and under it the document's headings,
  and its title, each going to its heading, the one the caret is under marked.
  The arrow or **View › Collapse tabs & outlines sidebar** folds it, the round
  button or **Expand tabs & outlines sidebar** brings it back, and it stays as
  you keep it, as it does for a document you only read. Word's own Navigation
  pane is still found by **Help › Search the menus**. Point at a heading there
  and press **Remove from outline** (the ✕) to leave it out; the heading itself
  stays as it is, and a right click on it offers **Add to document outline**.
  The file keeps this, so Word shows the same outline.
- **Insert › Image** puts in a picture uploaded from the computer, from the
  drive, taken with the computer's **Camera** (the browser asks to use it
  first), or read from a web address (**By URL**). Leafen's server reads that
  address for you, so a picture shows even from a site that lets no other page
  read it; an address on the server's own machine or its private network is
  refused, and so is anything that isn't a picture. A screenshot or an image
  you copied goes in with ⌘V (Ctrl+V on Windows and Linux) or **Edit ›
  Paste**, over the cells in a spreadsheet.
  **Upload**, down the right of a presentation, opens the drive's pictures too.
- **Insert › Chart › From spreadsheet** puts in a chart of an Excel file of
  the drive: choose the file, then one of its charts. Kept **Linked to
  spreadsheet**, it is listed in **Tools › Linked objects**, which shows
  **Update** once the spreadsheet has changed and fills the chart again with
  its values.
- **Insert › Smart chips** puts in a person, a file or a messenger space you
  are in as a link with its name — to write to the person, to open the file or
  the space here — chosen in a box at the caret that finds them as you type. A
  **Dropdown** chip is a list to choose from and a placeholder chip a box to
  fill in, both content controls Word opens as such; a person's or a file's
  placeholder, pressed, opens the same box, and the chip takes its place.
  **Tools › Variables** keeps a document's variables: each one inserted shows
  its value, and a value changed there changes everywhere it is. Each card
  says how many times the document shows the variable; point at it to rename
  it, insert it, or delete it with every place that shows it. Word keeps
  them as the document's custom properties and the fields that show them.
  **Format › Table › Set column type** gives the empty cells of the column the
  caret is in a date, a dropdown, a person's or a file's chip to fill in — a
  dropdown also the cells whose words are one of its choices —, and **None**
  takes them away, what was chosen kept as text. A cell of other words stays
  as it is, a red corner on the screen telling that it isn't of the column's
  type; the file holds no mark.
- **Insert › Table › Templates** and **Insert › Templates** put in the
  original's ready tables — a decision log, a review tracker, a product roadmap
  and more; **More** lists them all in a side sheet — their people, files,
  dates and choices as chips to fill in. **Insert › Page elements** puts in a
  table of contents in one of three looks, page numbers at the head or foot
  from the first or the second page, and the count of pages. A checklist ticks
  its items struck through or not, as chosen under **Format › Bullets &
  numbering**, whose **List options** change the marks of a list or go on
  numbering from the list before. **Format › Paragraph styles › Options**
  saves the document's styles as your own and puts them on another document;
  they are kept with your account.
- In a spreadsheet, **Insert › Smart chips** puts a person or a file in the
  cell as a link, **Format › Smart chips** shows the people chips chosen by
  their name, last name first, or address, and **Data › Data extraction**
  writes what chips chosen say — a person's name and address, a file's name,
  owner, times and type — in the cells beside them, people and files mixed,
  however many are chosen, a whole column too; where the drive can't tell a
  chip's facts, its cells are left empty and the side sheet says so.
- In a spreadsheet, **Edit › Move** moves the rows or columns chosen one
  place, **Insert › Function** lists the functions by category, **Data ›
  Column stats** shows a column's counts, most and least frequent values and
  sums beside the sheet, and **Data › Data cleanup** suggests what to clean —
  extra spaces, rows written twice — and trims whitespace. **File › Settings**
  sets how the workbook calculates. **File › Import** brings in a file of the
  drive: a CSV or tab-separated file's rows in a new sheet, over the sheet
  shown, after its rows or from the cell chosen, split as you choose; a
  workbook as a new spreadsheet of its own. A file that would go past the
  sheet's last row (1,048,576) or column isn't brought in, and you're told
  why. **Insert › Prebuilt tables**
  puts in a ready table from the cell chosen — event tasks, a budget, a
  tracker — with its headings, its dropdowns and their colours, and a row
  that sums where it has one.
- **Data › Protect sheet** in a spreadsheet keeps the sheet as it is, as Excel
  does: its locked cells take no change, and nor do its notes, comments, links,
  pictures, charts, tables and formatting rules, and the editor says why. What
  an Excel file's own protection allows is allowed, and stays so when the file
  is saved. **Data › Unprotect sheet** lifts it.
- In a presentation, **File › Make a copy** copies the **Entire
  presentation**, or only the **Selected slides** as a new presentation in
  the same folder, shared with the same people and without the speaker
  notes if you choose. **File › Print preview** shows the pages as they
  will print — a slide a page, with its notes, or handouts of one to nine
  slides a page — to download as a PDF or print. **Insert › Shape** has the
  original's four galleries —
  shapes, arrows, callouts and equation shapes — and **Insert › Line** an
  arrow, and a **Curve**, **Polyline** or **Scribble** drawn on the slide:
  press for each point and double-press to end (a press on the first point
  closes the shape), or drag for a scribble; Esc lets it be. **Format › Text** sets letter spacing and the text's colours, and
  **Slide › Move slide** moves the slide shown or those chosen to the
  beginning, up, down or to the end. **View › Guides › Edit guides** sets
  each guide's place from the slide's top left in centimetres, takes guides
  away and adds them. The toolbar's **Zoom** is a tool, as in
  the original: while it is on, each press on the slide zooms in (with Shift,
  out), and Esc or **Select** turns it off. In **View › Theme builder**, the
  toolbar's **Colors** opens **Theme colors**, where each of the theme's
  colours is picked from a list and changed, every slide drawn in it
  following; a new layout is named **Custom layout 1**, **2** and on.
  **Rename** over the slide renames the layout being edited or, with the
  theme chosen, the theme, a name the saved file keeps; **Insert ›
  Placeholder** puts a title, subtitle or body placeholder or a picture's
  frame on a layout.
- A presentation's **Slideshow** list has **Presentation display options** —
  the presenter view, from the first slide or the one shown, full screen or
  not — and **Presenter view**: the slideshow
  with a window of its own beside it, whose **Audience tools** start a Q&A
  session — for anyone with its address, or for the people of your
  organization — and whose **Speaker notes** show the notes of the slide
  shown. While the session takes questions, the top of the slides says where
  to ask: the audience asks there, signed in or not as the session lets,
  likes or dislikes what others asked, and the presenter shows one question
  at a time over the slides. When the presenter stops taking questions, the
  audience can no longer ask or vote. **Tools › Q&A history** lists the sessions that
  were and their questions.
- **Tools › Notification settings** chooses which of a file's comments you are
  told of, and in a document whether you are told when someone else adds or
  removes content. In a spreadsheet the same menu has **Edit notifications**,
  a rule to be told of any changes by email right away or once a day, and
  **Comment notifications**. Leafen tells you by mail and by push, at most once
  an hour for right away.
- Along the editor's foot, as in the original, a presentation has its **Grid
  view** button under the slides down the side, and a workbook, while more than
  one cell is chosen, what they sum to at the end of its sheet tabs, which opens
  their average, least, most and counts. The engines' own status bars aren't
  shown: the zoom is the toolbar's, the counts and views are the menus'.
- A window the Excel or PowerPoint engine opens of its own, such as **Format
  Cells** (Cmd+1) or **Insert Function** (Shift+F3), shows the engine whole —
  its own title bar, ribbon and status bar in place of the menu bar and
  toolbar — until it closes, so all of the window is in view in a small browser
  window.
- Someone who may only view or comment on a file reads it with the menus the
  original gives a viewer: they download it in the editors' formats
  (**File › Download**), print it, and play a presentation's **Slideshow**.
  A presentation shows its filmstrip, one slide at a time — fitted to the
  window, or at a size **View › Zoom** picks — and the speaker notes under it (**View › Show filmstrip**, **Show speaker notes**, **Grid
  view**, and **Theme builder** to see its theme and layouts). In a spreadsheet, **Data › Sort sheet** sorts it on their screen
  alone, **Data › Named ranges** lists the workbook's names and goes to each,
  **Data › Column stats** sums up a column, and **Help › Function list** lists
  the editor's functions, each with its syntax and what it does. A document shows its pages at
  100% with the outline of its headings beside them (the arrow folds it), and
  **View** turns its print layout and non-printing characters on and off, as
  the person keeps them in the editor. A document shows its suggested changes
  marked, each person's in a colour of their own, and beside its pages a card
  for each suggestion and comment in the file — who made it, when, and what it
  suggests or says; **View › Comments** hides the cards, folds them to round
  buttons or shows them whole. **Tools › Review suggested edits** goes from one to the next and
  previews the document with all of them accepted or rejected, **Compare
  documents** makes a comparison of their own, as an editor does, and
  **Citations** and **Variables** show the document's sources and variables.
  None of it changes the file.
- One person edits a file at a time. Someone who opens it while another edits
  it reads it, sees who is editing, and can comment. A file left open in a
  browser that crashed, on a computer that went to sleep or off, or without a
  network is free for others again within a few minutes.
- What happens to the file elsewhere shows in its editor within moments. Put
  in the trash, it can't be edited from there: its owner can take it out of
  the trash and go on, and anyone else can make a copy to keep it. Renamed,
  the head shows the new name. If your access to it changes or it is deleted,
  the editor says so, and what you changed and hadn't saved goes into a copy
  in your My Drive.
- Changes save by themselves a couple of seconds after typing stops, in the
  file's own format. The head says **Saved to Drive** only once the drive has
  them. In Excel a cell still being typed in waits to be finished first, so
  the cells entered before it are kept on the device meanwhile: if the browser
  or the computer goes before they are saved, the file opened again on that
  device has them back. If it was saved elsewhere meanwhile, they go in a copy
  beside it instead, and a band under the head says so.
- A file can be read before its editor has come. What you press and type
  meanwhile isn't lost: it goes in once the file can be edited, each word
  where you had pressed before typing it. Where that place can't be found
  nothing is written, and the editor asks you to press where you want to write.
  It is kept on the device as you type, so a page closed, or the browser, the
  Leafen app or the computer ended, before the editor came, leaves it for the
  next time you open the file there, when it goes in first.
- A change that couldn't be saved stays in the editor, which says why under the
  head — storage that is full, with the way to see it, a file larger than the
  server takes, an admin's setting, a file being edited elsewhere — and goes on
  trying by itself, so it is saved once that is put right.
- What the drive hasn't taken yet when you close the page — on a slow
  connection, with the network or the server gone, or a save that was refused —
  is kept on the device too. It goes to the drive from another
  office page open in that browser, or the next one opened there, and before
  the file itself opens again, so it opens with it. Where it still can't go,
  the file opens with it, the head saying **Saving…**, and the editor goes on
  trying. If the file was
  saved elsewhere meanwhile, it goes in a copy beside it, and a band says so.
  It stays yours: another account signed in on the same browser is shown none of
  it, and it is saved once you sign in again. Signing out asks first, as it goes
  with your sign-in.
- Comments in the side panel stay outside the file, so they can be added while
  someone else is editing. Comments inside the file are the editor's own, on
  its review menu.
- **Share** opens the drive's share window for the file, so sharing works as
  [Drive: Sharing](drive.md#sharing) says: on a server that sends no mail, or
  that others can't open, the window says so and the person's row offers
  **Copy invitation link**. The arrow beside **Share** copies the link and
  says who can open the file now.
- Fonts: the Word and PowerPoint editors draw Calibri, Cambria, Arial, Times
  New Roman and Courier New in faces as wide, so lines break where they do in
  Office. Text in a font the computer doesn't have is drawn in a face of
  the kind the font's name says: Korean set in 바탕 or 명조 in Noto Serif KR
  and in 맑은 고딕 or 굴림 in Noto Sans KR; Japanese and Chinese in Mincho,
  Song or Ming in Noto Serif JP, SC or TC, which the server reads once from
  their maker — the font files alone — and keeps (a server that can't reach
  the internet draws them in the plain faces), and in Gothic or Hei in Noto
  Sans JP, SC or TC; Arabic in Naskh or sans, and Hebrew, Thai and
  Devanagari with serifs or without, as their fonts are. The other scripts
  of India and southeast Asia are drawn in their Noto faces. The file keeps
  its fonts' names.
- An administrator can add an outside editor the company runs (a WOPI editor
  such as Collabora Online) in the admin console; it shows under **Open with**.

### Keyboard shortcuts

Cmd+/ (Ctrl+/ on Windows and Linux), or **Help › Keyboard shortcuts**, opens
the shortcuts of the file's kind, with **Search** to find one. The keys of the
page around the file are the original's: Cmd+O opens a file, Cmd+P prints,
Cmd+F finds, Cmd+Shift+H finds and replaces, Cmd+Option+Shift+H opens the
version history, Option+/ searches the menus. The arrow at the toolbar's end
folds the file's head and its menus away, the toolbar left at the top, and
back; Ctrl+Shift+F does it on a Mac (elsewhere those keys are the engine's
Font). Inside the file the keys are
Word's, Excel's and PowerPoint's own, as their engines have them — Cmd+Shift+X
strikes text through, Cmd+Option+1 makes a heading in a document, Ctrl+` shows
a sheet's formulas — and the window lists them under the menu they belong to,
with **Navigation** and **Comments**. A Hangul file has the keys of its
editor, which its menus and this window list.

### Screen readers

The editors draw a file as a picture of its pages, which says nothing to a
screen reader. **Tools › Accessibility › Turn on screen reader support** has
the editor say where you are as you move: the paragraph the caret is in and
the letters it passes, the cell and what it shows, the slide and the text on
it, and what is selected. It is kept in the browser for each kind of file —
Word, Excel, PowerPoint and Hangul — and is off until you turn it on.

### Print a spreadsheet

Cmd+P (Ctrl+P), **File › Print** or the toolbar's printer in a spreadsheet
opens **Print settings**: the pages as they will be printed, and beside them
whether the sheet shown, the whole workbook or the cells selected are printed,
the paper and its orientation, the scale — fitted to the width, the height or
one page, or a percent of your own —, the margins, gridlines, the order of the
pages, how the sheet stands on the page, and the header and footer: page
numbers, the workbook's and the sheet's names, the date and the time, or words
of your own with **Edit custom fields**. **Set custom page breaks** shows the
sheet with a line where each page ends: drag one to where a page should end —
further than the paper reaches, the pages are printed smaller to fit —, take
yours away with its ×, and **Confirm breaks** puts them in the settings, where
a switch turns them off and on. Rows and columns frozen with **View ›
Freeze** can be repeated on every page. **Next** hands the pages to the
browser's print window and keeps the settings in the file, as Excel does, so
Excel prints it the same; **Cancel** leaves the file as it was. A document and
a presentation go to the browser's print window at once, and so does a Hangul
file, from **Print** and from **File › Download › PDF** alike: choose to save
it as a PDF there, its words kept as text.

Someone who may only view or comment on a file prints the same pages, a
spreadsheet through the same **Print settings**; what they choose there is for
that print alone, and the file stays as it is.

### Compare documents

**Tools › Compare documents** in a Word file compares it with another
document of the drive, chosen under **My Drive**. Leafen makes a third
document, named for both, that holds the other's differences from this one
as suggested changes by the person named in **Attribute differences to**, and
offers to open it. **Include comments from the selected document** brings the
other's comments along, each on the same words and by the person comparing.
The other's words are compared; its formatting and tables are not.

### Publish to the web

**File › Share › Publish to the web** puts a Word, Excel, PowerPoint or
Hangul file on the web: **Publish** gives its address, under **Link**, and
the code that embeds it in another site's page, under **Embed**. Anyone
with the address reads it without signing in; with **Restrict access to the
following** ticked, under **Published content and settings**, only your
organization's people do, signed in. **Automatically republish when changes
are made** has the page follow the file, and the page looks again every five
minutes; without it, the version published stays until you publish again.
**Stop publishing** takes the page down; publishing again keeps the same
address.

A presentation's page plays it a slide at a time, under the arrow keys or the
buttons below it. The window says how: **Auto-advance slides** sets how long
each stays, from every second to every minute, and the two boxes start the
slideshow as the page opens and start it again after the last slide. **Embed**
also offers the size, small, medium, large or your own. Copy the link after
choosing: it carries what you chose. A presentation always follows its file.

A spreadsheet is published whole, or only the sheets you tick under
**Published content and settings**. Its link shows all of them or one, as a web
page or as a file people download: comma- or tab-separated values, a PDF,
Excel or an OpenDocument spreadsheet (.ods). Values come from one sheet, the
first where you choose none. Readers get the values the page shows, in an Excel
or OpenDocument file they download too; the page says what the OpenDocument file
leaves out, such as charts. A cell whose
result the file doesn't keep, as in a file a program made, is worked out on the
page where its formula only reckons other cells the page shows; it is blank
otherwise, and the window says how many are. Save the file once in the editor
and they show.

What the page doesn't show isn't published: a spreadsheet's hidden sheets, rows
and columns, its formulas and notes; a presentation's hidden slides, speaker
notes, custom shows, what stands off a slide and the names and descriptions of
its pictures; a document's deleted and hidden words, what its fields are made
from and its variables; a Hangul document's memos, hidden comments, deleted
words, bookmarks and index marks, and the objects embedded in it; comments, and
who worked on the file. Nor is what a camera or a program wrote into a photo,
such as where and when it was taken and with what; its colours and which way up
it stands stay. A picture you cropped in the file is published as it shows,
without what you cut off, when it is a PNG or a JPEG picture of up to 24
megapixels; a JPEG one is written again, at its own quality or finer. Any other
cropped picture is published whole, cut-off parts included, and the window
says how many there are: an SVG, GIF or WebP picture, a Windows metafile, a
JPEG picture in printing colours (CMYK), a photo its camera marked as turned,
one repeated as tiles, a larger picture, a progressive JPEG picture (one that
loads in passes) of more than about 12 megapixels, and those past the first
fifty megapixels a file's cropped pictures have.
So is what a shape hides of a picture cropped to it. Crop those before you put
them in.

A Hangul document is published as .hwpx. One in the older .hwp form shows
nothing on the web, as the window says: download it under **File › Download ›
Hangul document (.hwpx)**, upload that and publish it.

A server put back from a copy of its data without the key its
secrets are encrypted with keeps every published address open, yet can't show
it again: the window then offers **Make a new link**, after which the earlier
one no longer opens. The page's **Report abuse** sends a report to the server's
administrators, who read it in the admin console's reports. A file in the trash isn't there, and neither is one the
organization's sharing settings no longer let out; where they keep files to
the organization, the window restricts access for you. The line is greyed
for those who can't share the file.

## Versions

Every save is in the drive's versions of the file, and the file as it was
before an editor first saved it is kept forever, so it can always be gone
back to. While you edit, half an
hour of automatic saves makes one version, and each save you press makes its
own. **Version history** lists them by day:

- **Restore this version** puts the file back to it; the versions after it
  stay in the list.
- **Name this version**, and show **All versions**, **Named versions** or
  **Versions with approvals**.
- **Make a copy** of a version as a new file.
- A version shows what changed against the one before it.

## Differences from Google Docs, Sheets and Slides

The office keeps Google's homes, menus and keys around its editors. Where it
works differently on purpose — files kept in their own formats, Hangul files,
one person editing a file at a time, smart chips as links — is in
[Differences from Google Workspace](differences-from-google-workspace.md).
