// What stands before an uploaded HTML file's own words in its frame
// (app_platform_html_page.go): called with the most characters each of its two
// storages holds. Plain ASCII, whatever the file is written in; lines that are
// only a comment are left out as it is served.
(most) => {
  "use strict";
  document.currentScript.remove();
  const MARK = "leafen-html-frame";
  const given = window.name, inLeafen = given.startsWith(MARK);
  // The file loaded its frame again itself: Leafen's page draws it anew with what was kept, and nothing of it runs till then.
  if (given === MARK) {
    parent.postMessage({ leafen: "html-again" }, "*");
    window.stop();
    return;
  }
  // What was kept comes as the frame's name, there before the file's first word asks for it. A Leafen page from before
  // this gives none: what the file keeps then lives as long as its frame.
  let kept = [[], []];
  if (inLeafen) {
    try {
      kept = JSON.parse(given.slice(MARK.length + 1));
    } catch {}
    window.name = MARK;
    let name = "";
    Object.defineProperty(window, "name", { configurable: true, enumerable: true, get: () => name, set: (value) => { name = String(value); } });
  }
  const channel = new MessageChannel(), port = channel.port1;
  const say = port.postMessage.bind(port);
  if (parent !== window) parent.postMessage({ leafen: "html-frame" }, "*", [channel.port2]);

  // localStorage and sessionStorage, which a frame with no origin has none of: asking for one threw, and the file's script
  // stopped there. Storage's own methods work on these, as every way a page reads or writes one does.
  const areas = new Map();
  const of = (storage) => {
    const area = areas.get(storage);
    if (!area) throw new TypeError("Illegal invocation");
    return area;
  };
  const change = (area, key, value) => {
    const before = area.values.get(key);
    if (before === (value ?? undefined)) return;
    area.size += (value === null ? -key.length : value.length + (before === undefined ? key.length : 0)) - (before?.length ?? 0);
    if (value === null) area.values.delete(key);
    else area.values.set(key, value);
  };
  const write = (storage, key, value) => {
    const area = of(storage), before = area.values.get(key);
    const grows = value.length + (before === undefined ? key.length : -before.length);
    if (grows > 0 && area.size + grows > most) {
      throw new DOMException(`Failed to execute 'setItem' on 'Storage': Setting the value of '${key}' exceeded the quota.`, "QuotaExceededError");
    }
    if (before === value) return;
    change(area, key, value);
    say([area.at, key, value]);
  };
  const remove = (storage, key) => {
    const area = of(storage);
    if (!area.values.has(key)) return;
    change(area, key, null);
    say([area.at, key, null]);
  };
  const method = (value) => ({ value, writable: true, enumerable: true, configurable: true });
  Object.defineProperties(Storage.prototype, {
    length: { get() { return of(this).values.size; }, enumerable: true, configurable: true },
    key: method(function key(index) { return [...of(this).values.keys()][index >>> 0] ?? null; }),
    getItem: method(function getItem(key) { return of(this).values.get(String(key)) ?? null; }),
    setItem: method(function setItem(key, value) { write(this, String(key), String(value)); }),
    removeItem: method(function removeItem(key) { remove(this, String(key)); }),
    clear: method(function clear() { for (const key of [...of(this).values.keys()]) remove(this, key); }),
  });
  const storage = (name, at) => {
    const values = new Map(), target = Object.create(Storage.prototype);
    const made = new Proxy(target, {
      get: (_, key) => typeof key === "symbol" || key in target ? Reflect.get(target, key, made) : values.get(key),
      set: (_, key, value) => typeof key === "symbol" ? Reflect.set(target, key, value) : (write(made, key, String(value)), true),
      has: (_, key) => key in target || values.has(key),
      deleteProperty: (_, key) => typeof key === "symbol" ? Reflect.deleteProperty(target, key) : (remove(made, key), true),
      defineProperty: (_, key, { value }) => (write(made, String(key), String(value)), true),
      ownKeys: () => [...values.keys()],
      getOwnPropertyDescriptor: (_, key) => values.has(key) ? method(values.get(key)) : undefined,
    });
    const area = { at, values, size: 0 };
    areas.set(made, area);
    for (const [key, value] of kept[at]) change(area, key, value);
    Object.defineProperty(window, name, { configurable: true, enumerable: true, get: () => made });
    return made;
  };
  const drawn = [storage("localStorage", 0), storage("sessionStorage", 1)];
  // Changed by the same file in the same block, open elsewhere too.
  port.onmessage = ({ data: [at, key, value] }) => {
    const oldValue = of(drawn[at]).values.get(key) ?? null;
    if (oldValue === value) return;
    change(of(drawn[at]), key, value);
    const event = new StorageEvent("storage", { key, oldValue, newValue: value, url: location.href });
    Object.defineProperty(event, "storageArea", { value: drawn[at] });
    dispatchEvent(event);
  };

  // The first of the file's scripts to stop on an error: Leafen's page says so under the frame.
  let told = false;
  const stopped = (event, words) => setTimeout(() => {
    if (told || event?.defaultPrevented) return;
    told = true;
    say(["stopped", String(words ?? "").slice(0, 300)]);
  });
  addEventListener("error", (event) => {
    // A notice of the browser's own, after which every script goes on.
    if (event.target === window && !/^ResizeObserver loop/.test(event.message)) stopped(event, event.message.replace(/^Uncaught /, ""));
  });
  addEventListener("unhandledrejection", (event) => {
    if (event.reason?.name !== "AbortError") stopped(event, event.reason?.message ?? event.reason);
  });

  // The rest a frame with no origin has none of, each of which threw as it was asked for. Cookies: none, and none kept.
  Object.defineProperty(document, "cookie", { configurable: true, enumerable: true, get: () => "", set: () => {} });
  // Databases: none here, and one asked for can't be opened, said as a browser that keeps none says it, by the request.
  const unopened = () => {
    const request = new EventTarget();
    let heard = false;
    const listen = request.addEventListener.bind(request);
    listen("error", (event) => { heard ||= Boolean(request.onerror); request.onerror?.(event); });
    request.addEventListener = (type, ...how) => { heard ||= type === "error"; listen(type, ...how); };
    Object.assign(request, { readyState: "pending", result: undefined, error: null, source: null, transaction: null, onerror: null, onsuccess: null, onblocked: null, onupgradeneeded: null });
    setTimeout(() => {
      Object.assign(request, { readyState: "done", error: new DOMException("No database can be opened in this frame.", "InvalidStateError") });
      request.dispatchEvent(new Event("error", { bubbles: true, cancelable: true }));
      if (!heard) stopped(null, "IndexedDB: No database can be opened in this frame.");
    });
    return request;
  };
  Object.assign(IDBFactory.prototype, { open: unopened, deleteDatabase: unopened, databases: () => Promise.resolve([]) });
  // A page looks for these before it uses them.
  delete Navigator.prototype.serviceWorker;
  delete window.caches;
  delete window.SharedWorker;
}
