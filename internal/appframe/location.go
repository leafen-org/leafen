package appframe

// Location is Leafen's own script that runs first in an app's page, after the
// others: where the person is, the app's page asks of the page around it, never
// of the browser. A browser that lets Leafen's own page know where its person
// is lets every frame that page opens it to, and says nothing — Chrome, once
// someone had shown a page of theirs where they are —, so an app's frame isn't
// let ask it (platform-web/src/frameAllows.ts, web/src/components/apps), and
// the page around asks the person for this app, once, and reads it for the app
// from then on (shared-web/src/appLocation.ts).
//
// An app's own code is as it was: navigator.geolocation takes and gives what
// the browser's does, its position, its error and its codes, and
// navigator.permissions says how it stands. What is asked goes over a channel
// the page hands around it with its first ask, which names each by a number:
//
//	page → around: { ask, watch, options } · { stop } · { gone }
//	around → page: { state } first, and as it changes · { ask, position } · { ask, error }
//
// As the page goes, what it asked ends with it. A page the browser kept as the
// person went elsewhere, and shows again as they come back, asks again for what
// it still follows or waits for.
//
// A page around it that answers nothing — one opened before the server had
// this — is taken for one that can't say where the person is.
var Location = []byte(`// Leafen: where the person is, this app's page asks of the page around it.
(() => {
  if (window.parent === window || !window.Geolocation) return;
  const around = window.parent, asks = new Map(), statuses = new Set();
  let port, state, next = 0;
  let heard, hearing;
  const later = setTimeout.bind(window);
  const like = (kind, values) => {
    const made = Object.create(kind ? kind.prototype : Object.prototype);
    for (const [name, value] of Object.entries(values)) Object.defineProperty(made, name, { value, enumerable: true });
    return made;
  };
  const position = ({ coords, timestamp }) => {
    const plain = { coords: { ...coords }, timestamp };
    const made = like(window.GeolocationPosition, { coords: like(window.GeolocationCoordinates, coords), timestamp });
    Object.defineProperty(made.coords, "toJSON", { value: () => ({ ...plain.coords }) });
    return Object.defineProperty(made, "toJSON", { value: () => plain });
  };
  const failed = ({ code, message }) => like(window.GeolocationPositionError, { code, message });
  const fail = (id, error) => {
    const ask = asks.get(id);
    if (!ask) return;
    if (!ask.watch) asks.delete(id);
    ask.failure?.(failed(error));
  };
  const hear = (told) => {
    if (typeof told.state === "string") {
      const was = state;
      state = told.state;
      heard();
      if (was !== undefined && was !== state) for (const status of statuses) status.dispatchEvent(new Event("change"));
      return;
    }
    if (told.error) return fail(told.ask, told.error);
    const ask = asks.get(told.ask);
    if (!ask || !told.position) return;
    if (!ask.watch) asks.delete(told.ask);
    ask.success(position(told.position));
  };
  // The channel, handed around with the first ask of any kind; done once the page around said how it stands, or won't.
  const reach = () => {
    if (hearing) return hearing;
    hearing = new Promise((done) => { heard = done; });
    const { port1, port2 } = new MessageChannel();
    port = port1;
    port1.onmessage = ({ data }) => hear(data);
    around.postMessage({ leafen: "location" }, "*", [port2]);
    later(() => {
      if (state !== undefined) return;
      state = "denied";
      for (const id of [...asks.keys()]) fail(id, { code: 2, message: "Position unavailable" });
      heard();
    }, 5000);
    addEventListener("pagehide", (event) => { if (event.isTrusted) port1.postMessage({ gone: true }); }, true);
    addEventListener("pageshow", (event) => {
      if (event.isTrusted && event.persisted) for (const [ask, { watch, options }] of asks) port1.postMessage({ ask, watch, options });
    }, true);
    return hearing;
  };
  const wrong = (name, at) => new TypeError("Failed to execute '" + name + "' on 'Geolocation': parameter " + at + " is not of type 'Function'.");
  const asking = (name, watch) => ({ [name](success, failure, options) {
    if (typeof success !== "function") throw wrong(name, 1);
    if (failure !== undefined && failure !== null && typeof failure !== "function") throw wrong(name, 2);
    const id = (next += 1), asked = {};
    for (const each of ["timeout", "maximumAge"]) if (options?.[each] !== undefined) asked[each] = Number(options[each]);
    asked.enableHighAccuracy = Boolean(options?.enableHighAccuracy);
    asks.set(id, { watch, success, failure, options: asked });
    reach();
    port.postMessage({ ask: id, watch, options: asked });
    return watch ? id : undefined;
  } })[name];
  Geolocation.prototype.getCurrentPosition = asking("getCurrentPosition", false);
  Geolocation.prototype.watchPosition = asking("watchPosition", true);
  Geolocation.prototype.clearWatch = function clearWatch(id) {
    if (!asks.get(id)?.watch) return;
    asks.delete(id);
    port.postMessage({ stop: id });
  };
  const query = window.Permissions?.prototype.query;
  if (!query) return;
  Permissions.prototype.query = function (what) {
    if (what?.name !== "geolocation") return query.apply(this, arguments);
    return reach().then(() => {
      const status = new EventTarget();
      if (window.PermissionStatus) Object.setPrototypeOf(status, PermissionStatus.prototype);
      let handler = null;
      Object.defineProperties(status, {
        name: { value: "geolocation", enumerable: true },
        state: { get: () => state, enumerable: true },
        onchange: { get: () => handler, set: (given) => { handler = typeof given === "function" ? given : null; }, enumerable: true },
      });
      status.addEventListener("change", (event) => handler?.call(status, event));
      statuses.add(status);
      return status;
    });
  };
})();
`)
