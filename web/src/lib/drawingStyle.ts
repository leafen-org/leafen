import { drawingHeldPictures, drawingStyleAddressFunctions } from "@/fileSecurityPolicy.generated";

// The style of a drawing the page draws, read as the server reads the style of one it
// serves (internal/servedfiles/drawing_style.go, step for step; the names of both come
// from contracts/file-security-policy.json): an @import, a url() that names neither a part
// of the drawing nor a picture held in it, and a function that may take an address as a
// plain string are found as CSS reads their names, any letter of them an escape.

const styleAddressFunctions = drawingStyleAddressFunctions.map((name) => `${name}(`);

/** Whether what an attribute or a url() names is a part of the drawing or a picture held in it. */
export function heldAddress(named: string) {
  const inner = named.trim().replace(/^["']+|["']+$/gu, "");
  const squeezed = inner.replace(/\s+/gu, "").toLowerCase();
  return inner.startsWith("#") || drawingHeldPictures.some((kind) => squeezed.startsWith(`data:image/${kind};`) || squeezed.startsWith(`data:image/${kind},`));
}

/** A style without what it would have read outside; `ours` says which other addresses may stay. */
export function drawingStyle(text: string, ours: (address: string) => boolean = () => false): string {
  let out = "";
  let index = 0;
  for (let reach = nextStyleReach(text, 0); reach; reach = nextStyleReach(text, index)) {
    out += text.slice(index, reach.at);
    if (reach.kind === "import") {
      const end = text.indexOf(";", reach.named);
      if (end < 0) return out;
      index = end + 1;
      // What stood on either side would join into a name: @im@import a;port.
      if (out && index < text.length && joins(out.charCodeAt(out.length - 1), text.charCodeAt(index))) out += " ";
    } else if (reach.kind === "address") {
      const end = text.indexOf(")", reach.named);
      if (end < 0) return out;
      const named = text.slice(reach.named, end);
      out += heldAddress(named) || ours(named.trim().replace(/^["']+|["']+$/gu, "")) ? text.slice(reach.at, end + 1) : "none";
      index = end + 1;
    } else {
      // Its arguments stay, read on for a url() among them.
      out += "none";
      index = reach.named - 1;
    }
  }
  return out + text.slice(index);
}

type StyleReach = { at: number; kind: "import" | "address" | "function"; named: number };

/** The next way a style may reach outside from a place on, and where its name ends. */
function nextStyleReach(text: string, from: number): StyleReach | null {
  for (let at = from; at < text.length; at += 1) {
    const sign = text[at];
    if (!/[@\\uis-]/iu.test(sign)) continue;
    if (sign === "@") {
      // An at-rule's "@" is never an escape; its name may hold some.
      const named = nameEnd(text, at + 1, "import");
      if (named >= 0) return { at, kind: "import", named };
      continue;
    }
    // Within a longer name: xurl( is a function of its own.
    if (at > 0 && nameByte(text.charCodeAt(at - 1))) continue;
    const address = nameEnd(text, at, "url(");
    if (address >= 0) return { at, kind: "address", named: address };
    for (const name of styleAddressFunctions) {
      const named = nameEnd(text, at, name);
      if (named >= 0) return { at, kind: "function", named };
    }
  }
  return null;
}

/** Where a name of lowercase ASCII ends if the style spells it from a place on as CSS reads names, -1 if it doesn't. */
function nameEnd(text: string, from: number, name: string) {
  let at = from;
  for (const wanted of name) {
    if (at >= text.length) return -1;
    let sign = text[at];
    let next = at + 1;
    if (sign === "\\" && /[a-z0-9_-]/u.test(wanted)) ({ sign, next } = escaped(text, at));
    if (/[A-Z]/u.test(sign)) sign = sign.toLowerCase();
    if (sign !== wanted) return -1;
    at = next;
  }
  return at;
}

/** The ASCII character the escape at a backslash writes, "" for another or none, and where the escape ends. */
function escaped(text: string, backslash: number): { sign: string; next: number } {
  const at = backslash + 1;
  const first = text[at];
  if (first === undefined || /[\n\r\f]/u.test(first)) return { sign: "", next: at };
  const digits = /^[0-9a-f]{1,6}/iu.exec(text.slice(at, at + 6))?.[0];
  if (!digits) return { sign: first < "\u0080" ? first : "", next: at + 1 };
  let next = at + digits.length;
  if (text.startsWith("\r\n", next)) next += 2;
  else if (/[ \t\n\r\f]/u.test(text[next] ?? "")) next += 1;
  const value = Number.parseInt(digits, 16);
  return { sign: value > 0 && value < 0x80 ? String.fromCharCode(value) : "", next };
}

function joins(before: number, after: number) {
  return (nameByte(before) || before === 0x40) && nameByte(after);
}

/** A character a name holds, an escape's backslash, or one past ASCII. */
function nameByte(code: number) {
  return code >= 0x80 || code === 0x5c || /[A-Za-z0-9_-]/u.test(String.fromCharCode(code));
}
