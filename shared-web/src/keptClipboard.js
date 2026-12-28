// The clipboard of a page whose file is kept in it: one its person edits here and may not take out, as an organization's
// rule or its owner has it. What is copied or cut there — by the menus, the keys, an editor's engine by itself, or the
// browser in a box of words — stays in the page, and the computer's clipboard has a mark in its place, which pastes as
// nothing anywhere else. Pasted on the page, the mark is what was copied; once something else is copied anywhere, that
// is what is pasted, there too. Nor are words or pictures dragged out of it.
//
// It stands where every copy and paste passes, between the page and the browser, so that whatever copies (copyParts.ts,
// copyText.ts, an engine's web build) does as it does with any other file, and one that isn't kept is not touched.
//
// A plain script that leaves its one name on globalThis, not a module: a frame an editor runs in, whose own scripts hear
// the keys from the first, has it before them. Such a frame and the page about it tell each other what they keep.
(() => {
  const mark = "data-leafen-kept";
  const ways = globalThis.Clipboard?.prototype;
  const { write, writeText, read } = ways ?? {};
  const { setData } = DataTransfer.prototype;

  let on = false;
  /** What was copied last: the mark's name, and each part by its type, a text or a picture's bytes. */
  let kept = null;
  /** An address the person takes to give to others, which isn't of the file's content. */
  let address = null;

  const markIn = (html) => new RegExp(`${mark}="([\\w-]+)"`, "u").exec(html ?? "")?.[1];
  /** Keeps the parts, and answers what stands on the computer's clipboard for them. */
  const keep = (parts) => {
    kept = { id: `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`, parts };
    way.told?.(kept);
    return `<span ${mark}="${kept.id}"></span>`;
  };
  const html = (words) => new Blob([words], { type: "text/html" });

  const partsOf = async (items) => {
    const parts = items.flatMap((item) => item.types.map(async (type) => {
      const made = await item.getType(type);
      return [type, type.startsWith("text/") ? await made.text() : made];
    }));
    return Object.fromEntries(await Promise.all(parts));
  };
  const inPage = {
    write(items) {
      // The mark goes there only once what is copied is made: a copy of nothing leaves the clipboard as it is.
      return write.call(this, [new ClipboardItem({ "text/html": partsOf(items).then((parts) => html(keep(parts))) })]);
    },
    writeText(text) {
      return text === address ? writeText.call(this, text) : write.call(this, [new ClipboardItem({ "text/html": html(keep({ "text/plain": text })) })]);
    },
    async read() {
      const items = await read.call(this);
      for (const item of items) {
        if (!kept || !item.types.includes("text/html") || markIn(await (await item.getType("text/html")).text()) !== kept.id) continue;
        const parts = Object.entries(kept.parts).map(([type, part]) => [type, typeof part === "string" ? new Blob([part], { type }) : part]);
        return [new ClipboardItem(Object.fromEntries(parts))];
      }
      return items;
    },
  };

  /** The words chosen in a box, or on the page: what the browser copies where nothing else answers a copy. */
  const chosen = () => {
    const box = document.activeElement;
    if (box instanceof HTMLTextAreaElement || (box instanceof HTMLInputElement && box.type !== "password" && box.selectionStart !== null)) {
      return box.value.slice(box.selectionStart, box.selectionEnd);
    }
    return box instanceof HTMLInputElement ? "" : String(document.getSelection() ?? "");
  };
  const inBox = () => document.activeElement?.matches("input, textarea") || document.activeElement?.isContentEditable;

  // What is put on a copy's event is kept, heard before whatever puts it there.
  const copying = (event) => {
    const data = event.clipboardData;
    // One the page makes itself takes nothing to the clipboard.
    if (!on || !event.isTrusted || !data) return;
    const parts = {};
    Object.defineProperty(data, "setData", {
      configurable: true,
      value: (type, words) => {
        parts[/^text$/iu.test(type) ? "text/plain" : type] = String(words);
        setData.call(data, "text/html", keep(parts));
      },
    });
    Object.defineProperty(event, "clipboardData", { configurable: true, value: data });
    // One stopped on its way — the editors stop those of the page's own boxes, or their engine would take them — never
    // comes to the window's end, where the others are looked at, and the browser would copy it out: it is as it is stopped.
    for (const stop of ["stopPropagation", "stopImmediatePropagation"]) {
      const stops = event[stop];
      Object.defineProperty(event, stop, { configurable: true, value: () => (stops.call(event), copied(event)) });
    }
  };
  // What nothing answered is the browser's own copy, of the words chosen.
  const copied = (event) => {
    if (!on || !event.isTrusted || event.defaultPrevented || !event.clipboardData) return;
    const words = event.type === "cut" && !inBox() ? "" : chosen();
    if (!words || words === address) return;
    event.preventDefault();
    event.clipboardData.setData("text/plain", words);
    if (event.type === "cut") document.execCommand("delete");
  };
  for (const kind of ["copy", "cut"]) {
    window.addEventListener(kind, copying, true);
    window.addEventListener(kind, copied);
  }
  // A paste of the mark is one of what is kept, as the browser would have brought it.
  window.addEventListener("paste", (event) => {
    if (!kept || !event.clipboardData || markIn(event.clipboardData.getData("text/html")) !== kept.id) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    const brought = new DataTransfer();
    for (const [type, part] of Object.entries(kept.parts)) {
      if (typeof part === "string") brought.setData(type, part);
      else brought.items.add(new File([part], `image.${type.slice(type.indexOf("/") + 1)}`, { type }));
    }
    const paste = new ClipboardEvent("paste", { bubbles: true, cancelable: true, composed: true, clipboardData: brought });
    // Firefox makes one without the data it is given (clipboardEvent.js).
    if (paste.clipboardData !== brought) Object.defineProperty(paste, "clipboardData", { value: brought });
    const words = brought.getData("text/plain");
    if (event.target.dispatchEvent(paste) && words && inBox()) document.execCommand("insertText", false, words);
  }, true);
  window.addEventListener("dragstart", (event) => {
    if (on && !event.target.closest?.('[draggable="true"]')) event.preventDefault();
  }, true);

  const way = {
    /** From here on what is copied stays in the page, or no more; then what was kept is let go. */
    keep(now) {
      if (now === on) return;
      on = now;
      if (!on) kept = null;
      if (ways) Object.assign(ways, on ? inPage : { write, writeText, read });
    },
    /** Whether it does. */
    get keeps() {
      return on;
    },
    /** Lets this address go out as it is copied next. */
    out(text) {
      address = text;
    },
    /** What the page about this frame, or a frame in this page, keeps now: the clipboard's mark is of it. */
    hold(theirs) {
      if (on) kept = theirs;
    },
    /** Told what is kept, each time something is copied here. */
    told: null,
  };
  globalThis.leafenClipboard = way;
})();
