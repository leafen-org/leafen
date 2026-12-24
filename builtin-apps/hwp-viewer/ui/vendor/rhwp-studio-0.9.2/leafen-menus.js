// A script of rhwp-studio's page in the Hangul Documents app (the build puts
// it there as leafen-menus.js, after the bridge). The office draws its own menu
// bar and toolbar over the studio in place of the studio's own (office-web's
// menus/hangul.ts), which run the studio's commands through its automation
// surface (window.rhwpStudio.automation, which the host reaches by rhwp's
// editor protocol). What those menus need that a command doesn't give is done
// here, once the app asks ({ leafenStudio: "menus" }):
//
// - Where the person is, told to the app as it changes ({ leafenStudio:
//   "here" }): the text's and the paragraph's look and style as the studio's
//   toolbox reads them, the document's styles, which commands may run now (as
//   the studio's menus ask as they open) and which of its view toggles are on
//   (its menus' lines, marked active).
// - Commands of the office's own, registered as the surface lets a host
//   (ext:leafen-…), for what the studio's toolbox does without a command — a
//   font, a size, a colour or a highlight for the text; a paragraph's spacing
//   and keeping; the text taken back to its style's look, or a style made to
//   look as it; a table of a size picked; the pages turned; the case of the
//   letters chosen; a line across the page —, each by the studio's own way of
//   doing it, so that it is undone as the studio undoes the rest.
// - What a screen reader is told of where the person is, while the app has
//   that on ({ leafenStudio: "reads", on }): the paragraph the caret is in,
//   where in it, and what is chosen ({ leafenStudio: "read" }), as it changes
//   and never while a letter is being put together.
// - The clipboard: a press in the app's menu doesn't open it to this frame, so
//   the app reads and writes it, and the studio copies, cuts and pastes as it
//   does for its keys, on a clipboard event made here ({ leafenStudio: "copy",
//   "cut" or "paste" }).
// - A picture the app picked ({ leafenStudio: "picture" }), or one pasted, put in
//   the text where the caret is: the studio's own Insert › Picture waits for a
//   press on the page and lays the picture over the words there, and its paste lays
//   it at the page's corner. In a header or a note, which take none in their text,
//   the studio's own way puts it in, taking it in place of the file chooser such a
//   frame can't open without a press of its own.
// - The rulers, which the studio has no command to hide ({ leafenStudio: "ruler" }).
// - The keys of the menus' lines the page answers itself — the menus' search
//   (Alt+/), its shortcuts, Print… —, which the app names as it asks: pressed in
//   the document, they go to the app ({ leafenStudio: "key" }), not the studio.
(() => {
  if (window.parent === window) return;
  const typingField = () => document.querySelector('[aria-label="문서 편집 입력"]');
  let services = null, told = "", timer = 0, picture = null, keys = [];
  const hand = (data) => {
    try { window.parent.postMessage(data, "*"); } catch { /* the app asks again */ }
  };
  const here = () => {
    const automation = window.rhwpStudio.automation;
    const input = services.getInputHandler();
    const enabled = Object.fromEntries(automation.listCommands().map(({ id, enabled: on }) => [id, on]));
    const on = Object.fromEntries([...document.querySelectorAll("#menu-bar [data-cmd].active")].map((item) => [item.dataset.cmd, true]));
    const { zoom, showControlCodes, showParagraphMarks, inTable, hasSelection, inPictureObjectSelection: picture } = automation.getContext();
    let char = {}, para = {}, styles = [], style = -1;
    try {
      const { fontFamily, fontSize, bold, italic, underline, strikethrough, superscript, subscript, textColor, shadeColor } = input?.getCharProperties() ?? {};
      char = { fontFamily, fontSize, bold, italic, underline, strikethrough, superscript, subscript, textColor, shadeColor };
      const { alignment, lineSpacing, lineSpacingType, headType, spacingBefore, spacingAfter, keepWithNext, keepLines, widowOrphan, pageBreakBefore } = input?.getParaProperties() ?? {};
      para = { alignment, lineSpacing, lineSpacingType, headType, spacingBefore, spacingAfter, keepWithNext, keepLines, widowOrphan, pageBreakBefore };
      styles = services.wasm.getStyleList().map(({ id, name, englishName }) => ({ id, name, englishName }));
      style = input?.getCurrentStyleId() ?? -1;
    } catch { /* no document yet */ }
    const ruler = !document.documentElement.classList.contains("leafen-no-ruler");
    // In a header, a footer or a note, or over several cells chosen whole: no letters are told apart there.
    const apart = Boolean(input?.isInSeparateCaretSpace?.() || input?.cursor?.isInCellSelectionMode?.());
    // There, in a table's cell and in a text box, the studio puts no line.
    const boxed = apart || input?.getCursorPosition()?.parentParaIndex !== undefined;
    return { char, para, style, styles, enabled, on, ruler, zoom, showControlCodes, showParagraphMarks, inTable, hasSelection, picture, boxed, apart };
  };
  // The cells a place in a table or a text box is in, from the outermost.
  const cellPathOf = (at) => (at.cellPath?.length ? at.cellPath : [{ controlIndex: at.controlIndex, cellIndex: at.cellIndex ?? 0, cellParaIndex: at.cellParaIndex ?? 0 }]);
  // How many letters stand before a place: the studio's caret counts a picture, an equation and a note's mark as one too, its engine's text none.
  const lettersAt = (wasm, at) => (!at.charOffset ? 0
    : at.parentParaIndex === undefined ? wasm.logicalToTextOffset(at.sectionIndex, at.paragraphIndex, at.charOffset)
      : [...wasm.getTextInCellByPath(at.sectionIndex, at.parentParaIndex, JSON.stringify(cellPathOf(at)), 0, at.charOffset, true)].length);
  // A paragraph of the body, of a cell or of a text box, by a place in it: its length, its words, and a letter put in or taken out.
  const paragraphAt = (wasm, at, index) => {
    const { sectionIndex: section, parentParaIndex: parent } = at;
    if (parent === undefined) {
      return {
        length: () => wasm.getParagraphLength(section, index), text: (from, count) => wasm.getTextRange(section, index, from, count),
        insert: (to, words) => wasm.insertText(section, index, to, words), remove: (from, count) => wasm.deleteText(section, index, from, count),
      };
    }
    const path = cellPathOf(at);
    const named = JSON.stringify(path.map(({ controlIndex, cellIndex, cellParaIndex }, n) => ({ controlIndex, cellIndex, cellParaIndex: n === path.length - 1 ? index : cellParaIndex })));
    return {
      length: () => wasm.getCellParagraphLengthByPath(section, parent, named), text: (from, count) => wasm.getTextInCellByPath(section, parent, named, from, count),
      insert: (to, words) => wasm.insertTextInCellByPath(section, parent, named, to, words), remove: (from, count) => wasm.deleteTextInCellByPath(section, parent, named, from, count),
    };
  };
  const indexOf = (at) => (at.parentParaIndex === undefined ? at.paragraphIndex : at.cellPath?.length ? at.cellPath[at.cellPath.length - 1].cellParaIndex : at.cellParaIndex ?? 0);
  const holderOf = (at) => JSON.stringify([at.sectionIndex, at.parentParaIndex ?? null, at.controlIndex ?? null, at.cellIndex ?? null, at.cellPath?.slice(0, -1) ?? null]);
  // The paragraphs chosen, each with where what is chosen in it starts and ends; none where it is in more than one cell, or in a header or a note.
  const chosenIn = (wasm, input) => {
    const chosen = input?.isInSeparateCaretSpace?.() ? null : input?.getSelection();
    if (!chosen || holderOf(chosen.start) !== holderOf(chosen.end)) return [];
    const [first, last] = [indexOf(chosen.start), indexOf(chosen.end)];
    return Array.from({ length: last - first + 1 }, (_, n) => {
      const paragraph = paragraphAt(wasm, chosen.start, first + n);
      const length = paragraph.length();
      return { paragraph, at: chosen.start, index: first + n,
        from: n === 0 ? lettersAt(wasm, chosen.start) : 0, to: first + n === last ? lettersAt(wasm, chosen.end) : length };
    });
  };
  // What stands between the letters of a paragraph of the body, where a letter put in may land on the wrong side of it: a control (a
  // note's mark, an object), a field's ends — a link keeps out what is put in at its ends, a memo or a click-here field takes it in —,
  // and a change of looks, where what is put in takes the look before it. Null in a cell or a text box, whose controls the studio
  // doesn't tell: there each letter is put in after the one it stands for, which then goes, as at a control or a change of looks.
  const marksIn = (wasm, { at, index, paragraph }, fields) => {
    if (at.parentParaIndex !== undefined) return null;
    const section = at.sectionIndex, length = paragraph.length(), controls = wasm.getControlTextPositions(section, index);
    const looks = wasm.getCharShapeRuns(section, index, 0, length).map(({ startOffset }) => startOffset).filter((start) => start > 0);
    const own = fields.filter(({ cellField, location }) => !cellField && location?.sectionIndex === section && location?.paraIndex === index)
      .map(({ fieldType, startCharIdx: start, endCharIdx: end }) => ({ link: fieldType === "hyperlink", inside: fieldType === "memo" || fieldType === "clickhere", start, end }));
    const cuts = new Set([0, length, ...controls, ...looks, ...own.flatMap(({ start, end }) => [start, end])]);
    return {
      cut: (place) => cuts.has(place),
      // A letter put in here stands right after the one before it, in what that is in.
      after: (place) => own.every(({ link, inside, start, end }) => (start !== place || link) && (end !== place || start === place || link === false && inside)),
      // A letter put in here stands right before the one after it.
      before: (place) => !looks.includes(place) && controls.filter((one) => one === place).length === own.filter(({ start }) => start === place).length
        && own.every(({ link, inside, start, end }) => (start !== place || (end > place && inside)) && (end !== place || start === place || link)),
    };
  };
  // A letter with no side to be put in beside — a link of one letter, or one between a link's end and a memo's or a note's mark —
  // is changed with the links at it taken off and put back as they were: their places in letters (not the paragraph's, which
  // a link's own marks take room in) hold, and the letter, and what it is in, is then put in beside it as anywhere else.
  const relinked = (wasm, line, first, put) => {
    const target = { section: line.at.sectionIndex, para: line.index, cellPath: [] };
    const letter = wasm.logicalToTextOffset(target.section, target.para, first);
    const links = wasm.getHyperlinkContext(target).links.filter(({ start, end }) => start <= letter + 1 && end >= letter);
    if (!links.length) return;
    links.forEach(({ fieldId }) => wasm.removeHyperlink(target, fieldId, false));
    const at = wasm.textToLogicalOffset(target.section, target.para, letter);
    const marks = marksIn(wasm, line, wasm.getFieldList());
    if (!marks.cut(at + 1) || marks.after(at + 1)) {
      line.paragraph.insert(at + 1, put);
      line.paragraph.remove(at, 1);
    } else if (!marks.cut(at) || marks.before(at)) {
      line.paragraph.insert(at, put);
      line.paragraph.remove(at + 1, 1);
    }
    links.forEach(({ start, end, uri }) => wasm.insertHyperlink(target, start, end, uri));
  };
  // How wide a section's text is, a column of it where it has more.
  const columnOf = (wasm, section) => {
    const page = wasm.getPageDef(section);
    const { columnCount = 1, spacing = 0 } = wasm.getColumnDef?.(section) ?? {};
    const room = (page.landscape ? page.height : page.width) - page.marginLeft - page.marginRight - (page.marginGutter ?? 0);
    return Math.floor((room - spacing * (columnCount - 1)) / Math.max(1, columnCount));
  };
  // How wide and tall a picture put in the text there may be: its column, or its table's cell or text box, and the page's text.
  const roomAt = (wasm, { sectionIndex: section, parentParaIndex: parent, isTextBox }, path) => {
    const page = wasm.getPageDef(section);
    let width = columnOf(wasm, section);
    if (path && !isTextBox) {
      const cell = wasm.getCellPropertiesByPath(section, parent, JSON.stringify(path), path[path.length - 1].cellIndex);
      width = Math.min(width, cell.width - cell.paddingLeft - cell.paddingRight);
    } else if (path?.length === 1) {
      const box = wasm.getShapeProperties(section, parent, path[0].controlIndex);
      width = Math.min(width, box.width - (box.tbMarginLeft ?? 0) - (box.tbMarginRight ?? 0));
    }
    return { width, height: (page.landscape ? page.width : page.height) - page.marginTop - page.marginBottom };
  };
  // Puts a picture in the text where the caret is, in place of what is chosen, as large as it is or as its place lets it,
  // as the studio puts in one dropped on the page; whether it could.
  const putPicture = async (file) => {
    const input = services?.getInputHandler();
    if (!input || input.isInSeparateCaretSpace?.()) return false;
    const picture = await createImageBitmap(file);
    const { width, height } = picture;
    picture.close();
    const bytes = new Uint8Array(await file.arrayBuffer());
    const kind = file.type.split("/")[1].replace("jpeg", "jpg");
    const said = `그림입니다.\r\n원본 그림의 이름: ${file.name}\r\n원본 그림의 크기: 가로 ${width}pixel, 세로 ${height}pixel`;
    input.executeOperation({
      kind: "snapshot",
      operationType: "insertPicture",
      operation: (wasm) => {
        if (input.getSelection()) input.deleteSelection({ deferRecord: true });
        const at = input.getCursorPosition();
        const { sectionIndex: section, parentParaIndex: parent, charOffset } = at;
        const path = parent === undefined ? null : cellPathOf(at);
        const room = roomAt(wasm, at, path);
        const scale = Math.min(1, room.width / (width * 75), room.height / (height * 75));
        const size = [width, height].map((side) => Math.max(1, Math.round(side * 75 * scale)));
        const made = wasm[path && !at.isTextBox ? "insertPictureInCell" : "insertPicture"](section, parent ?? at.paragraphIndex, lettersAt(wasm, at),
          path ? JSON.stringify(path) : "", bytes, ...size, width, height, kind, said);
        if (!made?.ok) throw new Error("the picture was not put in");
        if (path) wasm.setCellPicturePropertiesByPath(section, parent, path, made.controlIdx, { treatAsChar: true });
        else wasm.setPictureProperties(section, made.paraIdx, made.controlIdx, { treatAsChar: true });
        return { ...at, ...(path ? {} : { paragraphIndex: made.paraIdx }), charOffset: made.logicalOffset ?? charOffset + 1 };
      },
    });
    return true;
  };
  // At most this much of a paragraph or of what is chosen is told a screen reader, which is said no more at once.
  const readMost = 2_000;
  let reads = false, read = "", composing = false;
  const reading = () => {
    const input = services?.getInputHandler();
    const at = input?.isInSeparateCaretSpace?.() ? null : input?.getCursorPosition();
    if (!at) return null;
    const paragraph = paragraphAt(services.wasm, at, indexOf(at));
    const selected = input.getSelection() ? chosenIn(services.wasm, input).map(({ paragraph: one, from, to }) => one.text(from, to - from)).join("\n") : "";
    return { at: `${holderOf(at)} ${indexOf(at)}`, text: paragraph.text(0, Math.min(readMost, paragraph.length())), caret: lettersAt(services.wasm, at), selected: selected.slice(0, readMost) };
  };
  const tellRead = () => {
    if (!reads || composing) return;
    let now = null;
    try { now = JSON.stringify(reading()); } catch { /* not a place with words */ }
    if (now && now !== read) hand({ leafenStudio: "read", read: JSON.parse((read = now)) });
  };
  const tell = () => {
    const now = JSON.stringify(here());
    if (now !== told) hand({ leafenStudio: "here", here: JSON.parse((told = now)) });
    tellRead();
  };
  // Told once a burst of changes — typing, a caret moving — is over.
  const soon = () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(tell, 60);
  };
  const own = (automation, id, execute) => {
    try { automation.registerCommand({ id, label: id, execute }); } catch { /* registered already */ }
  };
  // What sets a paragraph's spacing and keeping, as the studio's paragraph shape window does.
  const paragraphs = ["spacingBefore", "spacingAfter", "keepWithNext", "keepLines", "widowOrphan", "pageBreakBefore"];
  // What of a style's look clearing takes the text back to, as its character shape window sets them.
  const looks = ["fontSize", "bold", "italic", "underline", "strikethrough", "superscript", "subscript", "textColor", "shadeColor", "emboss", "engrave", "outlineType", "shadowType"];
  const start = () => {
    const automation = window.rhwpStudio?.automation;
    if (services || !automation?.getContext().hasDocument) return Boolean(services);
    own(automation, "ext:leafen-here", (given) => void (services = given));
    // As the studio's toolbox sets the text's font, size and colour.
    own(automation, "ext:leafen-char", (given, { font, size, color } = {}) => {
      const props = {};
      if (font) props.fontId = given.wasm.findOrCreateFontId(String(font));
      if (typeof size === "number") props.fontSize = Math.round(size * 100);
      if (color !== undefined) props.textColor = color ?? "#000000";
      if (!(props.fontId < 0)) given.eventBus.emit("format-char", props);
    });
    // As its highlighter: white takes the highlight away.
    own(automation, "ext:leafen-highlight", (given, { color } = {}) => given.eventBus.emit("highlight-pick", color ?? "#ffffff"));
    own(automation, "ext:leafen-para", (given, params = {}) => {
      const input = given.getInputHandler();
      const props = Object.fromEntries(paragraphs.filter((name) => name in params).map((name) => [name, params[name]]));
      const chosen = input?.getSelection();
      if (chosen) input.applyParaPropsToRange(chosen.start, chosen.end, props);
      else input?.applyParaPropsAtCursor(props);
    });
    own(automation, "ext:leafen-clear", (given) => {
      const input = given.getInputHandler();
      const chosen = input?.getSelection();
      if (!chosen) return;
      const style = given.wasm.getStyleDetail(input.getCurrentStyleId()).charProps;
      const props = Object.fromEntries(looks.map((name) => [name, style[name]]));
      props.fontId = given.wasm.findOrCreateFontId(style.fontFamily);
      input.applyCharPropsToRange(chosen.start, chosen.end, props);
    });
    // A table of the size picked where the caret is, as the studio's Make Table window makes one; in a table, that window.
    own(automation, "ext:leafen-table", (given, { rows, cols } = {}) => {
      const input = given.getInputHandler();
      const at = input?.getCursorPosition();
      if (!at || at.isTextBox) return;
      if (at.parentParaIndex !== undefined) return void automation.execute("table:create", {}, { allowDialog: true });
      input.executeOperation({
        kind: "snapshot",
        operationType: "createTable",
        operation: (wasm) => {
          const made = wasm.createTable(at.sectionIndex, at.paragraphIndex, at.charOffset, Number(rows), Number(cols));
          if (!made.ok) return at;
          const cell = { controlIndex: made.controlIdx, cellIndex: 0, cellParaIndex: 0 };
          return { sectionIndex: at.sectionIndex, paragraphIndex: 0, charOffset: 0, parentParaIndex: made.paraIdx, ...cell, cellPath: [cell] };
        },
      });
    });
    // The case of the letters chosen, or with none of the word the caret is in or after, which it is then at the end of. Letters are
    // put in beside those they stand for, which then go, so that a note's mark, a link's or a memo's ends and where the looks change
    // stay where they are (marksIn), which a word replaced whole carries along with it; many at once where nothing stands between them,
    // a long paragraph taking minutes letter by letter, the studio laying the paragraph out again for each.
    own(automation, "ext:leafen-case", (given, { mode } = {}) => {
      const input = given.getInputHandler();
      if (!input || input.isInSeparateCaretSpace?.() || input.cursor?.isInCellSelectionMode?.()) return;
      const at = input.getCursorPosition();
      const inWord = (letter) => /[\p{L}\p{N}'’]/u.test(letter ?? "");
      const wordAt = () => {
        const paragraph = paragraphAt(given.wasm, at, indexOf(at));
        const words = paragraph.text(0, paragraph.length());
        const caret = lettersAt(given.wasm, at);
        let [from, to] = [caret, caret];
        while (from > 0 && inWord(words[from - 1])) from--;
        while (to < words.length && inWord(words[to])) to++;
        return from < to ? [{ paragraph, at, index: indexOf(at), from, to }] : [];
      };
      const chosen = Boolean(input.getSelection());
      const lines = chosen ? chosenIn(given.wasm, input) : wordAt();
      if (!lines.length) return;
      const cased = (words, n, before) => {
        const now = mode === "upper" || (mode === "title" && !inWord(words[n - 1] ?? before)) ? words[n].toUpperCase() : words[n].toLowerCase();
        return now.length === words[n].length ? now : words[n];
      };
      input.executeOperation({
        kind: "snapshot",
        operationType: "changeCase",
        operation: (wasm) => {
          const fields = lines.some((line) => line.at.parentParaIndex === undefined) ? wasm.getFieldList() : [];
          const change = () => lines.forEach((line) => {
            const { paragraph, from, to } = line;
            const words = paragraph.text(from, to - from);
            const before = from > 0 ? paragraph.text(from - 1, 1) : "";
            const now = Array.from({ length: words.length }, (_, n) => cased(words, n, before)).join("");
            const marks = marksIn(wasm, line, fields);
            // From the end, each stretch of letters with nothing between them, from the first changed to the last: what it becomes
            // put in where it lands beside them, then they go. Two or more go in between their first and second, where nothing stands.
            for (let last = to; last > from;) {
              if (now[last - 1 - from] === words[last - 1 - from]) {
                last--;
                continue;
              }
              let first = last - 1;
              while (marks && first > from && !marks.cut(first)) first--;
              while (now[first - from] === words[first - from]) first++;
              const put = now.slice(first - from, last - from);
              if (put.length > 1) {
                paragraph.insert(first + 1, put);
                paragraph.remove(first, 1);
                paragraph.remove(first + put.length, put.length - 1);
              } else if (!marks || !marks.cut(last) || marks.after(last)) {
                paragraph.insert(last, put);
                paragraph.remove(first, 1);
              } else if (!marks.cut(first) || marks.before(first)) {
                paragraph.insert(first, put);
                paragraph.remove(first + 1, 1);
              } else relinked(wasm, line, first, put);
              last = first;
            }
          });
          // Laid out once, at the end, as the studio does a change of many steps.
          if (wasm.runInBatch) wasm.runInBatch(change);
          else change();
          return chosen ? input.getCursorPosition() : { ...at, charOffset: at.charOffset + lines[0].to - lettersAt(wasm, at) };
        },
      });
    });
    // A line across the page where the caret is, in a paragraph of its own, what was after the caret in the next with the caret before it.
    own(automation, "ext:leafen-line", (given) => {
      const input = given.getInputHandler();
      const at = input?.isInSeparateCaretSpace?.() ? null : input?.getCursorPosition();
      if (!at || at.parentParaIndex !== undefined) return;
      input.executeOperation({
        kind: "snapshot",
        operationType: "insertLine",
        operation: (wasm) => {
          const { sectionIndex: section, charOffset } = at;
          let line = at.paragraphIndex;
          if (charOffset > 0) wasm.splitParagraph(section, line++, charOffset);
          wasm.splitParagraph(section, line, 0);
          const made = wasm.createShapeControl({ sectionIdx: section, paraIdx: line, charOffset: 0, width: columnOf(wasm, section), height: 0, horzOffset: 0, vertOffset: 0, shapeType: "line", treatAsChar: true });
          if (!made?.ok) throw new Error("the line was not made");
          // The line: grey (#888888, the studio's colours blue-green-red), a pixel at 100% (75 of 7200 to the inch).
          wasm.setShapeProperties(section, made.paraIdx ?? line, made.controlIdx ?? 0, { borderColor: 0x888888, borderWidth: 75 });
          return { sectionIndex: section, paragraphIndex: line + 1, charOffset: 0 };
        },
      });
    });
    // The whole document's pages one way or the other, as the studio's Page Setup window turns a section's.
    own(automation, "ext:leafen-orientation", (given, { landscape } = {}) => {
      const input = given.getInputHandler();
      input?.executeOperation({
        kind: "snapshot",
        operationType: "pageSetup",
        operation: (wasm) => {
          for (let section = 0; section < wasm.getSectionCount(); section++) {
            const page = wasm.getPageDef(section);
            if (page.landscape !== Boolean(landscape)) wasm.setPageDef(section, { ...page, landscape: Boolean(landscape) });
          }
          return input.getCursorPosition();
        },
      });
    });
    // A style made to look as the text where the caret is, as the studio's Style window changes one.
    own(automation, "ext:leafen-style-update", (given, { styleId } = {}) => {
      const input = given.getInputHandler();
      if (!input || typeof styleId !== "number") return;
      const char = input.getCharProperties();
      const para = input.getParaProperties("spacing");
      const charMods = Object.fromEntries(looks.filter((name) => name in char).map((name) => [name, char[name]]));
      charMods.fontId = given.wasm.findOrCreateFontId(char.fontFamily);
      const paraMods = { alignment: para.alignment, lineSpacing: para.lineSpacing, lineSpacingType: para.lineSpacingType, spacingBefore: para.spacingBeforeRaw, spacingAfter: para.spacingAfterRaw };
      input.executeOperation({
        kind: "snapshot",
        operationType: "updateStyle",
        operation: (wasm) => (wasm.updateStyleShapes(styleId, JSON.stringify(charMods), JSON.stringify(paraMods)) ? input.getPosition() : null),
      });
    });
    automation.execute("ext:leafen-here");
    for (const name of ["cursor-format-changed", "cursor-para-changed", "cursor-style-changed", "cursor-rect-updated", "command-state-changed",
      "document-changed", "picture-object-selection-changed", "table-object-selection-changed", "document-view-changed"]) services?.eventBus.on(name, soon);
    return Boolean(services);
  };
  const clipboard = (kind, data = new DataTransfer()) => {
    typingField()?.dispatchEvent(new ClipboardEvent(kind, { clipboardData: data, bubbles: true, cancelable: true }));
    return data;
  };
  const rulers = (shown) => {
    if (!document.getElementById("leafen-rulers")) {
      const style = Object.assign(document.createElement("style"), { id: "leafen-rulers" });
      style.textContent = ".leafen-no-ruler #editor-area { grid-template-columns: 0 minmax(0, 1fr) auto auto; grid-template-rows: 0 minmax(0, 1fr); }"
        + " .leafen-no-ruler #ruler-corner, .leafen-no-ruler #h-ruler, .leafen-no-ruler #v-ruler { display: none; }";
      document.head.append(style);
    }
    document.documentElement.classList.toggle("leafen-no-ruler", !shown);
  };
  // The studio's Insert › Picture asks a file chooser for one: the one the app picked, while it waits.
  const choose = HTMLInputElement.prototype.click;
  HTMLInputElement.prototype.click = function click() {
    if (this.type !== "file" || !picture) return choose.call(this);
    const files = new DataTransfer();
    files.items.add(picture);
    picture = null;
    this.files = files.files;
    this.dispatchEvent(new Event("change"));
  };
  // Whether a press is these keys ("Mod+Alt+/"), by where the key is, as the app's menus tell keys (office-web menus/keys.ts).
  const mac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);
  const pressed = (wanted, event) => {
    const parts = wanted.split("+").map((part) => part || "+");
    const key = parts.pop();
    const mod = parts.includes("Mod");
    if (event.altKey !== parts.includes("Alt") || event.shiftKey !== parts.includes("Shift")) return false;
    if (event.metaKey !== (mac && mod) || event.ctrlKey !== ((!mac && mod) || parts.includes("Ctrl"))) return false;
    const code = /^[A-Z]$/u.test(key) ? `Key${key}` : /^\d$/u.test(key) ? `Digit${key}` : { "/": "Slash", "\\": "Backslash", "=": "Equal", "-": "Minus" }[key];
    return code ? event.code === code : event.key === key;
  };
  window.addEventListener("keydown", (event) => {
    const wanted = !event.isComposing && keys.find((one) => pressed(one, event));
    if (!wanted) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    hand({ leafenStudio: "key", keys: wanted });
  }, true);
  for (const kind of ["compositionstart", "compositionend"]) window.addEventListener(kind, () => {
    composing = kind === "compositionstart";
    if (reads && !composing) soon();
  }, true);
  // A picture pasted without words, by the keys or the app's menu, goes in as one picked does; the studio's own copies are its own to put in.
  window.addEventListener("paste", (event) => {
    const file = [...(event.clipboardData?.files ?? [])].find(({ type }) => type.startsWith("image/"));
    const input = services?.getInputHandler();
    if (!file || !input || event.target !== typingField() || input.isInSeparateCaretSpace?.() || input.isFormMode?.()) return;
    if (event.clipboardData.getData("text/plain") || event.clipboardData.getData("text/html").includes("rhwp")) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    void putPicture(file).catch(() => false).then(soon);
  }, true);
  const asked = ["menus", "copy", "cut", "paste", "picture", "ruler", "reads"];
  window.addEventListener("message", (event) => {
    const data = event.data ?? {};
    if (event.source !== window.parent || !asked.includes(data.leafenStudio)) return;
    event.stopImmediatePropagation();
    if (data.leafenStudio === "menus") {
      told = "";
      keys = Array.isArray(data.keys) ? data.keys.map(String) : keys;
      return void (start() ? tell() : hand({ leafenStudio: "here", here: null }));
    }
    if (data.leafenStudio === "picture") {
      const file = new File([data.bytes], String(data.name ?? "picture"), { type: String(data.mime ?? "") });
      void putPicture(file).catch(() => false).then((put) => {
        if (put) return soon();
        // Run here, after the picture: the app's command would come on another channel, maybe before it.
        picture = file;
        window.rhwpStudio?.automation?.execute("insert:image");
        picture = null;
      });
    }
    else if (data.leafenStudio === "ruler") rulers(Boolean(data.shown));
    else if (data.leafenStudio === "reads") (reads = Boolean(data.on)), (read = "");
    else if (data.leafenStudio === "paste") {
      const put = new DataTransfer();
      if (data.html) put.setData("text/html", String(data.html));
      put.setData("text/plain", String(data.text ?? ""));
      // A picture the app read, which the studio puts in at the caret as its keys' paste does.
      for (const file of Array.isArray(data.files) ? data.files : []) if (file instanceof File) put.items.add(file);
      clipboard("paste", put);
    } else {
      const got = clipboard(data.leafenStudio);
      hand({ leafenStudio: "copied", id: data.id, text: got.getData("text/plain"), html: got.getData("text/html") });
    }
    if (services) soon();
  }, true);
})();
