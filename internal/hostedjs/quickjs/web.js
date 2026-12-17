// What code finds of the web in this engine, beside the language itself:
// fetch and its Request, Response and Headers, URL, text encoding, timers,
// abort signals, console, structuredClone and crypto's random numbers,
// digests and HMAC. Everything outside goes through one host function, ask
// (hosted.c); nothing else is here, and what isn't, isn't defined — a name
// used all the same says so ("FormData is not defined").
import { URL, URLSearchParams } from "hosted:url";

const { hosted } = globalThis, { ask, random, utf8, text } = hosted;
delete globalThis.hosted;

// A question for the host: what is asked and any bytes with it. A refusal throws.
function tell(asked, body) {
  const [head, bytes] = ask(JSON.stringify(asked), body);
  const answer = JSON.parse(head);
  if (answer.refused) throw new Error(answer.refused);
  return [answer, bytes];
}

const missing = (name) => { throw new DOMException(`${name} isn't available here`, "NotSupportedError"); };
const define = (names) => {
  for (const [name, value] of Object.entries(names)) Object.defineProperty(globalThis, name, { value, writable: true, configurable: true, enumerable: false });
};

// Bytes

// bufferOf is an ArrayBuffer of a buffer's or a view's bytes alone; undefined for anything else.
function bufferOf(value) {
  if (value instanceof ArrayBuffer) return value;
  if (ArrayBuffer.isView(value)) return value.buffer.slice(value.byteOffset, value.byteOffset + value.byteLength);
  return undefined;
}

class TextEncoder {
  get encoding() { return "utf-8"; }
  encode(value = "") { return new Uint8Array(utf8(String(value).toWellFormed())); }
  encodeInto(value, into) {
    let read = 0, written = 0;
    for (const char of String(value)) {
      const bytes = this.encode(char);
      if (written + bytes.length > into.length) break;
      into.set(bytes, written);
      read += char.length;
      written += bytes.length;
    }
    return { read, written };
  }
}

class TextDecoder {
  #fatal;
  #keepsMark;
  #left = [];
  constructor(label = "utf-8", { fatal = false, ignoreBOM = false } = {}) {
    if (!/^\s*(unicode-1-1-utf-8|unicode11utf8|unicode20utf8|utf-?8|x-unicode20utf8)\s*$/i.test(label)) throw new RangeError(`TextDecoder reads utf-8 here, not ${label}`);
    this.#fatal = Boolean(fatal);
    this.#keepsMark = Boolean(ignoreBOM);
  }
  get encoding() { return "utf-8"; }
  get fatal() { return this.#fatal; }
  get ignoreBOM() { return this.#keepsMark; }
  decode(input, { stream = false } = {}) {
    let bytes = new Uint8Array(input === undefined ? 0 : bufferOf(input) ?? (() => { throw new TypeError("TextDecoder decodes a buffer or a view of one"); })());
    if (this.#left.length) bytes = new Uint8Array([...this.#left, ...bytes]);
    this.#left = [];
    if (stream) {
      // A character cut at the end waits for the rest of it.
      let start = bytes.length - 1;
      while (start > bytes.length - 4 && start >= 0 && (bytes[start] & 0xc0) === 0x80) start -= 1;
      const size = bytes[start] >= 0xf0 ? 4 : bytes[start] >= 0xe0 ? 3 : bytes[start] >= 0xc0 ? 2 : 1;
      if (start >= 0 && start + size > bytes.length) {
        this.#left = [...bytes.slice(start)];
        bytes = bytes.slice(0, start);
      }
    }
    const read = text(bufferOf(bytes));
    if (this.#fatal) {
      const again = new Uint8Array(utf8(read));
      if (again.length !== bytes.length || again.some((byte, at) => byte !== bytes[at])) throw new TypeError("The encoded data was not valid");
    }
    return !this.#keepsMark && read.startsWith("﻿") ? read.slice(1) : read;
  }
}

// Timers: an answer asked for and a time set are both waited for in turn.

const timers = new Map();
const started = new Map();
let last = 0;

// The host takes MOST requests at once, of which one larger than SMALL, until
// their answers are taken (outside.go, atOnce and small); the others wait
// here, each with how to fail it.
const MOST = 8, SMALL = 2 ** 20;
const waiting = [], sent = new Map();

function send() {
  while (waiting.length && sent.size < MOST) {
    const { asked, body, fail } = waiting[0], large = body?.byteLength > SMALL;
    if (large && [...sent.values()].includes(true)) return;
    waiting.shift();
    try {
      tell(asked, body);
      sent.set(asked.id, large);
    } catch (error) {
      fail(error);
    }
  }
}

function timer(run, after, again, values) {
  if (typeof run !== "function") throw new TypeError("A timer runs a function");
  last += 1;
  const every = Math.max(0, Math.min(Number(after) || 0, 2 ** 31 - 1));
  timers.set(last, { at: performance.now() + every, every: again ? Math.max(1, every) : undefined, run, values });
  return last;
}

const unheard = new Map();

// The engine tells lost of each promise that failed unheard, and of one heard after all.
hosted.lost = (promise, reason, handled) => {
  if (handled) unheard.delete(promise);
  else unheard.set(promise, reason);
};

// A promise that failed unheard ends the run as an error thrown does.
hosted.ended = () => {
  for (const reason of unheard.values()) throw reason;
};

// With nothing left to do now, turn runs the timer due or takes the next
// answer, waiting for it; false where neither will come.
hosted.turn = () => {
  hosted.ended();
  let next;
  for (const [id, each] of timers) if (!next || each.at < next.at) next = { id, ...each };
  const now = performance.now();
  if (next && next.at <= now) {
    if (next.every === undefined) timers.delete(next.id);
    else timers.get(next.id).at = now + next.every;
    next.run(...next.values);
    return true;
  }
  if (!next && !started.size) return false;
  const [answer, body] = tell({ op: "wait", ms: next ? Math.ceil(next.at - now) : -1 });
  if (answer.id) {
    sent.delete(answer.id);
    if (!answer.gone) started.get(answer.id)?.(answer, body);
    send();
  }
  return true;
};

// Events, as abort signals need them

class Event {
  constructor(type, init = {}) { this.type = String(type); this.cancelable = Boolean(init.cancelable); this.defaultPrevented = false; this.target = null; }
  preventDefault() { if (this.cancelable) this.defaultPrevented = true; }
}

class EventTarget {
  #heard = [];
  addEventListener(type, run, options = {}) {
    if (run && !this.#heard.some((each) => each.type === type && each.run === run)) this.#heard.push({ type, run, once: Boolean(options?.once) });
  }
  removeEventListener(type, run) { this.#heard = this.#heard.filter((each) => each.type !== type || each.run !== run); }
  dispatchEvent(event) {
    event.target = this;
    const all = this.#heard.filter((each) => each.type === event.type);
    this.#heard = this.#heard.filter((each) => each.type !== event.type || !each.once);
    this[`on${event.type}`]?.(event);
    for (const { run } of all) typeof run === "function" ? run.call(this, event) : run.handleEvent(event);
    return !event.defaultPrevented;
  }
}

let aborts;
class AbortSignal extends EventTarget {
  #reason;
  onabort = null;
  static { aborts = (signal, reason = new DOMException("This operation was aborted", "AbortError")) => {
    if (signal.aborted) return;
    signal.#reason = reason;
    signal.dispatchEvent(new Event("abort"));
  }; }
  get aborted() { return this.#reason !== undefined; }
  get reason() { return this.#reason; }
  throwIfAborted() { if (this.aborted) throw this.#reason; }
  static abort(reason) { const signal = new AbortSignal(); aborts(signal, reason); return signal; }
  static timeout(ms) {
    const signal = new AbortSignal();
    timer(() => aborts(signal, new DOMException("The operation timed out", "TimeoutError")), ms, false, []);
    return signal;
  }
  static any(signals) {
    const signal = new AbortSignal();
    for (const each of signals) {
      if (each.aborted) aborts(signal, each.reason);
      else each.addEventListener("abort", () => aborts(signal, each.reason), { once: true });
    }
    return signal;
  }
}

class AbortController {
  signal = new AbortSignal();
  abort(reason) { aborts(this.signal, reason); }
}

// fetch

const named = (name) => {
  if (!/^[!#$%&'*+\-.^_`|~0-9a-z]+$/i.test(name)) throw new TypeError(`Invalid header name: '${name}'`);
  return String(name).toLowerCase();
};
const valued = (value) => {
  const said = String(value).replace(/^[\t\n\r ]+|[\t\n\r ]+$/g, "");
  if (/[\0\r\n]/.test(said)) throw new TypeError("Invalid header value");
  return said;
};

class Headers {
  #list = [];
  constructor(init = []) {
    if (init === null || typeof init !== "object") throw new TypeError("Headers are given as an object, pairs or Headers");
    for (const [name, value] of typeof init[Symbol.iterator] === "function" ? init : Object.entries(init)) this.append(name, value);
  }
  append(name, value) { this.#list.push([named(name), valued(value)]); }
  delete(name) { this.#list = this.#list.filter((each) => each[0] !== named(name)); }
  get(name) { const all = this.#list.filter((each) => each[0] === named(name)); return all.length ? all.map((each) => each[1]).join(", ") : null; }
  getSetCookie() { return this.#list.filter((each) => each[0] === "set-cookie").map((each) => each[1]); }
  has(name) { return this.#list.some((each) => each[0] === named(name)); }
  set(name, value) { this.delete(name); this.append(name, value); }
  forEach(each, self) { for (const [name, value] of this) each.call(self, value, name, this); }
  *entries() {
    for (const name of [...new Set(this.#list.map((each) => each[0]))].sort()) {
      if (name === "set-cookie") for (const value of this.getSetCookie()) yield [name, value];
      else yield [name, this.get(name)];
    }
  }
  *keys() { for (const [name] of this.entries()) yield name; }
  *values() { for (const [, value] of this.entries()) yield value; }
  [Symbol.iterator]() { return this.entries(); }
  get [Symbol.toStringTag]() { return "Headers"; }
}

// Bytes no one else holds: a body takes them as they are, where it copies any other.
class Own { constructor(bytes) { this.bytes = bytes; } }

// bodyOf is a body's bytes and the type it goes as unless its headers say one.
function bodyOf(value) {
  if (value === undefined || value === null) return [undefined];
  if (value instanceof Own) return [value.bytes];
  if (value instanceof ArrayBuffer) return [value.slice(0)];
  if (ArrayBuffer.isView(value)) return [bufferOf(value)];
  if (value instanceof URLSearchParams) return [utf8(value.toString()), "application/x-www-form-urlencoded;charset=UTF-8"];
  if (typeof value === "object" && (typeof value.getReader === "function" || Symbol.asyncIterator in value)) missing("A stream as a body");
  return [utf8(String(value).toWellFormed()), "text/plain;charset=UTF-8"];
}

// What Request and Response read of their bytes, once; taken is a body's
// bytes as they are, for a request made of it or for fetch, which it then
// counts as read by.
let taken;
class Body {
  #bytes;
  #used = false;
  static { taken = (body, keeps = false) => { body.#used ||= !keeps && body.#bytes !== undefined; return body.#bytes; }; }
  constructor(value, headers) {
    const [bytes, type] = value instanceof Body ? [value.#bytes] : bodyOf(value);
    this.#bytes = bytes;
    if (type && !headers.has("content-type")) headers.set("content-type", type);
  }
  get bodyUsed() { return this.#used; }
  get body() { return this.#bytes === undefined ? null : missing(`${this.constructor.name}.body, a stream,`); }
  async arrayBuffer() {
    if (this.#used) throw new TypeError("The body was already read");
    this.#used = this.#bytes !== undefined;
    return this.#bytes?.slice(0) ?? new ArrayBuffer(0);
  }
  async bytes() { return new Uint8Array(await this.arrayBuffer()); }
  async text() { return new TextDecoder().decode(await this.arrayBuffer()); }
  async json() { return JSON.parse(await this.text()); }
  async blob() { missing(`${this.constructor.name}.blob`); }
  async formData() { missing(`${this.constructor.name}.formData`); }
}

class Request extends Body {
  constructor(input, init = {}) {
    const from = input instanceof Request ? input : undefined;
    const headers = new Headers(init.headers ?? from?.headers);
    const method = String(init.method ?? from?.method ?? "GET"), upper = method.toUpperCase();
    if (!/^[!#$%&'*+\-.^_`|~0-9a-z]+$/i.test(method)) throw new TypeError(`Invalid method: '${method}'`);
    if (from?.bodyUsed && init.body === undefined) throw new TypeError("The request's body was already read");
    const body = init.body ?? (from && new Own(taken(from)));
    if ((upper === "GET" || upper === "HEAD") && (init.body instanceof Own ? init.body.bytes : init.body ?? undefined) !== undefined) throw new TypeError(`A ${upper} request has no body`);
    super(body, headers);
    const url = new URL(from ? from.url : String(input));
    if (url.username || url.password) throw new TypeError("A request's address holds no name or password");
    const redirect = init.redirect ?? from?.redirect ?? "follow";
    if (redirect !== "follow") missing(`fetch's redirect: "${redirect}"`);
    this.url = url.href;
    this.method = ["DELETE", "GET", "HEAD", "OPTIONS", "POST", "PUT"].includes(upper) ? upper : method;
    this.headers = headers;
    this.redirect = redirect;
    this.signal = init.signal ?? from?.signal ?? new AbortSignal();
  }
  clone() {
    if (this.bodyUsed) throw new TypeError("The body was already read");
    return new Request(this.url, { ...this, body: new Own(taken(this, true)) });
  }
}

class Response extends Body {
  constructor(body, { status = 200, statusText = "", headers } = {}) {
    if (!(status >= 200 && status <= 599)) throw new RangeError(`A response's status is 200 to 599, not ${status}`);
    const own = new Headers(headers);
    super(body, own);
    Object.assign(this, { status: Number(status), statusText: String(statusText), headers: own, type: "default", url: "", redirected: false });
  }
  get ok() { return this.status >= 200 && this.status < 300; }
  clone() {
    if (this.bodyUsed) throw new TypeError("The body was already read");
    const { type, url, redirected } = this;
    return Object.assign(new Response(this, this), { type, url, redirected });
  }
  static json(value, init = {}) {
    const headers = new Headers(init.headers);
    if (!headers.has("content-type")) headers.set("content-type", "application/json");
    return new Response(JSON.stringify(value), { ...init, headers });
  }
}

async function fetch(input, init) {
  const request = new Request(input, init);
  const { signal, method, url } = request;
  signal.throwIfAborted();
  const body = taken(request);
  last += 1;
  const id = last;
  return new Promise((resolve, reject) => {
    const stop = () => {
      if (!started.delete(id)) return;
      if (sent.has(id)) tell({ op: "abort", id });
      else waiting.splice(waiting.findIndex((each) => each.asked.id === id), 1);
      reject(signal.reason);
    };
    signal.addEventListener("abort", stop, { once: true });
    started.set(id, (answer, bytes) => {
      started.delete(id);
      signal.removeEventListener("abort", stop);
      if (answer.error) return reject(new TypeError(answer.error));
      const empty = method === "HEAD" || [204, 205, 304].includes(answer.status);
      const response = new Response(empty ? null : new Own(bytes), answer);
      resolve(Object.assign(response, { type: "basic", url: answer.url, redirected: answer.url !== url }));
    });
    waiting.push({
      asked: { op: "fetch", id, method, url, headers: [...request.headers] }, body: body?.byteLength ? body : undefined,
      fail: (error) => { started.delete(id); signal.removeEventListener("abort", stop); reject(error); },
    });
    send();
  });
}

// console: each call is a line of the run's log

function said(value, held = [], deep = 0) {
  if (typeof value === "string") return held.length ? JSON.stringify(value) : value;
  if (typeof value === "bigint") return `${value}n`;
  if (typeof value === "function") return `[Function: ${value.name || "(anonymous)"}]`;
  if (typeof value !== "object" || value === null) return Object.is(value, -0) ? "-0" : String(value);
  if (value instanceof Error) return value.stack ? `${value}\n${value.stack}`.trimEnd() : String(value);
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? "Invalid Date" : value.toISOString();
  if (value instanceof RegExp || value instanceof URL || value instanceof URLSearchParams) return String(value);
  if (held.includes(value)) return "[Circular]";
  if (deep > 4) return Array.isArray(value) ? "[Array]" : "[Object]";
  const within = [...held, value], each = (item) => said(item, within, deep + 1), most = (list) => list.length > 100 ? [...list.slice(0, 100), `… ${list.length - 100} more`] : list;
  if (Array.isArray(value)) return `[${most(value.slice(0, 101).map(each)).join(", ")}]`;
  if (ArrayBuffer.isView(value) || value instanceof ArrayBuffer) return `${value.constructor.name}(${value.byteLength} bytes)`;
  if (value instanceof Map) return `Map(${value.size}) {${most([...value].map(([key, item]) => `${each(key)} => ${each(item)}`)).join(", ")}}`;
  if (value instanceof Set) return `Set(${value.size}) {${most([...value].map(each)).join(", ")}}`;
  const name = value.constructor?.name, entries = value instanceof Headers ? [...value] : Object.entries(value);
  return `${name && name !== "Object" ? `${name} ` : ""}{${most(entries.map(([key, item]) => `${/^[a-z_$][\w$]*$/i.test(key) ? key : JSON.stringify(key)}: ${each(item)}`)).join(", ")}}`;
}

// A first text's %s, %d, %i, %f, %j, %o, %O and %c take the values after it.
function sentence(values) {
  let at = 1;
  const first = typeof values[0] !== "string" ? undefined : values[0].replace(/%([sdifjoOc%])/g, (whole, kind) => {
    if (kind === "%") return "%";
    if (at >= values.length) return whole;
    const value = values[at++];
    return kind === "c" ? "" : kind === "i" ? String(Math.trunc(Number(value))) : kind === "d" || kind === "f" ? String(Number(value)) : kind === "j" ? JSON.stringify(value) : said(value);
  });
  return (first === undefined ? values : [first, ...values.slice(at)]).map((value) => said(value)).join(" ");
}

const line = (level) => (...values) => { tell({ op: "log", level, text: sentence(values) }); };
const counts = new Map(), times = new Map();
const console = {
  log: line("info"), info: line("info"), debug: line("debug"), warn: line("warn"), error: line("error"), dir: (value) => console.log(value), table: (value) => console.log(value),
  trace: (...values) => console.debug(...values, `\n${new Error().stack}`),
  assert: (holds, ...values) => { if (!holds) console.error("Assertion failed", ...values); },
  group: (...values) => { if (values.length) console.log(...values); }, groupCollapsed: (...values) => console.group(...values), groupEnd: () => undefined,
  count: (name = "default") => { counts.set(name, (counts.get(name) ?? 0) + 1); console.log(`${name}: ${counts.get(name)}`); }, countReset: (name = "default") => { counts.delete(name); },
  time: (name = "default") => { times.set(name, performance.now()); },
  timeLog: (name = "default", ...values) => console.log(`${name}: ${Math.round(performance.now() - times.get(name))}ms`, ...values),
  timeEnd: (name = "default") => { console.timeLog(name); times.delete(name); },
};

// structuredClone

function structuredClone(value) {
  const held = new Map();
  const refuse = (what) => { throw new DOMException(`${what} could not be cloned`, "DataCloneError"); };
  const copy = (from) => {
    if (typeof from === "function" || typeof from === "symbol") refuse(String(from));
    if (typeof from !== "object" || from === null) return from;
    if (held.has(from)) return held.get(from);
    const keep = (to) => { held.set(from, to); return to; };
    if (from instanceof Date) return keep(new Date(from));
    if (from instanceof RegExp) return keep(new RegExp(from.source, from.flags));
    if (from instanceof ArrayBuffer) return keep(from.slice(0));
    if (ArrayBuffer.isView(from)) return keep(from instanceof DataView ? new DataView(bufferOf(from)) : new from.constructor(bufferOf(from)));
    if (from instanceof Boolean || from instanceof Number || from instanceof String) return keep(Object(from.valueOf()));
    if (from instanceof Map) { const to = keep(new Map()); for (const [key, item] of from) to.set(copy(key), copy(item)); return to; }
    if (from instanceof Set) { const to = keep(new Set()); for (const item of from) to.add(copy(item)); return to; }
    if (from instanceof Error) {
      const kind = { EvalError, RangeError, ReferenceError, SyntaxError, TypeError, URIError }[from.name] ?? Error;
      const to = keep(new kind(from.message));
      if ("cause" in from) to.cause = copy(from.cause);
      return to;
    }
    if (from instanceof Promise || from instanceof WeakMap || from instanceof WeakSet || from instanceof Body || from instanceof EventTarget) refuse(`#<${from.constructor.name}>`);
    const to = keep(Array.isArray(from) ? new Array(from.length) : {});
    for (const key of Object.keys(from)) to[key] = copy(from[key]);
    return to;
  };
  return copy(value);
}

// crypto

const hashes = { "SHA-1": "SHA-1", "SHA-256": "SHA-256", "SHA-384": "SHA-384", "SHA-512": "SHA-512" };
const hashOf = (given) => hashes[String(given?.name ?? given).toUpperCase()] ?? missing(`The hash ${given?.name ?? given}`);
const given = (value) => bufferOf(value) ?? (() => { throw new TypeError("crypto takes a buffer or a view of one"); })();
const keyed = new WeakMap();
const digest = (hash, data, key) => tell({ op: "digest", hash, ...(key ? { key: Array.from(new Uint8Array(key)) } : {}) }, given(data))[1];
const keyOf = (key, use) => {
  const held = keyed.get(key);
  if (!held || !key.usages.includes(use)) throw new DOMException(`The key isn't one to ${use} with`, "InvalidAccessError");
  return held;
};

class CryptoKey {
  constructor(bytes, hash, extractable, usages) {
    keyed.set(this, { bytes, hash });
    Object.assign(this, { type: "secret", extractable: Boolean(extractable), usages: [...usages], algorithm: { name: "HMAC", hash: { name: hash }, length: bytes.byteLength * 8 } });
  }
}

const hmac = (algorithm) => String(algorithm?.name ?? algorithm).toUpperCase() === "HMAC" || missing(`crypto.subtle with ${algorithm?.name ?? algorithm}`);
const subtle = new Proxy({
  async digest(hash, data) { return digest(hashOf(hash), data); },
  async importKey(format, data, algorithm, extractable, usages) {
    hmac(algorithm);
    if (format !== "raw") missing(`crypto.subtle.importKey of ${format}`);
    return new CryptoKey(given(data).slice(0), hashOf(algorithm.hash), extractable, usages);
  },
  async sign(algorithm, key, data) { hmac(algorithm); const { bytes, hash } = keyOf(key, "sign"); return digest(hash, data, bytes); },
  async verify(algorithm, key, signature, data) {
    hmac(algorithm);
    const { bytes, hash } = keyOf(key, "verify");
    const own = new Uint8Array(digest(hash, data, bytes)), other = new Uint8Array(given(signature));
    let differs = own.length ^ other.length;
    for (let at = 0; at < own.length; at += 1) differs |= own[at] ^ (other[at] ?? 0);
    return differs === 0;
  },
}, { get: (held, name) => name in held || typeof name === "symbol" || name === "then" ? held[name] : () => missing(`crypto.subtle.${name}`) });

const crypto = {
  subtle,
  getRandomValues(view) {
    if (!ArrayBuffer.isView(view) || view.byteLength > 65536) throw new DOMException("getRandomValues fills a view of at most 65536 bytes", "QuotaExceededError");
    const bytes = new ArrayBuffer(view.byteLength);
    random(bytes);
    new Uint8Array(view.buffer, view.byteOffset, view.byteLength).set(new Uint8Array(bytes));
    return view;
  },
  randomUUID() {
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    bytes[6] = bytes[6] & 15 | 64;
    bytes[8] = bytes[8] & 63 | 128;
    return Array.from(bytes, (byte, at) => ([4, 6, 8, 10].includes(at) ? "-" : "") + byte.toString(16).padStart(2, "0")).join("");
  },
};

define({
  URL, URLSearchParams, TextEncoder, TextDecoder, Event, EventTarget, AbortSignal, AbortController, Headers, Request, Response, fetch, console, structuredClone, crypto, CryptoKey,
  setTimeout: (run, after, ...values) => timer(run, after, false, values), setInterval: (run, after, ...values) => timer(run, after, true, values),
  clearTimeout: (id) => { timers.delete(id); }, clearInterval: (id) => { timers.delete(id); },
  queueMicrotask: (run) => { Promise.resolve().then(run); },
});
