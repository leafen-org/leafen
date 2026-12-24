// A Word, Excel or PowerPoint file a password keeps shut, opened by it here
// and shut by it again as it is saved. Such a file is a compound file holding
// the document encrypted beside what says how (Office's own document
// encryption, [MS-OFFCRYPTO]: the agile kind Office writes, and the standard
// kind Office 2007 wrote, read and shut as agile again). None of the engines
// can both open and shut one, so it is done for all three in one place, which
// the light view, the editors and a page's files all read by. The password
// goes nowhere from here: neither the server nor anything kept in the
// browser is given it. The ciphers and the hashes are noble's (vendor/), not
// the browser's own, which a server at a plain http address hasn't.

import { script } from "./light-ready.js";
import { cbc, ecb } from "./vendor/noble-ciphers-2.4.0/aes.js";
import { hmac } from "./vendor/noble-hashes-2.4.0/hmac.js";
import { sha1 } from "./vendor/noble-hashes-2.4.0/legacy.js";
import { sha256, sha384, sha512 } from "./vendor/noble-hashes-2.4.0/sha2.js";

/** Why a file kept shut didn't open: `why` says none was given ("asked"), the one given isn't its own ("wrong"), or it is shut in a way not known here ("unknown"). */
export class FileShut extends Error {
  name = "FileShut";
  constructor(why) {
    super(`the file is kept shut (${why})`);
    this.why = why;
  }
}

const hashes = { SHA1: sha1, "SHA-1": sha1, SHA256: sha256, "SHA-256": sha256, SHA384: sha384, "SHA-384": sha384, SHA512: sha512, "SHA-512": sha512 };
const segment = 4096;
// What Office itself shuts some files by, asking nobody: a workbook opened to read only or whose structure is protected,
// and a presentation that is. It opens them by the same without a word.
const unasked = { xlsx: "VelvetSweatshop", pptx: "/01Hannes Ruescher/01" };

const joined = (...parts) => {
  const whole = new Uint8Array(parts.reduce((sum, part) => sum + part.length, 0));
  let at = 0;
  for (const part of parts) (whole.set(part, at), (at += part.length));
  return whole;
};
const number = (value) => new Uint8Array(new Uint32Array([value]).buffer);
/** Cut or filled out to `length`, as the format does a key or a first block. */
const fitted = (bytes, length, filler = 0x36) => (bytes.length >= length ? bytes.slice(0, length) : joined(bytes, new Uint8Array(length - bytes.length).fill(filler)));
const same = (a, b) => a.length === b.length && a.every((byte, at) => byte === b[at]);
const hex = (text) => Uint8Array.from(text.match(/../gu), (pair) => parseInt(pair, 16));
const base64 = (text) => Uint8Array.from(atob(text), (letter) => letter.charCodeAt(0));
const asBase64 = (bytes) => btoa(String.fromCharCode(...bytes));
const letters = (text) => {
  const said = new Uint8Array(text.length * 2);
  for (let at = 0; at < text.length; at++) (said[at * 2] = text.charCodeAt(at) & 255, said[at * 2 + 1] = text.charCodeAt(at) >> 8);
  return said;
};
const random = (length) => crypto.getRandomValues(new Uint8Array(length));
const plain = { disablePadding: true };
// What the parts of a file are told apart by in the hashes their keys and first blocks are made of.
const parts = {
  input: hex("fea7d2763b4b9e79"), value: hex("d7aa0f6d3061344e"), key: hex("146e0be7abacd0d6"),
  macKey: hex("5fb2ad010cb9e1f6"), macValue: hex("a0677f02b22c8433"),
};

/** A pause that lets the page draw and take keys. */
const breath = () => new Promise((done) => setTimeout(done));

/** The password and its salt hashed `turns` times over: a third of a second's work on a computer, given up to the page every few milliseconds. */
async function hashed(hash, salt, password, turns) {
  let now = hash(joined(salt, letters(password)));
  const turned = new Uint8Array(4 + now.length);
  const count = new DataView(turned.buffer);
  let rested = performance.now();
  for (let turn = 0; turn < turns; turn++) {
    count.setUint32(0, turn, true);
    turned.set(now, 4);
    now = hash(turned);
    if (turn % 256 === 255 && performance.now() - rested > 12) {
      await breath();
      rested = performance.now();
    }
  }
  return now;
}

/** Where a compound file says it holds a stream of this name, looked for in its lists of names: on one of each 128 bytes. */
function holds(bytes, name) {
  const said = letters(name);
  for (let at = 512; at + 128 <= bytes.length; at += 128) {
    if (bytes[at] === said[0] && bytes[at + 64] === said.length + 2 && said.every((byte, n) => bytes[at + n] === byte)) return true;
  }
  return false;
}
const compound = hex("d0cf11e0a1b11ae1");
/** Whether a password, or a rights service, keeps a Word, Excel or PowerPoint file shut. */
export const isSealed = (bytes) => compound.every((byte, at) => bytes[at] === byte) && holds(bytes, "EncryptedPackage");

const compounds = async () => {
  if (!globalThis.XLSX) await script("xlsx-0.20.3/xlsx.full.min.js");
  return globalThis.XLSX.CFB;
};
const stream = (cfb, file, name) => {
  const found = cfb.find(file, `/${name}`);
  return found?.content ? Uint8Array.from(found.content) : null;
};

/** What an agile file's description says, each element's attributes by its name. */
function described(xml) {
  const page = new DOMParser().parseFromString(xml, "text/xml");
  const of = (name) => {
    const element = [...page.getElementsByTagName("*")].find((one) => one.localName === name && (name !== "encryptedKey" || one.parentElement?.getAttribute("uri")?.endsWith("/password")));
    if (!element) throw new FileShut("unknown");
    return Object.fromEntries([...element.attributes].map(({ name: key, value }) => [key, value]));
  };
  return { data: of("keyData"), whole: of("dataIntegrity"), own: of("encryptedKey") };
}
const known = (way) => {
  const hash = hashes[way.hashAlgorithm];
  if (way.cipherAlgorithm !== "AES" || way.cipherChaining !== "ChainingModeCBC" || Number(way.blockSize) !== 16 || !hash) throw new FileShut("unknown");
  return hash;
};

/** What opens an agile file's document by a password. */
function agile(info, packed) {
  const { data, whole, own } = described(new TextDecoder().decode(info.subarray(8)));
  const [hash, dataHash] = [known(own), known(data)];
  const salt = base64(own.saltValue);
  const turns = Number(own.spinCount);
  if (!(turns >= 0 && turns <= 10_000_000)) throw new FileShut("unknown");
  return async (password) => openAgile(await hashed(hash, salt, password, turns), { data, whole, own, hash, dataHash, salt }, packed);
}
async function openAgile(told, { data, whole, own, hash, dataHash, salt }, packed) {
  const read = (part, text) => cbc(fitted(hash(joined(told, part)), Number(own.keyBits) / 8), fitted(salt, 16), plain).decrypt(base64(text));
  const input = read(parts.input, own.encryptedVerifierHashInput).slice(0, Number(own.saltSize));
  if (!same(hash(input), read(parts.value, own.encryptedVerifierHashValue).slice(0, Number(own.hashSize)))) throw new FileShut("wrong");
  const key = read(parts.key, own.encryptedKeyValue).slice(0, Number(data.keyBits) / 8);
  const dataSalt = base64(data.saltValue);
  // Cut short or changed on its way, it isn't taken for the document: its own seal says so.
  const by = (part) => cbc(key, fitted(dataHash(joined(dataSalt, part)), 16), plain);
  const macKey = by(parts.macKey).decrypt(base64(whole.encryptedHmacKey)).slice(0, Number(data.hashSize));
  const mac = by(parts.macValue).decrypt(base64(whole.encryptedHmacValue)).slice(0, Number(data.hashSize));
  if (!same(hmac(dataHash, macKey, packed), mac)) throw new Error("the encrypted file is damaged");
  return segments(packed.subarray(8), key, (at) => fitted(dataHash(joined(dataSalt, number(at))), 16), "decrypt");
}

/** The document's pieces of 4,096 bytes, each by a first block of its own, the page let draw between them. */
async function segments(from, key, first, way) {
  const made = new Uint8Array(from.length);
  let rested = performance.now();
  for (let at = 0; at * segment < from.length; at++) {
    made.set(cbc(key, first(at), plain)[way](from.subarray(at * segment, (at + 1) * segment)), at * segment);
    if (performance.now() - rested > 12) {
      await breath();
      rested = performance.now();
    }
  }
  return made;
}

/** What opens a standard file's document, Office 2007's, by a password. */
function standard(info, packed) {
  const view = new DataView(info.buffer, info.byteOffset, info.byteLength);
  const headed = view.getUint32(8, true);
  const [cipher, hashId, bits] = [20, 24, 28].map((at) => view.getUint32(at, true));
  if (![0x660e, 0x660f, 0x6610].includes(cipher) || (hashId !== 0x8004 && hashId !== 0)) throw new FileShut("unknown");
  const from = 12 + headed;
  const salt = info.slice(from + 4, from + 20);
  const verifier = info.slice(from + 20, from + 36), verified = info.slice(from + 40, from + 72);
  return async (password) => {
    const told = sha1(joined(await hashed(sha1, salt, password, 50_000), number(0)));
    const side = (filler) => sha1(Uint8Array.from({ length: 64 }, (_, at) => (told[at] ?? 0) ^ filler));
    const key = joined(side(0x36), side(0x5c)).slice(0, (bits || 128) / 8);
    const by = () => ecb(key, plain);
    if (!same(sha1(by().decrypt(verifier)), by().decrypt(verified).slice(0, 20))) throw new FileShut("wrong");
    return by().decrypt(packed.slice(8, 8 + Math.floor((packed.length - 8) / 16) * 16));
  };
}

/** What opens a file kept shut by a password: found before one is asked for, as one shut in a way that isn't known here opens by none. */
async function openerOf(bytes) {
  const cfb = await compounds();
  let info, packed;
  try {
    const file = cfb.read(bytes, { type: "array" });
    [info, packed] = [stream(cfb, file, "EncryptionInfo"), stream(cfb, file, "EncryptedPackage")];
  } catch {
    throw new Error("the encrypted file is damaged");
  }
  // One a rights service keeps shut has no password.
  if (!info || !packed || info.length < 8) throw new FileShut("unknown");
  const [major, minor] = [info[0] | (info[1] << 8), info[2] | (info[3] << 8)];
  const way = major === 4 && minor === 4 ? agile : minor === 2 && major >= 2 && major <= 4 ? standard : null;
  if (!way) throw new FileShut("unknown");
  const open = way(info, packed);
  return async (password) => {
    const opened = await open(password);
    const size = Number(new DataView(packed.buffer, packed.byteOffset, 8).getBigUint64(0, true));
    if (size > opened.length) throw new Error("the encrypted file is damaged");
    return { bytes: opened.slice(0, size), seal: sealer(password) };
  };
}

/**
 * Opens a file kept shut by its password: the document in it, and `seal`,
 * which shuts what became of the document by the same password. Fails as a
 * FileShut that says why, or as any damaged file.
 */
export const unseal = async (bytes, password) => (await openerOf(bytes))(password);

/** Opens a file by what Office shuts one by unasked, where it did; null where a person's password is to be asked for. */
export async function unsealUnasked(kind, bytes) {
  const open = await openerOf(bytes);
  if (!unasked[kind]) return null;
  return open(unasked[kind]).catch((error) => {
    if (error instanceof FileShut && error.why === "wrong") return null;
    throw error;
  });
}

const turnsMade = 100_000;
/** Shuts documents by a password, as Office does today: AES of 256 bits and SHA-512. The password is hashed once, however many saves there are; each save has a key of its own. */
function sealer(password) {
  const salt = random(16);
  let told = null;
  return async (document) => {
    told ??= hashed(sha512, salt, password, turnsMade);
    const hashedNow = await told;
    const [key, dataSalt, input, macKey] = [random(32), random(16), random(16), random(64)];
    const write = (part, what) => asBase64(cbc(fitted(sha512(joined(hashedNow, part)), 32), salt, plain).encrypt(what));
    const size = new Uint8Array(new BigUint64Array([BigInt(document.length)]).buffer);
    const filled = document.length % 16 ? joined(document, new Uint8Array(16 - (document.length % 16))) : document;
    const packed = joined(size, await segments(filled, key, (at) => sha512(joined(dataSalt, number(at))).slice(0, 16), "encrypt"));
    const by = (part) => cbc(key, sha512(joined(dataSalt, part)).slice(0, 16), plain);
    const way = 'saltSize="16" blockSize="16" keyBits="256" hashSize="64" cipherAlgorithm="AES" cipherChaining="ChainingModeCBC" hashAlgorithm="SHA512"';
    const office = "http://schemas.microsoft.com/office/2006";
    const xml = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\r\n<encryption xmlns="${office}/encryption" xmlns:p="${office}/keyEncryptor/password">`
      + `<keyData ${way} saltValue="${asBase64(dataSalt)}"/>`
      + `<dataIntegrity encryptedHmacKey="${asBase64(by(parts.macKey).encrypt(macKey))}" encryptedHmacValue="${asBase64(by(parts.macValue).encrypt(hmac(sha512, macKey, packed)))}"/>`
      + `<keyEncryptors><keyEncryptor uri="${office}/keyEncryptor/password"><p:encryptedKey spinCount="${turnsMade}" ${way} saltValue="${asBase64(salt)}"`
      + ` encryptedVerifierHashInput="${write(parts.input, input)}" encryptedVerifierHashValue="${write(parts.value, sha512(input))}"`
      + ` encryptedKeyValue="${write(parts.key, key)}"/></keyEncryptor></keyEncryptors></encryption>`;
    const cfb = await compounds();
    const file = cfb.utils.cfb_new();
    cfb.utils.cfb_add(file, "/EncryptionInfo", joined(hex("0400040040000000"), new TextEncoder().encode(xml)));
    cfb.utils.cfb_add(file, "/EncryptedPackage", packed);
    cfb.utils.cfb_del(file, "/\u0001Sh33tJ5");
    return Uint8Array.from(cfb.write(file, { type: "array" }));
  };
}
