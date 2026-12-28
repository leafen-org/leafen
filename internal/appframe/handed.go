package appframe

// Handed is Leafen's own script that has an app's page read the files the
// page around it handed over (Kept), before the app's own scripts run.
//
// An address of one that they put in the src of a picture, a sound or a
// film, in setAttribute, in new Audio or in a FontFace is read from the file
// handed, at an address of the page's own (blob:), and so is one the page's
// HTML names in an <img>, an <audio> or a <video>: the browser began to read
// that as it came, and lets go of it there. The app sees what it wrote: a
// picture keeps its src and is drawn from a srcset beside it, and a sound's
// src reads as it was given.
//
// A style sheet that names files handed — fonts, backgrounds — is handed
// too, as it was written: a <style> beside it says the same with those files
// at their addresses here, and the sheet itself, which would read them from
// the server, applies no more. It comes back, and the <style> goes, as soon
// as the app reaches for it: its sheet, the page's list of them, its media
// or address changed, or itself taken away.
//
// A page plugin's page may read its own files itself, with fetch or a request
// (XMLHttpRequest) — a document engine's WebAssembly, its data —, and reads
// those handed at their addresses here, under the address it asked for; one
// with a policy written in it reads them from the server. An app platform
// app's may ask for nothing, handed or not.
//
// One that doesn't open so — a policy the app wrote in its page takes no
// blob:, or the browser let go of the file — is read from the server as
// before.
var Handed = []byte(`// Leafen: this app's page reads the files handed to it by the page around it.
dispatchEvent(new CustomEvent("leafen-kept", { detail: (handed, folder, named, first) => {
  const files = new Map(handed.files), made = new Map(), stands = new Map();
  if (!files.size) return;
  // The address of the page's own that a file handed stands at; null for anything else.
  const own = (address) => {
    let at;
    try { at = new URL(address, document.baseURI).href; } catch { return null; }
    const name = named(at), file = at.includes("#") ? undefined : files.get(name);
    if (!file) return null;
    if (!made.has(name)) {
      made.set(name, URL.createObjectURL(file));
      stands.set(made.get(name), at);
    }
    return made.get(name);
  };
  const { getAttribute, setAttribute, removeAttribute } = Element.prototype;
  const { getOwnPropertyDescriptor: found, defineProperty: define } = Object;
  const methods = (kind, those) => { for (const name in those) define(kind.prototype, name, { value: those[name], writable: true, configurable: true }); };
  // One that doesn't open in an element is no failure of the app's: the element reads it from the server.
  const orElse = (element, name, again) => element.addEventListener("error", (event) => {
    const at = stands.get(getAttribute.call(element, name));
    if (!at) return;
    event.stopImmediatePropagation();
    files.delete(named(at));
    again(at);
  }, true);

  // A picture: the file is its srcset, which goes before its src, unless the app wrote one of its own.
  const watched = new WeakSet();
  const picture = (image, address, write) => {
    const before = getAttribute.call(image, "srcset") ?? "";
    const at = !before || stands.has(before) ? own(address) : null;
    if (at) {
      if (!watched.has(image)) orElse(image, "srcset", () => removeAttribute.call(image, "srcset"));
      watched.add(image);
      setAttribute.call(image, "srcset", at);
    }
    write();
    if (!at && stands.has(before)) removeAttribute.call(image, "srcset");
  };
  const pictured = found(HTMLImageElement.prototype, "src"), drawnFrom = found(HTMLImageElement.prototype, "currentSrc");
  define(HTMLImageElement.prototype, "src", { ...pictured, set(address) { picture(this, address, () => pictured.set.call(this, address)); } });
  define(HTMLImageElement.prototype, "currentSrc", { ...drawnFrom, get() { const at = drawnFrom.get.call(this); return stands.get(at) ?? at; } });
  methods(HTMLImageElement, {
    setAttribute(name, value) {
      const write = () => setAttribute.apply(this, arguments);
      if (name === "src") picture(this, value, write); else write();
    },
    removeAttribute(name) {
      removeAttribute.apply(this, arguments);
      if (name === "src" && stands.has(getAttribute.call(this, "srcset"))) removeAttribute.call(this, "srcset");
    },
  });

  // A sound or a film: the file is its src, which reads as the app gave it; a copy the app made of one, as that file was given last.
  const given = new WeakMap(), lastGiven = new Map();
  const sound = (media, address) => {
    const at = own(address);
    if (!at) return address;
    if (!given.has(media)) orElse(media, "src", (from) => setAttribute.call(media, "src", given.get(media) ?? from));
    given.set(media, String(address));
    lastGiven.set(at, String(address));
    return at;
  };
  const told = (media, at) => (stands.has(at) ? given.get(media) ?? lastGiven.get(at) ?? stands.get(at) : at);
  for (const name of ["src", "currentSrc"]) {
    const had = found(HTMLMediaElement.prototype, name);
    define(HTMLMediaElement.prototype, name, { ...had,
      get() { const at = had.get.call(this); return stands.has(at) ? new URL(told(this, at), document.baseURI).href : at; },
      ...(had.set && { set(address) { had.set.call(this, sound(this, address)); } }) });
  }
  methods(HTMLMediaElement, {
    getAttribute(name) { return told(this, getAttribute.apply(this, arguments)); },
    setAttribute(name, value) { if (name === "src") setAttribute.call(this, name, sound(this, value)); else setAttribute.apply(this, arguments); },
  });
  window.Audio = new Proxy(Audio, { construct(Made, [address], as) {
    const audio = Reflect.construct(Made, [], as);
    if (address !== undefined) audio.src = address;
    return audio;
  } });

  // A font the app makes: the file first, then the address it gave.
  const Face = FontFace;
  const drawn = (source) => source.replace(/url\(\s*(["']?)([^"')]+)\1\s*\)((?:\s*(?:format|tech)\([^)]*\))*)/g, (whole, mark, address, kind) => {
    const at = own(address);
    return at ? 'url("' + at + '")' + kind + ", " + whole : whole;
  });
  window.FontFace = new Proxy(Face, { construct: (Made, [family, source, ...rest], as) => Reflect.construct(Made, [family, typeof source === "string" ? drawn(source) : source, ...rest], as) });

  // What the app reads itself, where its policy lets it: a file handed, asked for plainly, is read at its address here.
  if (folder.includes("/apps-frame/")) {
    // A page with a policy of its own may take no blob:, and a request can't be asked again as a picture can: it reads from the server.
    const policed = () => document.querySelector('meta[http-equiv="content-security-policy" i]');
    const read = window.fetch;
    window.fetch = function (input, init) {
      const asks = input instanceof Request ? input : null, said = (name) => init?.[name] ?? asks?.[name];
      let at = null;
      try {
        if (/^get$/i.test(said("method") ?? "GET") && !/^(?:no-store|reload|no-cache)$/.test(said("cache")) &&
          !said("integrity") && !new Headers(said("headers")).has("range") && !policed()) at = own(asks ? asks.url : input);
      } catch {}
      if (!at) return read.apply(this, arguments);
      return read.call(this, asks ? new Request(at, asks) : at, init).then(
        (answer) => define(answer, "url", { value: stands.get(at), configurable: true }),
        (failure) => {
          if (said("signal")?.aborted) throw failure;
          return read.apply(this, arguments);
        });
    };
    const { open } = XMLHttpRequest.prototype, answered = found(XMLHttpRequest.prototype, "responseURL");
    methods(XMLHttpRequest, { open(method, address, ...rest) {
      const at = /^get$/i.test(method) && !policed() ? own(address) : null;
      return open.call(this, method, at ?? address, ...rest);
    } });
    define(XMLHttpRequest.prototype, "responseURL", { ...answered, get() { const at = answered.get.call(this); return stands.get(at) ?? at; } });
  }

  // A style sheet in the page's head: a style beside it, which stands for it while the app leaves it alone.
  const sheets = new Map(handed.sheets), standIns = new Map();
  let refused = false;
  const saying = (text, base) => {
    let some = false;
    // One that reads another sheet, or names a file by its bare name, is left as it is.
    if (/@import|@namespace|image-set\(/i.test(text)) return null;
    const said = text.replace(/\/\*[^]*?\*\/|url\(\s*(?:"([^"\\]*)"|'([^'\\]*)'|([^"'()\s\\]+))\s*\)/gi, (whole, double, single, bare) => {
      const address = double ?? single ?? bare;
      if (!address || /^(?:#|[a-z][a-z0-9+.-]*:)/i.test(address)) return whole;
      let at;
      try { at = new URL(address, base).href; } catch { return whole; }
      const here = own(at);
      some ||= Boolean(here);
      return 'url("' + (here ?? at) + '")';
    });
    return some ? said : null;
  };
  const standIn = (sheet) => {
    const link = sheet.localName === "link";
    if (refused || standIns.has(sheet) || sheet.parentNode !== document.head || sheet.title) return;
    // Of the styles, those the page's HTML holds: the app may have one it made in hand already.
    if (link ? !/^\s*stylesheet\s*$/i.test(sheet.rel) : document.readyState !== "loading") return;
    const text = sheet.textContent, said = saying((link ? sheets.get(named(sheet.href)) : text) ?? "", link ? sheet.href : document.baseURI);
    if (!said) return;
    const style = document.createElement("style"), media = getAttribute.call(sheet, "media");
    style.textContent = said;
    if (media !== null) style.media = media;
    sheet.after(style);
    // The app's own policy takes no style written in the page.
    if (!sheetOf.get.call(style)) return style.remove();
    standIns.set(sheet, { style, media, text });
    setAttribute.call(sheet, "media", "not all");
  };
  const comeBack = (sheet) => {
    const { style, media } = standIns.get(sheet) ?? {};
    if (!style) return;
    standIns.delete(sheet);
    style.remove();
    if (getAttribute.call(sheet, "media") !== "not all") return;
    if (media === null) removeAttribute.call(sheet, "media"); else setAttribute.call(sheet, "media", media);
  };
  const allBack = () => { for (const sheet of [...standIns.keys()]) comeBack(sheet); };
  const sheetOf = found(HTMLStyleElement.prototype, "sheet");
  for (const kind of [HTMLLinkElement, HTMLStyleElement]) {
    for (const name of ["sheet", "disabled"]) {
      const had = found(kind.prototype, name);
      define(kind.prototype, name, { ...had, get() { comeBack(this); return had.get.call(this); }, ...(had.set && { set(value) { comeBack(this); had.set.call(this, value); } }) });
    }
  }
  const listed = found(Document.prototype, "styleSheets");
  define(Document.prototype, "styleSheets", { ...listed, get() { allBack(); return listed.get.call(this); } });
  document.addEventListener("securitypolicyviolation", ({ blockedURI }) => { if (blockedURI.startsWith("blob")) { refused = true; allBack(); } });

  // What the page's HTML names, as it comes.
  const media = "img[src]:not([srcset]),audio[src],video[src]", sheet = "link[rel],style";
  const written = (element) => {
    if (element.matches(sheet)) return standIn(element);
    const src = getAttribute.call(element, "src");
    if (element.localName === "img") return picture(element, src, () => {});
    const at = stands.has(src) ? src : sound(element, src);
    if (at !== src) setAttribute.call(element, "src", at);
  };
  first.sees = (changes) => {
    for (const { type, target, attributeName, addedNodes, removedNodes } of changes) {
      if (type === "attributes") {
        if (standIns.has(target) && !(attributeName === "media" && getAttribute.call(target, "media") === "not all")) comeBack(target);
        continue;
      }
      if (standIns.has(target) && standIns.get(target).text !== target.textContent) comeBack(target);
      for (const node of removedNodes) if (standIns.has(node) && !node.isConnected) comeBack(node);
      for (const node of addedNodes) {
        if (node.nodeType !== 1 || !node.isConnected) continue;
        if (node.matches(media) || node.matches(sheet)) written(node);
        if (node.firstElementChild) node.querySelectorAll(media).forEach(written);
      }
    }
  };
  first.changes.observe(document, { childList: true, subtree: true, attributes: true, attributeFilter: ["media", "href", "rel", "disabled", "title"] });
} }));
`)
