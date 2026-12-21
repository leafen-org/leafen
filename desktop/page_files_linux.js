// Files from this computer, given to the page as a browser gives them
// (page_files_linux.go): WebKitGTK tells a page of no file dropped on it or
// pasted into it, and picks no folder for a field that asks for one. The app
// runs this in the window's page, names what to do and gets an answer.
//
// The page's real files come by a file field: the app answers the question
// of the one named after the files with the files themselves, with no window.
((ask, told) => {
  const key = Symbol.for("leafen.given-files");
  const state = (window[key] ??= { over: null, field: null, folder: null });
  // The folders given, by the name the app reads each under: where it is in
  // what was given, the frame it was given to, what the app has read of it,
  // whether that is all, and the reads that wait for more.
  state.folders ??= new Map();

  // The frames inside the page that it may look into.
  const within = (view, element) => {
    try { return element instanceof view.HTMLIFrameElement && element.contentDocument ? element.contentWindow : null; } catch { return null; }
  };

  const at = (x, y) => {
    let view = window, element = document.elementFromPoint(x, y);
    for (let inner; (inner = within(view, element)); ) {
      const box = element.getBoundingClientRect();
      x -= box.left + element.clientLeft;
      y -= box.top + element.clientTop;
      view = inner;
      element = view.document.elementFromPoint(x, y) ?? view.document.body;
    }
    return element ? { view, element, x, y } : null;
  };

  const focused = () => {
    let view = window, element = document.activeElement;
    for (let inner; (inner = within(view, element)); element = view.document.activeElement) view = inner;
    // A frame of another site's takes the paste itself.
    if (!element || element instanceof view.HTMLIFrameElement) return null;
    const caret = element.isContentEditable ? view.getSelection()?.anchorNode : null;
    const line = caret?.nodeType === Node.ELEMENT_NODE ? caret : caret?.parentElement;
    return { view, element: line && element.contains(line) ? line : element };
  };

  const pick = (view, name) => new Promise((resolve) => {
    const field = (state.field = view.document.createElement("input"));
    const done = () => { state.field = null; resolve([...field.files]); };
    Object.assign(field, { type: "file", multiple: true, accept: name });
    field.addEventListener("change", done, { once: true });
    field.addEventListener("cancel", done, { once: true });
    field.click();
  });

  // What was given, as a browser's entries: a folder is read by its reader,
  // a hundred at a time, each reader from the start, as the app reads it.
  const entryOf = (view, given, files, above) => {
    const fullPath = `${above}/${given.name}`, name = given.name;
    if (!given.folder) {
      const file = (done, fail) => queueMicrotask(() => (files[given.file] ? done(files[given.file]) : fail?.(new DOMException("The file can't be read.", "NotFoundError"))));
      return { isFile: true, isDirectory: false, name, fullPath, file };
    }
    if (!state.folders.has(given.id)) state.folders.set(given.id, { path: fullPath, view, read: [], ended: !given.id, waiting: [] });
    const folder = state.folders.get(given.id);
    return {
      isFile: false, isDirectory: true, name, fullPath,
      createReader: () => {
        let at = 0;
        const readEntries = (done) => {
          if (at < folder.read.length || folder.ended) {
            const some = folder.read.slice(at, at + 100);
            at += some.length;
            return queueMicrotask(() => done(some));
          }
          folder.waiting.push(() => readEntries(done));
        };
        return { readEntries };
      },
    };
  };

  const carried = (view, given, files, texts = {}) => {
    const data = new view.DataTransfer();
    for (const [type, text] of Object.entries(texts)) data.setData(type, text);
    for (const each of given) if (!each.folder) data.items.add(files[each.file]);
    const items = [...data.items].filter((item) => item.kind === "string").concat(given.map((each) => ({
      kind: "file",
      type: each.folder ? "" : files[each.file].type,
      getAsFile: () => (each.folder ? null : files[each.file]),
      getAsString() {},
      webkitGetAsEntry: () => entryOf(view, each, files, ""),
    })));
    Object.defineProperties(data, {
      items: { value: items },
      types: { value: Object.freeze([...Object.keys(texts), "Files"]) },
      dropEffect: { value: "copy", writable: true },
      effectAllowed: { value: "copy", writable: true },
    });
    return data;
  };

  const drag = (type, place, data, relatedTarget = null) => !place.element.dispatchEvent(new place.view.DragEvent(type, {
    bubbles: true, cancelable: type !== "dragleave", composed: true, view: place.view,
    clientX: place.x, clientY: place.y, dataTransfer: data, relatedTarget,
  }));

  // While files are held over the page it can't read them yet: they are empty
  // files of their names.
  const held = (view, given) => {
    const files = [];
    for (const each of given) if (!each.folder) files[each.file] = new view.File([], each.name, { type: each.type });
    return carried(view, given, files);
  };

  // A new drop or paste of files ends the reads of the folders given before,
  // as the app lets go of them.
  const letGo = () => {
    for (const folder of state.folders.values()) {
      folder.ended = true;
      for (const go of folder.waiting.splice(0)) go();
    }
    state.folders.clear();
  };

  const leave = (given) => {
    if (state.over?.element.isConnected) drag("dragleave", state.over, held(state.over.view, given));
    state.over = null;
  };

  if (ask === "over") {
    const place = at(told.x, told.y), before = state.over;
    if (!place) return false;
    const data = held(place.view, told.given);
    if (before?.element !== place.element) {
      drag("dragenter", place, data, before?.element);
      if (before?.element.isConnected) drag("dragleave", before, data, place.element);
    }
    state.over = place;
    return drag("dragover", place, data);
  }
  if (ask === "leave") return leave(told.given);
  if (ask === "drop") {
    letGo();
    const place = at(told.x, told.y);
    if (!place) return leave(told.given);
    // The drag's end isn't a leaving of the page.
    const over = state.over;
    state.over = null;
    const drop = (files) => {
      if (files.length === told.count) return drag("drop", place, carried(place.view, told.given, files));
      state.over = over;
      leave(told.given);
    };
    if (told.count) pick(place.view, told.name).then(drop);
    else drop([]);
    return true;
  }
  if (ask === "paste") {
    const place = focused();
    if (!place) return false;
    const paste = (files) => !place.element.dispatchEvent(new place.view.ClipboardEvent("paste", {
      bubbles: true, cancelable: true, composed: true, clipboardData: carried(place.view, told.given, files, told.texts),
    }));
    if (told.picture) {
      const bytes = Uint8Array.from(atob(told.picture), (each) => each.charCodeAt(0));
      return paste([new place.view.File([bytes], told.given[0].name, { type: told.given[0].type })]);
    }
    letGo();
    // Folders alone come with no file.
    if (!told.count) return paste([]);
    pick(place.view, told.name).then((files) => { if (files.length === told.count) paste(files); });
    return true;
  }
  // The folders whose readers wait for more, by their names, once what was
  // read for them last has come: what one read takes is read once.
  if (ask === "wanted") {
    if (Date.now() - (state.reading ?? 0) < 10000) return "busy";
    return [...state.folders].filter(([, folder]) => folder.waiting.length && !folder.ended).map(([id]) => id);
  }
  // What the app read of them, and the files in it; a file not had is a read
  // that fails.
  if (ask === "read") {
    state.reading = Date.now();
    const take = (files) => {
      state.reading = 0;
      for (const listing of told.listed ?? []) {
        const folder = state.folders.get(listing.id);
        if (!folder) continue;
        folder.read.push(...listing.entries.map((each) => entryOf(folder.view, each, files, folder.path)));
        if (listing.ended) folder.ended = true;
        for (const go of folder.waiting.splice(0)) go();
      }
    };
    const view = state.folders.get(told.listed?.[0]?.id)?.view ?? window;
    if (told.count) pick(view, told.name).then(take);
    else take([]);
    return true;
  }
  // A field asks for files: whether it is one that asks for a folder, and
  // then each file's path from the folder's, said as the field changes.
  if (ask === "folder") return !!state.folder?.webkitdirectory;
  if (ask === "chosen") {
    const field = state.folder;
    if (!field) return false;
    window.addEventListener("change", (event) => {
      if (event.target !== field) return;
      state.files = [...field.files];
      state.files.forEach((file, index) => Object.defineProperty(file, "webkitRelativePath", { value: told.paths[index] ?? "" }));
    }, { capture: true, once: true });
    return true;
  }
  return false;
})
