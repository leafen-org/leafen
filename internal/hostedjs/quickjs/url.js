// URL and URLSearchParams, as the URL Standard has them (url.spec.whatwg.org):
// QuickJS has neither. A name not in ASCII is written in Punycode.
const PORTS = { "http:": "80", "https:": "443", "ws:": "80", "wss:": "443", "ftp:": "21", "file:": "" };
const { utf8, text } = globalThis.hosted;
const bytesOf = (value) => new Uint8Array(utf8(value.toWellFormed()));
const hex = (byte) => "%" + byte.toString(16).toUpperCase().padStart(2, "0");

// What each part of an address writes as %XX beside controls and what isn't ASCII.
const SETS = { fragment: ' "<>`', query: ' "#<>', special: ` "#<>'`, path: ' "#<>?^`{}', userinfo: ' "#<>?^`{}/:;=@[\\]|', opaque: "" };

function encoded(value, set) {
  let out = "";
  for (const char of value) {
    const code = char.codePointAt(0);
    out += code > 0x1f && code < 0x7f && !SETS[set].includes(char) ? char : Array.from(bytesOf(char), hex).join("");
  }
  return out;
}

function decoded(value) {
  if (!value.includes("%")) return value;
  const from = bytesOf(value), to = [];
  for (let at = 0; at < from.length; at += 1) {
    const pair = from[at] === 0x25 ? String.fromCharCode(from[at + 1] ?? 0, from[at + 2] ?? 0) : "";
    if (/^[0-9a-f]{2}$/i.test(pair)) to.push(parseInt(pair, 16)), at += 2;
    else to.push(from[at]);
  }
  return text(new Uint8Array(to).buffer);
}

// punycode writes one label of a name (RFC 3492).
function punycode(label) {
  const points = Array.from(label, (char) => char.codePointAt(0)), basic = points.filter((point) => point < 128);
  let out = String.fromCharCode(...basic), n = 128, delta = 0, bias = 72, done = basic.length;
  if (done) out += "-";
  while (done < points.length) {
    const next = Math.min(...points.filter((point) => point >= n));
    delta += (next - n) * (done + 1);
    n = next;
    for (const point of points) {
      if (point < n) delta += 1;
      if (point !== n) continue;
      let q = delta;
      for (let k = 36; ; k += 36) {
        const least = k <= bias ? 1 : k >= bias + 26 ? 26 : k - bias;
        const digit = q < least ? q : least + (q - least) % (36 - least);
        out += String.fromCharCode(digit < 26 ? digit + 97 : digit + 22);
        if (q < least) break;
        q = Math.floor((q - least) / (36 - least));
      }
      let k = 0;
      delta = done === basic.length ? Math.floor(delta / 700) : delta >> 1;
      for (delta += Math.floor(delta / (done + 1)); delta > 455; k += 36) delta = Math.floor(delta / 35);
      bias = k + Math.floor(36 * delta / (delta + 38));
      delta = 0;
      done += 1;
    }
    delta += 1;
    n += 1;
  }
  return "xn--" + out;
}

function ipv4(host) {
  const parts = host.split(".");
  if (parts.at(-1) === "" && parts.length > 1) parts.pop();
  if (!/^(0x[0-9a-f]*|[0-9]+)$/i.test(parts.at(-1))) return undefined;
  const numbers = parts.map((part) => /^0x[0-9a-f]*$/i.test(part) ? parseInt(part.slice(2) || "0", 16)
    : /^0[0-7]+$/.test(part) ? parseInt(part, 8) : /^(0|[1-9][0-9]*)$/.test(part) ? Number(part) : NaN);
  const last = numbers.pop();
  if (parts.length > 4 || numbers.some((number) => !(number < 256)) || !(last < 256 ** (4 - numbers.length))) return null;
  let value = last;
  numbers.forEach((number, index) => { value += number * 256 ** (3 - index); });
  return [24, 16, 8, 0].map((shift) => Math.floor(value / 2 ** shift) % 256).join(".");
}

function ipv6(host) {
  const four = /^(.*:)(\d+\.\d+\.\d+\.\d+)$/.exec(host);
  if (four) {
    const bytes = four[2].split(".").map(Number);
    if (bytes.some((byte, index) => byte > 255 || String(byte) !== four[2].split(".")[index])) return null;
    host = four[1] + (bytes[0] * 256 + bytes[1]).toString(16) + ":" + (bytes[2] * 256 + bytes[3]).toString(16);
  }
  const halves = host.split("::");
  if (halves.length > 2) return null;
  const [head, tail = []] = halves.map((half) => half ? half.split(":") : []);
  const missing = 8 - head.length - tail.length;
  if (halves.length === 2 ? missing < 1 : missing !== 0) return null;
  const pieces = [...head, ...Array(halves.length === 2 ? missing : 0).fill("0"), ...tail];
  if (pieces.some((piece) => !/^[0-9a-f]{1,4}$/i.test(piece))) return null;
  const numbers = pieces.map((piece) => parseInt(piece, 16));
  let best = { at: -1, length: 1 };
  for (let at = 0; at < 8; at += 1) {
    let length = 0;
    while (numbers[at + length] === 0) length += 1;
    if (length > best.length) best = { at, length };
  }
  const said = (list) => list.map((number) => number.toString(16)).join(":");
  return "[" + (best.at < 0 ? said(numbers) : said(numbers.slice(0, best.at)) + "::" + said(numbers.slice(best.at + best.length))) + "]";
}

// hostOf is a host as an address holds it, null where it can't be one.
function hostOf(given, special) {
  if (given.startsWith("[")) return given.endsWith("]") ? ipv6(given.slice(1, -1)) : null;
  if (!special) return /[\0\t\n\r #/:<>?@[\\\]^|]/.test(given) ? null : encoded(given, "opaque");
  let host = decoded(given).normalize("NFKC").toLowerCase().normalize("NFKC").replace(/[。．｡]/g, ".").replace(/[­​⁠﻿]/g, "");
  if (host.includes("\ufffd")) return null;
  host = host.split(".").map((label) => /[^\0-\x7f]/.test(label) ? punycode(label) : label).join(".");
  if (!host || /[\0-\x20"#%/:<>?@[\\\]^`{|}\x7f]/.test(host)) return null;
  const four = ipv4(host);
  return four === undefined ? host : four;
}

const driveLetter = (part) => /^[a-z][:|]$/i.test(part);

// pathOf joins a path to the parts before it, "." and ".." taken.
function pathOf(given, record, before) {
  const special = record.protocol in PORTS, parts = [...before];
  const pieces = given.split(special ? /[\\/]/ : "/");
  pieces.forEach((piece, index) => {
    const last = index === pieces.length - 1, plain = piece.replace(/%2e/gi, ".");
    if (plain === "..") {
      if (!(record.protocol === "file:" && parts.length === 1 && driveLetter(parts[0]))) parts.pop();
      if (last) parts.push("");
    } else if (plain === ".") {
      if (last) parts.push("");
    } else {
      parts.push(record.protocol === "file:" && !parts.length && driveLetter(piece) ? piece[0] + ":" : encoded(piece, "path"));
    }
  });
  return parts;
}

const copied = (record) => ({ ...record, path: Array.isArray(record.path) ? [...record.path] : record.path });

// parsed reads an address, against a base where it names no scheme; null for one that isn't one.
function parsed(given, base) {
  let rest = given.replace(/^[\0-\x20]+|[\0-\x20]+$/g, "").replace(/[\t\n\r]/g, "");
  const fragment = rest.indexOf("#");
  const hash = fragment < 0 ? null : encoded(rest.slice(fragment + 1), "fragment");
  if (fragment >= 0) rest = rest.slice(0, fragment);
  const scheme = /^[a-z][a-z0-9+.-]*:/i.exec(rest)?.[0].toLowerCase();
  let record = { protocol: scheme, username: "", password: "", host: null, port: "", path: [], query: null, hash };
  if (scheme) rest = rest.slice(scheme.length);
  else if (!base) return null;
  const protocol = scheme ?? base.protocol, special = protocol in PORTS;
  const slash = special ? /[\\/]/ : /\//;
  let query = rest.indexOf("?");
  if (scheme && !special && !rest.startsWith("/")) {
    // An address with no host or parts: mailto:…, data:…
    record.path = encoded(query < 0 ? rest : rest.slice(0, query), "opaque");
    if (query >= 0) record.query = encoded(rest.slice(query + 1), "query");
    else if (hash === null) record.path = record.path.replace(/ +$/, "");
    return record;
  }
  if (query >= 0) record.query = encoded(rest.slice(query + 1), special ? "special" : "query"), rest = rest.slice(0, query);
  const relative = !scheme || (special && scheme === base?.protocol && scheme !== "file:" && !rest.startsWith("//"));
  if (relative && typeof base.path === "string") {
    if (rest || record.query !== null || hash === null) return null;
    return { ...copied(base), hash };
  }
  let authority = null;
  if (special && protocol !== "file:" && !relative) authority = rest.replace(/^[\\/]*/, "");
  else if (slash.test(rest[0] ?? "") && slash.test(rest[1] ?? "")) authority = rest.slice(2);
  record.protocol = protocol;
  if (authority === null) {
    const from = relative || protocol === "file:" && base?.protocol === "file:" ? base : null;
    if (from) Object.assign(record, { username: from.username, password: from.password, host: from.host, port: from.port });
    else if (protocol === "file:") record.host = "";
    if (!rest && from) {
      record.path = [...from.path];
      if (record.query === null) record.query = from.query;
    } else if (slash.test(rest[0] ?? "")) {
      const drive = protocol === "file:" && from && driveLetter(from.path[0] ?? "") && !driveLetter(rest.slice(1).split(slash)[0]) ? [from.path[0]] : [];
      record.path = pathOf(rest.slice(1), record, drive);
    } else if (rest) record.path = pathOf(rest, record, from && !(protocol === "file:" && driveLetter(rest.split(slash)[0])) ? from.path.slice(0, -1) : []);
    if (special && !record.path.length) record.path = [""];
    return record;
  }
  const end = authority.search(slash);
  let place = end < 0 ? authority : authority.slice(0, end);
  rest = end < 0 ? "" : authority.slice(end);
  if (protocol === "file:") {
    if (driveLetter(place)) return { ...record, host: "", path: pathOf(authority, record, []) };
    record.host = place ? hostOf(place, true) : "";
    if (record.host === null) return null;
    if (record.host === "localhost") record.host = "";
  } else {
    const at = place.lastIndexOf("@");
    if (at >= 0) {
      const [name, ...secret] = place.slice(0, at).split(":");
      record.username = encoded(name, "userinfo");
      record.password = encoded(secret.join(":"), "userinfo");
      place = place.slice(at + 1);
      if (!place) return null;
    }
    const port = /:([0-9]*)$/.exec(place);
    if (port) place = place.slice(0, port.index);
    if (!place && (special || port || at >= 0)) return null;
    record.host = place ? hostOf(place, special) : "";
    if (record.host === null || Number(port?.[1] ?? 0) > 65535) return null;
    record.port = port?.[1] ? String(Number(port[1])) : "";
    if (record.port === PORTS[protocol]) record.port = "";
  }
  if (rest) record.path = pathOf(rest.slice(1), record, []);
  else if (special) record.path = [""];
  return record;
}

const pathText = (record) => typeof record.path === "string" ? record.path : record.path.map((part) => "/" + part).join("");

function written(record) {
  let out = record.protocol;
  if (record.host !== null) {
    out += "//";
    if (record.username || record.password) out += record.username + (record.password ? ":" + record.password : "") + "@";
    out += record.host + (record.port ? ":" + record.port : "");
  } else if (Array.isArray(record.path) && record.path.length > 1 && record.path[0] === "") out += "/.";
  return out + pathText(record) + (record.query === null ? "" : "?" + record.query) + (record.hash === null ? "" : "#" + record.hash);
}

const formEncoded = (value) => {
  let out = "";
  for (const byte of bytesOf(value)) {
    const char = String.fromCharCode(byte);
    out += byte === 0x20 ? "+" : /[A-Za-z0-9*\-._]/.test(char) ? char : hex(byte);
  }
  return out;
};
const formDecoded = (value) => decoded(value.replaceAll("+", " "));
const readForm = (given) => given.split("&").filter(Boolean).map((each) => {
  const at = each.indexOf("=");
  return at < 0 ? [formDecoded(each), ""] : [formDecoded(each.slice(0, at)), formDecoded(each.slice(at + 1))];
});

// A URL's parameters and the URL that hears their changes, and the URL's
// way to read them anew as its search changes.
const changes = new WeakMap();
let reread;

export class URLSearchParams {
  #list = [];
  static { reread = (params, query) => { params.#list = readForm(query); }; }
  constructor(init = "") {
    if (typeof init === "object" && init !== null && typeof init[Symbol.iterator] === "function") {
      for (const pair of init) {
        const [name, value, ...more] = pair;
        if (value === undefined || more.length) throw new TypeError("Each of URLSearchParams' pairs is a name and a value");
        this.#list.push([String(name), String(value)]);
      }
    } else if (typeof init === "object" && init !== null) this.#list = Object.entries(init).map(([name, value]) => [name, String(value)]);
    else this.#list = readForm(String(init).replace(/^\?/, ""));
  }
  #changed() { changes.get(this)?.(this.toString()); }
  get size() { return this.#list.length; }
  append(name, value) { this.#list.push([String(name), String(value)]); this.#changed(); }
  delete(name, value) {
    this.#list = this.#list.filter((each) => each[0] !== String(name) || value !== undefined && each[1] !== String(value));
    this.#changed();
  }
  get(name) { return this.#list.find((each) => each[0] === String(name))?.[1] ?? null; }
  getAll(name) { return this.#list.filter((each) => each[0] === String(name)).map((each) => each[1]); }
  has(name, value) { return this.#list.some((each) => each[0] === String(name) && (value === undefined || each[1] === String(value))); }
  set(name, value) {
    const at = this.#list.findIndex((each) => each[0] === String(name));
    if (at < 0) this.#list.push([String(name), String(value)]);
    else this.#list = this.#list.filter((each, index) => index <= at || each[0] !== String(name)).map((each, index) => index === at ? [each[0], String(value)] : each);
    this.#changed();
  }
  sort() { this.#list.sort((one, other) => one[0] < other[0] ? -1 : one[0] > other[0] ? 1 : 0); this.#changed(); }
  forEach(each, self) { for (const [name, value] of this) each.call(self, value, name, this); }
  *entries() { for (let at = 0; at < this.#list.length; at += 1) yield [...this.#list[at]]; }
  *keys() { for (const [name] of this.entries()) yield name; }
  *values() { for (const [, value] of this.entries()) yield value; }
  [Symbol.iterator]() { return this.entries(); }
  toString() { return this.#list.map((pair) => pair.map(formEncoded).join("=")).join("&"); }
  get [Symbol.toStringTag]() { return "URLSearchParams"; }
}

export class URL {
  #record;
  #params;
  constructor(given, base) {
    const from = base === undefined ? undefined : parsed(String(base));
    const record = from === null ? null : parsed(String(given), from);
    if (!record) throw new TypeError(`Invalid URL: '${given}'` + (base === undefined ? "" : ` with base '${base}'`));
    this.#record = record;
  }
  static canParse(given, base) { return URL.parse(given, base) !== null; }
  static parse(given, base) { try { return new URL(given, base); } catch { return null; } }
  // A part given anew is read in its place; one that can't be there leaves the address as it was.
  #read(change) {
    const next = copied(this.#record);
    change(next);
    const record = parsed(written(next));
    if (record) this.#record = record;
  }
  get href() { return written(this.#record); }
  set href(value) { this.#record = new URL(value).#record; this.#follow(); }
  get origin() {
    const { protocol, host, port, path } = this.#record;
    if (protocol === "blob:") return URL.parse(path)?.protocol.startsWith("http") ? new URL(path).origin : "null";
    return protocol in PORTS && protocol !== "file:" ? `${protocol}//${host}${port ? ":" + port : ""}` : "null";
  }
  get protocol() { return this.#record.protocol; }
  set protocol(value) {
    const scheme = /^[a-z][a-z0-9+.-]*/i.exec(String(value))?.[0].toLowerCase() + ":";
    if (scheme in PORTS === this.#record.protocol in PORTS) this.#read((next) => { next.protocol = scheme; });
  }
  get username() { return this.#record.username; }
  set username(value) { if (this.#record.host) this.#record.username = encoded(String(value), "userinfo"); }
  get password() { return this.#record.password; }
  set password(value) { if (this.#record.host) this.#record.password = encoded(String(value), "userinfo"); }
  get host() { const { host, port } = this.#record; return (host ?? "") + (port ? ":" + port : ""); }
  set host(value) {
    const [, host, port] = /^(\[[^\]]*\]|[^:/?#\\]*)(?::([0-9]*))?/.exec(String(value));
    if (host && Array.isArray(this.#record.path)) this.#read((next) => { next.host = host; if (port) next.port = port; });
  }
  get hostname() { return this.#record.host ?? ""; }
  set hostname(value) {
    const host = /^(\[[^\]]*\]|[^:/?#\\]*)(?!:)/.exec(String(value))?.[0];
    if (host && !String(value).startsWith(":", host.length) && Array.isArray(this.#record.path)) this.#read((next) => { next.host = host; });
  }
  get port() { return this.#record.port; }
  set port(value) {
    const port = /^[0-9]*/.exec(String(value))[0];
    if (this.#record.host && (port || value === "")) this.#read((next) => { next.port = port; });
  }
  get pathname() { return pathText(this.#record); }
  set pathname(value) {
    if (Array.isArray(this.#record.path)) this.#record.path = pathOf(String(value).replace(this.#record.protocol in PORTS ? /^[\\/]/ : /^\//, ""), this.#record, []);
  }
  get search() { return this.#record.query ? "?" + this.#record.query : ""; }
  set search(value) {
    this.#record.query = value === "" ? null : encoded(String(value).replace(/^\?/, ""), this.#record.protocol in PORTS ? "special" : "query");
    this.#follow();
  }
  get hash() { return this.#record.hash ? "#" + this.#record.hash : ""; }
  set hash(value) { this.#record.hash = value === "" ? null : encoded(String(value).replace(/^#/, ""), "fragment"); }
  get searchParams() {
    if (!this.#params) {
      this.#params = new URLSearchParams();
      reread(this.#params, this.#record.query ?? "");
      changes.set(this.#params, (query) => { this.#record.query = query || null; });
    }
    return this.#params;
  }
  #follow() { if (this.#params) reread(this.#params, this.#record.query ?? ""); }
  toString() { return this.href; }
  toJSON() { return this.href; }
  get [Symbol.toStringTag]() { return "URL"; }
}
