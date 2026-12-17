package appframe

// KeepWhole is Leafen's own script that runs first in a page plugin's pages
// and keeps whole the files the page reads. They never change at their
// address, which names the app's version, so a browser keeps them for a year
// without asking again; one that ended while it wrote a file into its cache
// answers with the part it had ever after, and the app's screen stayed broken
// until its next version. Safari's engine, the desktop and phone apps', keeps
// what such a frame reads; Chrome keeps none of it, and the script does
// nothing there.
//
// The frame measures for itself, as the page around it can't everywhere: the
// apps' pages are served from the app itself, at another origin than the
// frame's files, whose kept copies such a page can't read without the
// network. Once the page has loaded and is at rest, each file it read under
// its version's folder is read again from the browser's own copy and held to
// the size the server lists for it whole (files.json beside the script); one
// that came shorter is fetched anew past the cache, which the next opening
// reads whole. Files read later are measured as they come. The screen open
// now isn't loaded again: its channel is one to a document.
var KeepWhole = []byte(`// Leafen: the files this app's page read are kept whole.
(() => {
  if (/Chrom(e|ium)\//.test(navigator.userAgent)) return;
  const own = document.currentScript && document.currentScript.src;
  if (!own) return;
  const folder = new URL("..", own).href;
  const list = new URL("files.json", own).href;
  const read = new Set();
  const measured = new Set();
  let sizes = null;
  let waiting = false;
  let loaded = false;
  const sizesOf = () => {
    const asked = async (cache) => {
      const answer = await fetch(list, { cache });
      return answer.ok ? (await answer.json()).sizes || {} : {};
    };
    // The list never changes at its address either; a copy of it cut short reads as none.
    return asked("force-cache").catch(() => asked("reload")).catch(() => ({}));
  };
  const counted = async (answer) => {
    let bytes = 0;
    try {
      const reader = answer.body.getReader();
      for (let part = await reader.read(); !part.done; part = await reader.read()) bytes += part.value.byteLength;
      return bytes;
    } catch {
      return 0;
    }
  };
  const measure = async () => {
    waiting = false;
    sizes = sizes || (await sizesOf());
    for (const address of read) {
      if (measured.has(address)) continue;
      measured.add(address);
      // The list names each file by its path as written, the address by its path escaped.
      const path = new URL(address).pathname;
      let written = path;
      try {
        written = decodeURIComponent(path);
      } catch {}
      const size = sizes[path] ?? sizes[written];
      if (typeof size !== "number") continue;
      // The browser's own copy, one at a time and counted as it is read; one that breaks off isn't whole.
      const kept = await fetch(address, { cache: "force-cache" }).then((answer) => (answer.ok ? counted(answer) : null), () => null);
      if (kept !== null && kept < size) await fetch(address, { cache: "reload" }).then(counted, () => null);
    }
  };
  const later = () => {
    if (waiting) return;
    waiting = true;
    const idle = window.requestIdleCallback || ((then) => setTimeout(then, 1000));
    idle(() => void measure().catch(() => {}), { timeout: 5000 });
  };
  const note = (entries) => {
    for (const entry of entries) {
      const address = entry.name.split("#")[0];
      // Leafen's own files beside this script, and sound and film a browser reads in parts, aside.
      if (!address.startsWith(folder) || address.startsWith(folder + ".leafen/") || entry.initiatorType === "video" || entry.initiatorType === "audio") continue;
      read.add(address);
    }
    if (loaded && read.size > measured.size) later();
  };
  try {
    new PerformanceObserver((found) => note(found.getEntries())).observe({ type: "resource", buffered: true });
  } catch {
    return;
  }
  addEventListener("load", () => {
    loaded = true;
    if (read.size) later();
  }, { once: true });
})();
`)
