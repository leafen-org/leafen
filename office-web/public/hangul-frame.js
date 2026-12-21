// The Hangul editor's frame. It has no origin of its own, so that what a file
// makes it do stays in it; and what such a frame reads, no worker answers and
// Chrome keeps none of, so its engine came again in full at every opening.
// Its page (src/hangulFrame.ts) reads each file the studio wants instead, by
// its name in the studio's folder, where the browser keeps it — and, without
// the server, the drive's worker answers — and hands it over through a port;
// this, the only script in the frame at first, opens the studio from them
// under addresses made here, each file's bytes going on to the studio as they
// come. The page it is in lets this text alone run inline, by its hash (the
// server's rules for the office's pages, and drive-web/public/sw.js's without
// the server).
(() => {
  const types = { js: "text/javascript", css: "text/css", wasm: "application/wasm", woff2: "font/woff2", svg: "image/svg+xml", png: "image/png", ico: "image/x-icon" };
  const holder = window.parent;
  const told = (what) => holder.postMessage({ leafenStudioFiles: what }, "*");
  const open = async ({ at, search, theme, port }) => {
    // The studio asks the device whether it is dark, as it starts and before it draws: it is told the page's own look, which
    // the person may have chosen otherwise, and keeps it, as the other editors do.
    const media = window.matchMedia.bind(window);
    window.matchMedia = (query) => {
      const asked = media(query);
      const look = /^\s*\(\s*prefers-color-scheme\s*:\s*(dark|light)\s*\)\s*$/.exec(query);
      if (look && theme) Object.defineProperty(asked, "matches", { value: look[1] === theme });
      return asked;
    };
    const typeOf = (name) => types[name.slice(name.lastIndexOf(".") + 1)] ?? "application/octet-stream";
    /** The file of the studio's folder an address it writes means, by where it would be on the server; null for any other. */
    const named = (written, from = at) => {
      try {
        const whole = new URL(written, from).href.split(/[?#]/, 1)[0];
        return whole.startsWith(at) && whole.length > at.length ? whole.slice(at.length) : null;
      } catch {
        return null;
      }
    };
    // Each file asked for: answered once the page has its first part, its bytes following as they come.
    let count = 0;
    const waiting = new Map();
    port.onmessage = ({ data }) => {
      const one = waiting.get(data.id);
      if (!one) return;
      if ("status" in data) {
        one.head = true;
        one.answered(new Response(data.status === 204 ? null : one.body, { status: data.status, headers: { "Content-Type": data.type || typeOf(one.name) } }));
      } else if (data.part) {
        one.parts.enqueue(new Uint8Array(data.part));
      } else {
        waiting.delete(data.id);
        if (data.end) one.parts.close();
        else if (one.head) one.parts.error(new TypeError("Failed to fetch"));
        else one.failed(new TypeError("Failed to fetch"));
      }
    };
    const ask = (name) => new Promise((answered, failed) => {
      const id = (count += 1);
      const one = { name, answered, failed, head: false };
      one.body = new ReadableStream({ start: (parts) => void (one.parts = parts) });
      waiting.set(id, one);
      port.postMessage({ id, name });
    });
    const fetched = window.fetch.bind(window);
    window.fetch = (input, options) => {
      const name = (options?.method ?? input?.method ?? "GET") === "GET" ? named(typeof input === "string" ? input : (input?.url ?? String(input))) : null;
      return name ? ask(name) : fetched(input, options);
    };
    // The files the page names, each as an address made here.
    const made = new Map();
    const whole = async (name) => {
      const answer = await ask(name);
      if (!answer.ok) throw new Error(`the editor's ${name} didn't come`);
      return answer.arrayBuffer();
    };
    const address = (name, content) => {
      if (!made.has(name)) made.set(name, URL.createObjectURL(new Blob([content], { type: typeOf(name) })));
      return made.get(name);
    };
    const inCss = (css, from) => css.replace(/url\((['"]?)([^'")]+)\1\)/g, (written, _quote, inside) => {
      const name = named(inside, from);
      return name ? `url(${made.get(name) ?? at + name})` : written;
    });
    const Face = window.FontFace;
    window.FontFace = class extends Face {
      constructor(family, source, descriptors) {
        super(family, typeof source === "string" ? inCss(source, at) : source, descriptors);
      }
    };
    const text = (bytes) => new TextDecoder().decode(bytes);
    const page = new DOMParser().parseFromString(text(await whole("index.html")), "text/html");
    // What the page runs and dresses itself with comes at once, each made an
    // address here, with what its styles draw; what it points at besides (its
    // icons, which a frame shows nowhere) stays at its address on the server.
    const own = [...page.querySelectorAll("script[src]"), ...page.querySelectorAll("link[rel~='stylesheet'][href]")]
      .map((element) => named(element.getAttribute(element.localName === "script" ? "src" : "href")));
    const files = await Promise.all([...new Set(own.filter(Boolean))].map(async (name) => {
      const bytes = await whole(name);
      if (name.endsWith(".css")) {
        const css = text(bytes);
        const drawn = [...css.matchAll(/url\((['"]?)([^'")]+)\1\)/g)].map((found) => named(found[2], at + name)).filter(Boolean);
        await Promise.all([...new Set(drawn)].map(async (each) => address(each, await whole(each))));
        address(name, inCss(css, at + name));
      }
      return [name, bytes];
    }));
    // The studio finds its files by where its own script is, and how it is
    // asked to open in its page's address: here both are as on the server. So
    // is the address its bridge hands a frame's greeting on with, where the
    // frame around has no origin either, as a page's file opens in.
    for (const [name, bytes] of files) {
      if (!name.endsWith(".css")) address(name, text(bytes).replaceAll("import.meta.url", JSON.stringify(at + name)).replace(/(?:window\.)?location\.search/g, JSON.stringify(search))
        .replaceAll("new URL(location.href).origin", JSON.stringify(new URL(at).origin)));
    }
    for (const element of page.querySelectorAll("[src], [href]")) {
      for (const attribute of ["src", "href"]) {
        const name = element.hasAttribute(attribute) ? named(element.getAttribute(attribute)) : null;
        if (name) element.setAttribute(attribute, made.get(name) ?? at + name);
      }
    }
    // Its parts are put here one by one, as a browser reading the page would:
    // the first scripts in their order, then what is seen, then the studio.
    const run = (script) => new Promise((done) => {
      const own = document.createElement("script");
      for (const { name, value } of script.attributes) own.setAttribute(name, value);
      own.onload = own.onerror = done;
      document.head.append(own);
    });
    // One of them that can't even be read — the copy this browser kept of it
    // cut short — fails the opening at once: the page fetches it anew.
    let unread = false;
    const breaks = (event) => {
      if ([...made.values()].includes(event.filename) && /SyntaxError/u.test(`${event.error?.name ?? ""} ${event.message ?? ""}`)) unread = true;
    };
    window.addEventListener("error", breaks);
    for (const { name, value } of page.documentElement.attributes) document.documentElement.setAttribute(name, value);
    const scripts = [...page.querySelectorAll("script")];
    for (const script of scripts) script.remove();
    document.head.replaceChildren(...page.head.childNodes);
    for (const script of scripts) if (script.type !== "module") await run(script);
    document.body.replaceChildren(...page.body.childNodes);
    for (const script of scripts) if (script.type === "module") await run(script);
    window.removeEventListener("error", breaks);
    told(unread ? "failed" : "opened");
  };
  const given = (event) => {
    if (event.source !== holder || !event.data?.leafenStudioFiles || !event.ports[0]) return;
    window.removeEventListener("message", given, true);
    event.stopImmediatePropagation();
    open({ ...event.data.leafenStudioFiles, port: event.ports[0] }).catch(() => told("failed"));
  };
  window.addEventListener("message", given, true);
})();
