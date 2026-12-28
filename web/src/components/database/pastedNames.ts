/** A name or an address as pasted text is compared with it: in letters of either case, composed or not, without the spaces around it. */
export function nameKey(name: string) {
  return name.normalize("NFC").trim().toLocaleLowerCase();
}

/** Things by their names, the first of one name kept, with the most commas a name of theirs holds. */
export type NamedThings = { byKey: ReadonlyMap<string, string>; commas: number };

export function namedThings(names: Iterable<{ id: string; name: string }>): NamedThings {
  const byKey = new Map<string, string>();
  let commas = 0;
  for (const { id, name } of names) {
    const key = nameKey(name);
    if (!key || byKey.has(key)) continue;
    byKey.set(key, id);
    commas = Math.max(commas, key.split(",").length - 1);
  }
  return { byKey, commas };
}

/**
 * What pasted text names: its comma pieces, a run of them that is one
 * thing's name together taken as that one — an option named with a comma
 * before option names held none (optionNameText.ts), a page or a person
 * named with one, as a copy of its cell gives it. The pieces that name
 * nothing go to `unfound`, by their keys.
 */
export function namedIn(text: string, { byKey, commas }: NamedThings, unfound?: Map<string, string>, other?: (piece: string) => string | undefined): string[] {
  const parts = text.split(","), chosen = new Set<string>();
  for (let start = 0; start < parts.length;) {
    let end = Math.min(parts.length, start + commas + 1), found: string | undefined;
    for (; end > start; end -= 1) {
      found = byKey.get(nameKey(parts.slice(start, end).join(",")));
      if (found) break;
    }
    const piece = parts[start].trim();
    found ??= piece ? other?.(piece) : undefined;
    if (found) chosen.add(found);
    else if (piece && !unfound?.has(nameKey(piece))) unfound?.set(nameKey(piece), piece);
    start = Math.max(end, start + 1);
  }
  return [...chosen];
}
