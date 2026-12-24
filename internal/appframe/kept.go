package appframe

import (
	"net/http"
	"time"
)

// Kept is Leafen's own script that stands in an app's page — an app platform
// app's or a page plugin's —, before everything else in it, and has the page
// read from the browser what it read there before. A browser may keep
// nothing that a frame with no origin reads — Chrome keeps none of it —, so
// an app's pictures and sounds, megabytes of them, came from the server again
// at every opening. The page around the frame keeps them instead
// (shared-web/src/appFilesHanded.ts) and hands them over the frame's window:
// files of this same app's package, which the frame reads from the server
// otherwise.
//
// Where the page around has something for the page, which it says by the
// frame's name, the script asks for it at once, as { leafen: "kept", page },
// and the rest of the page waits: Handed, written after it, comes from the
// server beside the page's own scripts while the answer does, and takes what
// came. Only where the answer takes longer than that does one more small
// script (Wait) follow another, for three seconds at most: a busy computer
// takes over a second to look into what it kept, and the files again from
// the server take longer than that. With no such name — a first opening, a
// browser with no such keeping, a guest's — nothing is asked, waited for or
// changed.
//
// What the page read from the server, which of it with fetch or a request
// (a page plugin's policy lets it; an app platform app's asks for nothing),
// and the fonts it drew with are told once it has loaded and as it goes on,
// as { leafen: "reads", page, files, fetched, faces }, for the page around to
// keep.
//
// In an app platform app's page it is written in the page itself, not as
// another file: it has to ask before the script after it has come. A page
// plugin's policy runs no script written in a page, so there it stands in the
// file of Leafen's that runs first (internal/app appFrameOwnScript), and asks
// as that has come: Handed is asked for with that file, named in the page
// (WithAhead), as asked for after it, it took a round trip more at every
// opening. It comes a moment behind (Rest), the time the answer takes.
var Kept = []byte(`// Leafen: what this app's page read before is handed to it by the page around it.
(() => {
  const around = window.parent;
  if (around === window) return;
  const folder = (/^[^?#]*?\/(?:_\/ui\/[^/?#]+|apps-frame\/[^/?#]+\/ui)\//.exec(location.href) || [])[0];
  // A page a plugin's screen frames itself has that screen around it, not Leafen's page.
  if (!folder || folder.includes("/apps-frame/") && around.parent !== around) return;
  const tell = (message) => { try { around.postMessage(message, "*"); } catch {} };
  // A file's name in the package's ui/, of an address in the folder; "" for one that isn't.
  const named = (address) => {
    try { return address.startsWith(folder) ? decodeURIComponent(address.slice(folder.length).split(/[?#]/)[0]) : ""; } catch { return ""; }
  };
  const page = named(location.href);
  // Whether Handed was asked for with the page, before this ran (WithAhead). The links that ask ahead go once the page has loaded.
  const withPage = Boolean(document.querySelector('link[data-leafen][rel="preload"]'));
  addEventListener("load", () => document.querySelectorAll("link[data-leafen]").forEach((link) => link.remove()), { once: true });
  // A script asked for ahead and not waited for after all: run once the page has it, it does nothing, and the browser finds it was of use.
  const runs = (file) => {
    const script = document.createElement("script");
    script.src = folder + ".leafen/" + file;
    document.head.append(script);
    script.remove();
  };
  if (window.name.split(" ").includes("leafen-kept")) {
    let came = null, take = null, ahead = "", waits = 1;
    // What comes into the page is seen here first: a script after this one that asked how it looks would have the
    // browser read what Handed is about to have read from the files.
    const first = { sees: () => {} };
    first.changes = new MutationObserver((changes) => first.sees(changes));
    const given = () => {
      const taking = came && take;
      if (!taking) return;
      take = null;
      taking(came, folder, named, first);
    };
    const until = performance.now() + 3000;
    const write = (script) => document.write('<script src="' + folder + ".leafen/" + script + '"></scr' + "ipt>");
    addEventListener("message", (event) => {
      if (event.source !== around || event.data?.leafen !== "kept") return;
      event.stopImmediatePropagation();
      came ??= event.data;
      given();
    });
    // The next script to wait with is on its way while one before it runs: asked for as it was needed, each took a round trip.
    const next = (script) => {
      const link = document.createElement("link");
      link.rel = "preload";
      link.as = "script";
      link.href = folder + ".leafen/" + script;
      link.dataset.leafen = "";
      document.head.append(link);
      ahead = script;
    };
    // Handed has come, or a script waited with.
    addEventListener("leafen-kept", ({ detail }) => {
      take = detail ?? take;
      if (came || performance.now() >= until) {
        given();
        if (ahead) runs(ahead);
        ahead = "";
        return;
      }
      write(ahead || "wait.js?1");
      next("wait.js?" + (waits += 1));
    });
    tell({ leafen: "kept", page });
    write("kept.js");
    if (withPage) next("wait.js?now");
  } else if (withPage) {
    // Asked for with the page, which can't tell that nothing is kept.
    addEventListener("load", () => runs("kept.js"), { once: true });
  }
  const read = new Set(), fetched = new Set();
  let waiting = 0, whole = false;
  const later = () => {
    if (whole && !waiting) waiting = setTimeout(() => {
      waiting = 0;
      const faces = [...document.fonts].filter(({ status }) => status === "loaded")
        .map(({ family, style, weight, stretch, unicodeRange }) => ({ family, style, weight, stretch, unicodeRange }));
      tell({ leafen: "reads", page, files: [...read], fetched: [...fetched], faces });
      read.clear();
      fetched.clear();
    }, 2000);
  };
  try {
    new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        const name = named(entry.name);
        if (!name || name.startsWith(".leafen/")) continue;
        read.add(name);
        if (entry.initiatorType === "fetch" || entry.initiatorType === "xmlhttprequest") fetched.add(name);
      }
      if (read.size) later();
    }).observe({ type: "resource", buffered: true });
    document.fonts.addEventListener("loadingdone", later);
  } catch {}
  addEventListener("load", () => { whole = true; later(); }, { once: true });
})();
`)

// Wait is the script a page waits with for an answer that takes long: it
// does nothing but come, a moment after it is asked for (Rest).
var Wait = []byte(`dispatchEvent(new CustomEvent("leafen-kept"));
`)

// restsFor is how long Rest has a request wait.
const restsFor = 30 * time.Millisecond

// Rest has the asking for Wait take a moment: a page near its server asked
// for one after another as fast as they came, hundreds in the second a busy
// computer takes to answer it. The first, asked for "now", waits behind
// Handed, which takes that moment itself where it is asked for before the
// page around is (WithAhead): come at once with the script that asks, it
// would find no answer yet.
func Rest(request *http.Request) {
	if request.URL.RawQuery == "now" {
		return
	}
	select {
	case <-time.After(restsFor):
	case <-request.Context().Done():
	}
}
