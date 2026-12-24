// The order every menu of Leafen lists its lines in, and how it parts them —
// the pages' menus, the messenger's, the drive's and any service's alike.
//
// A line says what it is for, its kind; the kinds come in one order, so the
// same thing is found in the same place in every menu. An app names its own
// lines under the kinds (`lines`) and says how each of its menus parts them
// (`layouts`), with the lines a menu keeps elsewhere on purpose; everything
// else about the order is decided here.
//
//   export const menus = menusOf({
//     share: ["reply", "copy-link"], pick: [], …, clear: ["delete"],
//   }, { message: [{ kinds: ["share", "pick"] }, …, { kinds: ["clear"] }] });
//   menus.arrange("message", rows, (row) => row.line)
//
// A line must be named under a kind before a menu can hold it: another name
// doesn't compile. A menu with nothing of its own to say takes
// `menus.arrange("plain", …)`, each kind a part of its own.
//
// The order is what a menu shows. What its search finds goes by how well it
// matches, equal matches in the order the menu's own code makes them, so a
// search answers the same however the lines are listed.

/**
 * What a menu's line is for, in the order menus list them:
 * - share: handing it on and talking about it (a link, its contents, a reply)
 * - pick: finding it again, choosing what is seen, where it opens
 * - look: how it looks
 * - edit: changing it
 * - grow: making more of it, then moving it
 * - watch: following it (notifications, its history)
 * - keep: guarding it (a lock, who may use it)
 * - rare: what is seldom needed
 * - clear: putting it away: off a list, archived, then deleted, always last
 *   and under a line of its own
 */
export const MENU_KINDS = ["share", "pick", "look", "edit", "grow", "watch", "keep", "rare", "clear"] as const;
export type MenuKind = typeof MENU_KINDS[number];

/** An app's lines by what they are for, each kind's in the order they are listed. */
export type MenuLines = { readonly [kind in MenuKind]: readonly string[] };
/** The name of one of them. */
export type MenuLineOf<Lines extends MenuLines> = Lines[MenuKind][number];

/** A part of a menu, between dividers: the lines it names, in its own order, then every other line of its kinds in theirs. */
export type MenuPart<Line extends string = string, Title extends string = string> = {
  /** The name over the part, as the app words it; most parts have none. */
  title?: Title;
  lines?: readonly Line[];
  kinds?: readonly MenuKind[];
};

/** Rows a menu lists together, under a title where the menu names the part. */
export type MenuSection<Row, Title extends string = string> = { title?: Title; rows: Row[] };

/** Every kind a part of its own. */
const PLAIN: readonly MenuPart[] = MENU_KINDS.map((kind) => ({ kinds: [kind] }));

type TitleOf<Parts> = Parts extends readonly (infer Part)[] ? Part extends { title: infer Title extends string } ? Title : never : never;

/** An app's menus: its lines under the kinds, and how each menu parts them. */
export function menusOf<const Lines extends MenuLines, const Layouts extends Record<string, readonly MenuPart<MenuLineOf<Lines>>[]>>(lines: Lines, layouts: Layouts) {
  type Name = (keyof Layouts & string) | "plain";
  type Title = TitleOf<Layouts[keyof Layouts]>;
  const places = new Map<Name, { parts: readonly MenuPart[]; at: ReadonlyMap<string, readonly [part: number, order: number]> }>();

  function placesOf(menu: Name) {
    const known = places.get(menu);
    if (known) return known;
    const parts: readonly MenuPart[] = menu === "plain" && !("plain" in layouts) ? PLAIN : layouts[menu];
    const at = new Map<string, readonly [number, number]>();
    // The lines the parts name first, so no kind takes one from the part that names it.
    parts.forEach((part, index) => part.lines?.forEach((line, order) => { at.set(line, [index, order]); }));
    parts.forEach((part, index) => {
      let order = part.lines?.length ?? 0;
      for (const kind of part.kinds ?? []) for (const line of lines[kind]) if (!at.has(line)) at.set(line, [index, order++]);
    });
    const made = { parts, at };
    places.set(menu, made);
    return made;
  }

  /**
   * A menu's rows in the order and parts it lists them: `lineOf` names each
   * row's line, rows of one line keep the order given, and a part with no rows
   * is left out. Every row given is in what it answers, once.
   */
  function arrange<Row>(menu: Name, rows: readonly Row[], lineOf: (row: Row) => MenuLineOf<Lines>): MenuSection<Row, Title>[] {
    const { parts, at } = placesOf(menu);
    // A line whose kind no part of the menu takes stands by itself over the last part.
    const elsewhere: readonly [number, number] = [parts.length - 1.5, 0];
    const placed = rows.map((row, order) => ({ row, order, at: at.get(lineOf(row)) ?? elsewhere }))
      .sort((a, b) => a.at[0] - b.at[0] || a.at[1] - b.at[1] || a.order - b.order);
    const sections: MenuSection<Row, Title>[] = [];
    let part: number | undefined;
    for (const { row, at: [index] } of placed) {
      if (index !== part) { part = index; sections.push({ title: parts[index]?.title as Title | undefined, rows: [] }); }
      sections[sections.length - 1].rows.push(row);
    }
    return sections;
  }

  /** The same rows in one list, in their order. */
  function ordered<Row>(menu: Name, rows: readonly Row[], lineOf: (row: Row) => MenuLineOf<Lines>): Row[] {
    return arrange(menu, rows, lineOf).flatMap((section) => section.rows);
  }

  return { arrange, ordered };
}

/** A named part of a list to choose from: what it holds, in its order. */
export type ListPart<Item extends string, Title extends string = string> = { title?: Title; items: readonly Item[] };

/**
 * Rows of a list to choose from — kinds of a property, shapes of a view, the
 * settings' sections — in the parts and order `parts` names them, a part with
 * no rows left out. A row whose item no part names comes last, in a part of
 * its own, so every row given is in what it answers, once.
 */
export function listInParts<Row, Item extends string, Title extends string = never>(parts: readonly ListPart<Item, Title>[], rows: readonly Row[],
  itemOf: (row: Row) => Item): MenuSection<Row, Title>[] {
  const left = [...rows];
  const sections = parts.map((part): MenuSection<Row, Title> => ({
    title: part.title,
    rows: part.items.flatMap((item) => left.filter((row) => itemOf(row) === item)),
  }));
  const named = new Set(parts.flatMap((part) => part.items));
  return [...sections, { rows: left.filter((row) => !named.has(itemOf(row))) }].filter((section) => section.rows.length > 0);
}
