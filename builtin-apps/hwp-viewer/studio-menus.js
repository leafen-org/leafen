// A script of rhwp-studio's page in the Hangul Documents app (the build puts
// it there as leafen-menus.js, after the bridge). The office draws Google
// Docs' menu bar and toolbar over the studio in place of the studio's own
// (office-web's menus/hangul.ts), which run the studio's commands through its
// automation surface (window.rhwpStudio.automation, which the host reaches by
// rhwp's editor protocol). What those menus need that a command doesn't give
// is done here, once the app asks ({ leafenStudio: "menus" }):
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
//   look as it; a table of a size picked; the pages turned —, each by the
//   studio's own way of doing it, so that it is undone as the studio undoes
//   the rest.
// - The clipboard: a press in the app's menu doesn't open it to this frame, so
//   the app reads and writes it, and the studio copies, cuts and pastes as it
//   does for its keys, on a clipboard event made here ({ leafenStudio: "copy",
//   "cut" or "paste" }).
// - A picture the app picked ({ leafenStudio: "picture" }), put in by the
//   studio's own Insert › Picture, which takes it in place of the file chooser
//   such a frame can't open without a press of its own.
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
    return { char, para, style, styles, enabled, on, ruler, zoom, showControlCodes, showParagraphMarks, inTable, hasSelection, picture };
  };
  const tell = () => {
    const now = JSON.stringify(here());
    if (now !== told) hand({ leafenStudio: "here", here: JSON.parse((told = now)) });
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
  const asked = ["menus", "copy", "cut", "paste", "picture", "ruler"];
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
      // Run here, after the picture: the app's command would come on another channel, maybe before it.
      picture = new File([data.bytes], String(data.name ?? "picture"), { type: String(data.mime ?? "") });
      window.rhwpStudio?.automation?.execute("insert:image");
      picture = null;
    }
    else if (data.leafenStudio === "ruler") rulers(Boolean(data.shown));
    else if (data.leafenStudio === "paste") {
      const put = new DataTransfer();
      if (data.html) put.setData("text/html", String(data.html));
      put.setData("text/plain", String(data.text ?? ""));
      clipboard("paste", put);
    } else {
      const got = clipboard(data.leafenStudio);
      hand({ leafenStudio: "copied", id: data.id, text: got.getData("text/plain"), html: got.getData("text/html") });
    }
    if (services) soon();
  }, true);
})();
