// How the console writes a value, beside the language itself: web.js's
// console takes it, given the Headers it makes.

// As Deno writes a value: a short one on one line with spaces inside its
// braces, one that doesn't fit in 80 columns — or holds more than three
// levels — an entry a line, indented two spaces a level, in the order its
// keys were put.
export function writer(Headers) {
  return (value, held = [], deep = 0) => shown(Headers, value, held, deep).text;
}

function shown(Headers, value, held, deep) {
  const plain = (text) => ({ text, levels: 0 });
  if (typeof value === "string") return plain(held.length ? JSON.stringify(value) : value);
  if (typeof value === "bigint") return plain(`${value}n`);
  if (typeof value === "function") return plain(`[Function: ${value.name || "(anonymous)"}]`);
  if (typeof value !== "object" || value === null) return plain(Object.is(value, -0) ? "-0" : String(value));
  if (value instanceof Error) return plain(value.stack ? `${value}\n${value.stack}`.trimEnd() : String(value));
  if (value instanceof Date) return plain(Number.isNaN(value.getTime()) ? "Invalid Date" : value.toISOString());
  if (value instanceof RegExp || value instanceof URL || value instanceof URLSearchParams) return plain(String(value));
  if (held.includes(value)) return plain("[Circular]");
  if (deep > 4) return plain(Array.isArray(value) ? "[Array]" : "[Object]");
  if (ArrayBuffer.isView(value) || value instanceof ArrayBuffer) return plain(`${value.constructor.name}(${value.byteLength} bytes)`);
  const within = [...held, value], each = (item) => shown(Headers, item, within, deep + 1);
  const most = (list) => list.length > 100 ? [...list.slice(0, 100), { text: `... ${list.length - 100} more items`, levels: 0 }] : list;
  let base = "", open = "{", close = "}", parts;
  if (Array.isArray(value)) [open, close, parts] = ["[", "]", most(value.slice(0, 101).map(each))];
  else if (value instanceof Map) [base, parts] = [`Map(${value.size})`, most([...value].map(([key, item]) => {
    const one = each(item);
    return { text: `${each(key).text} => ${one.text}`, levels: one.levels };
  }))];
  else if (value instanceof Set) [base, parts] = [`Set(${value.size})`, most([...value].map(each))];
  else {
    const name = value.constructor?.name, entries = value instanceof Headers ? [...value] : Object.entries(value);
    base = name && name !== "Object" ? name : "";
    parts = most(entries.map(([key, item]) => {
      const one = each(item);
      return { text: `${/^[a-z_$][\w$]*$/i.test(key) ? key : JSON.stringify(key)}: ${one.text}`, levels: one.levels };
    }));
  }
  const head = base ? `${base} ` : "";
  if (parts.length === 0) return { text: `${head}${open}${close}`, levels: 1 };
  const levels = 1 + Math.max(...parts.map((one) => one.levels));
  const width = parts.reduce((sum, one) => sum + one.text.length, parts.length + deep * 2 + open.length + base.length + 10 + parts.length);
  if (levels <= 3 && width <= 80 && !parts.some((one) => one.text.includes("\n"))) {
    return { text: `${head}${open} ${parts.map((one) => one.text).join(", ")} ${close}`, levels };
  }
  const pad = "  ".repeat(deep);
  return { text: `${head}${open}\n${parts.map((one) => `${pad}  ${one.text}`).join(",\n")}\n${pad}${close}`, levels };
}
