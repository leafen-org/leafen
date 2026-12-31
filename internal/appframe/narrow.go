package appframe

// Narrow is Leafen's own script that runs before an app's own in the pages of
// one that asks to go outside by itself, at addresses its administrator opened
// to it (network.direct) or by peer connections. A page keeps the policy it
// came with, however long it stays open. So as one of those is shut, the page
// around has this one narrow itself ({ leafen: "narrow", of, rules, direct,
// webrtc }): a policy added to the page holds beside the one it has, and what
// it had open is ended — sockets, streams, requests under way, sound and film,
// peer connections —, as a policy stops only what begins. The pages it frames
// are opened anew, which go by the page's policy as they open. Nothing its
// person wrote in the page itself goes.
//
// It says so once that is done ({ leafen: "narrowed", of, all }), by the name
// it was asked under, which the app's code never hears; all is false where a
// worker the page made runs, which goes by the policy it began with and can't
// be reached from here. The page around opens a screen anew that says so, or
// says nothing in time (platform-web/src/ways.ts): an app whose code keeps
// this one from its work. Everything it goes by is therefore the browser's own,
// held here before the app's code can put its own in their place.
var Narrow = []byte(`// Leafen: what this app's page reaches outside ends here as its administrator shuts it.
(() => {
  const around = window.parent;
  if (around === window) return;
  const { apply, construct, defineProperty, getOwnPropertyDescriptor } = Reflect;
  const by = (own) => (one, ...given) => apply(own, one, given);
  const does = (kind, name) => by(kind.prototype[name]);
  const reads = (kind, name) => by(getOwnPropertyDescriptor(kind.prototype, name).get);
  const page = document, Weak = WeakRef, Address = URL, Refused = DOMException, Plain = Set, text = String, later = setTimeout.bind(window);
  const add = does(Set, "add"), drop = does(Set, "delete"), each = does(Set, "forEach"), alive = does(WeakRef, "deref");
  const create = does(Document, "createElement"), put = does(Node, "appendChild"), before = does(Node, "insertBefore"), take = does(Node, "removeChild");
  const set = does(Element, "setAttribute"), has = does(Element, "hasAttribute"), listens = does(EventTarget, "addEventListener");
  const parent = reads(Node, "parentNode"), next = reads(Node, "nextSibling"), based = reads(Node, "baseURI"), ready = reads(Document, "readyState");
  const head = reads(Document, "head"), root = reads(Document, "documentElement"), hostOf = reads(URL, "host"), kindOf = reads(URL, "protocol");
  const inPage = does(Document, "querySelectorAll"), inShade = does(DocumentFragment, "querySelectorAll"), every = does(NodeList, "forEach");
  const framed = reads(HTMLIFrameElement, "src"), plays = reads(HTMLMediaElement, "currentSrc"), pause = does(HTMLMediaElement, "pause"), load = does(HTMLMediaElement, "load");
  const said = reads(MessageEvent, "data"), from = reads(MessageEvent, "source"), held = does(Event, "stopImmediatePropagation");
  const say = around.postMessage.bind(around), stop = window.stop.bind(window), own = location.host;
  const lines = new Set(), peers = new Set(), workers = new Set(), played = new Set(), shades = new Set();
  const withoutPeers = ` + noPeers + `;
  let peerless = false;

  // Each one the page makes of a kind is known here, under the kind's own name.
  const follow = (name, keep, reading = (given) => given) => {
    const kind = window[name];
    if (typeof kind !== "function") return;
    const known = new Proxy(kind, { __proto__: null, construct(target, given, as) {
      const read = reading(given), one = construct(target, read, as);
      keep(one, read);
      return one;
    } });
    defineProperty(kind.prototype, "constructor", { value: known, writable: true, configurable: true });
    defineProperty(window, name, { value: known, writable: true, configurable: true });
  };
  // An address is read once, so that the one kept here is the one it opened.
  const once = (given) => {
    if (given.length > 0) given[0] = text(given[0]);
    return given;
  };
  for (const name of ["WebSocket", "EventSource", "WebTransport"]) {
    const close = typeof window[name] === "function" && does(window[name], "close");
    follow(name, (one, given) => add(lines, { held: new Weak(one), at: given[0], close }), once);
  }
  const hangUp = typeof RTCPeerConnection === "function" && does(RTCPeerConnection, "close");
  if (hangUp) {
    const same = window.webkitRTCPeerConnection === RTCPeerConnection;
    follow("RTCPeerConnection", (one) => {
      if (!peerless) return add(peers, new Weak(one));
      hangUp(one);
      throw new Refused("This app has no peer connections now.", "NotAllowedError");
    });
    if (same) defineProperty(window, "webkitRTCPeerConnection", { value: RTCPeerConnection, writable: true, configurable: true });
  }
  const Failed = typeof ErrorEvent === "function" ? ErrorEvent : undefined;
  for (const name of ["Worker", "SharedWorker"]) follow(name, (one) => {
    const kept = { held: new Weak(one) };
    add(workers, kept);
    // One the page's policy lets begin nowhere never runs: it hears an error with no line of its code in it.
    listens(one, "error", (event) => { if (event.isTrusted && !(Failed && event instanceof Failed)) drop(workers, kept); });
  });
  // What the page does by a function of the browser's, known here first.
  const beside = (kind, name, knows) => {
    const does = kind.prototype[name];
    kind.prototype[name] = { [name](...given) { return knows(this, () => apply(does, this, given)); } }[name];
  };
  if (typeof Worker === "function") beside(Worker, "terminate", (one, ends) => {
    each(workers, (kept) => { if (alive(kept.held) === one) drop(workers, kept); });
    return ends();
  });
  // A sound played by an element that isn't in the page, and what stands in a shadow of it, are found by no look at the page.
  beside(HTMLMediaElement, "play", (one, plays) => {
    add(played, new Weak(one));
    return plays();
  });
  beside(Element, "attachShadow", (one, makes) => {
    const shade = makes();
    add(shades, new Weak(shade));
    return shade;
  });

  /** Whether an address is outside the server the page came from. */
  const outside = (address) => {
    try {
      const at = new Address(address, based(page)), kind = kindOf(at);
      return kind !== "blob:" && kind !== "data:" && hostOf(at) !== own;
    } catch {
      return false;
    }
  };
  const found = (names) => {
    const all = new Plain(), keep = (one) => add(all, one);
    every(inPage(page, names), keep);
    each(shades, (kept) => { const shade = alive(kept); if (shade) every(inShade(shade, names), keep); });
    return all;
  };

  const narrow = ({ rules, webrtc, direct }) => {
    const policy = create(page, "meta");
    set(policy, "http-equiv", "Content-Security-Policy");
    set(policy, "content", rules);
    put(head(page) ?? put(root(page), create(page, "head")), policy);
    if (webrtc) {
      if (!peerless) withoutPeers();
      peerless = true;
      each(peers, (kept) => { const one = alive(kept); if (one) hangUp(one); });
    }
    // The page's own among them, which came with the policy it had: each comes with the one it has now, and one written in place takes the page's.
    each(found("iframe"), (frame) => {
      const place = parent(frame), after = next(frame), local = has(frame, "srcdoc") || !framed(frame);
      take(place, frame);
      if (!webrtc || !local) before(place, frame, after);
    });
    if (!direct) return true;
    each(lines, (line) => {
      const one = alive(line.held);
      if (one && !outside(line.at)) return;
      if (one) line.close(one);
      drop(lines, line);
    });
    const sounds = found("audio, video");
    each(played, (kept) => { const one = alive(kept); if (one) add(sounds, one); });
    each(sounds, (one) => {
      if (!plays(one) || !outside(plays(one))) return;
      pause(one);
      load(one);
    });
    // Every request under way ends; the page's own are asked for again by whoever asked.
    stop();
    let whole = true;
    each(workers, (kept) => { if (alive(kept.held)) whole = false; });
    return whole;
  };
  let asked = 0;
  listens(window, "message", (event) => {
    if (!event.isTrusted || from(event) !== around) return;
    const message = said(event);
    if (message?.leafen !== "narrow") return;
    held(event);
    const turn = asked += 1;
    const goes = () => {
      if (turn !== asked) return;
      let all = false;
      try { all = narrow(message); } catch {}
      say({ leafen: "narrowed", of: message.of, all }, "*");
    };
    // A page still on its way would be left half there.
    if (ready(page) === "complete") goes();
    else listens(window, "load", () => later(goes), { once: true });
  }, true);
})();
`)
