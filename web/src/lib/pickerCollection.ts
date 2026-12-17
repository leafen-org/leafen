import type { Collection, Key, Node as CollectionNode } from "react-stately";

// Up to this many rows a picker's keys are put in a map as it is made, a key
// given twice found once; past it (a database's pages, each key its own)
// they are found by a look along them, the map made only once the looks have
// gone over the rows twice (`indexOf`): 100,000 keys put in a map at each
// letter of a search and each read of the rows held a slower device's tab
// ~25 ms (CPU ×4), where the few rows drawn are found near the top.
const MAPPED_AS_MADE = 1_000;

/**
 * A picker's rows as Aria's list collection, in place of the one Aria builds
 * from an `<Item>` for each row: its keys are read once for each list of
 * rows and a row's node is made the first time something reads it, so a
 * list of 100,000 rows (a relation to a large database, 2026-11-11) opens
 * and moves its highlight without an element and a node for every row.
 * Each row is an item of its own, named by its text, as `<Item key
 * textValue>{text}</Item>` makes it; a key given twice keeps its first
 * place and its last row, as Aria's list collection does (a long list's
 * keys are each its own, MAPPED_AS_MADE). A node's text is
 * read the first time something reads it (PickerNode): Aria counts a list's
 * rows by going over every node (its combobox's announcement), and 100,000
 * names worked out for it held the tab ~0.1 s (CPU ×4) each time the rows changed.
 */
export class PickerCollection<T> implements Collection<CollectionNode<T>> {
  private readonly keys: string[] = [];
  private readonly rows: T[] = [];
  private places: Map<Key, number> | null = null;
  private readonly nodes: (CollectionNode<T> | undefined)[] = [];
  // How many keys the looks along them went over, and the places they found.
  private looked = 0;
  private readonly found = new Map<Key, number>();

  constructor(items: Iterable<T>, keyOf: (item: T) => string, private readonly textOf: (item: T) => string) {
    const listed = Array.isArray(items) ? items as readonly T[] : [...items];
    if (listed.length > MAPPED_AS_MADE) {
      this.rows = listed as T[];
      this.keys = new Array<string>(listed.length);
      for (let index = 0; index < listed.length; index += 1) this.keys[index] = keyOf(listed[index]!);
      return;
    }
    const places = this.places = new Map<Key, number>();
    for (const item of listed) {
      const key = keyOf(item), place = places.get(key);
      if (place !== undefined) { this.rows[place] = item; continue; }
      places.set(key, this.keys.length);
      this.keys.push(key);
      this.rows.push(item);
    }
  }

  get size() { return this.keys.length; }

  getKeys(): Iterable<Key> { return this.keys.values(); }

  *[Symbol.iterator](): IterableIterator<CollectionNode<T>> {
    for (let index = 0; index < this.keys.length; index++) yield this.at(index)!;
  }

  at(index: number): CollectionNode<T> | null {
    if (index < 0 || index >= this.keys.length) return null;
    const made = this.nodes[index];
    if (made) return made;
    const node = new PickerNode(this.keys[index], this.rows[index], index, this.textOf,
      index > 0 ? this.keys[index - 1] : undefined, this.keys[index + 1]);
    this.nodes[index] = node;
    return node;
  }

  /** A row's place in the list, or -1. */
  indexOf(key: Key | null | undefined): number {
    if (key == null) return -1;
    if (this.places) return this.places.get(key) ?? -1;
    const seen = this.found.get(key);
    if (seen !== undefined) return seen;
    if (this.looked > 2 * this.keys.length) {
      this.places = new Map(this.keys.map((each, index) => [each, index]));
      return this.places.get(key) ?? -1;
    }
    const place = typeof key === "string" ? this.keys.indexOf(key) : -1;
    this.looked += place < 0 ? this.keys.length : place + 1;
    if (this.found.size > 256) this.found.clear();
    this.found.set(key, place);
    return place;
  }

  getItem(key: Key): CollectionNode<T> | null { return this.at(this.indexOf(key)); }

  getKeyBefore(key: Key): Key | null {
    const place = this.indexOf(key);
    return place > 0 ? this.keys[place - 1] : null;
  }

  getKeyAfter(key: Key): Key | null {
    const place = this.indexOf(key);
    return place < 0 ? null : this.keys[place + 1] ?? null;
  }

  getFirstKey(): Key | null { return this.keys[0] ?? null; }

  getLastKey(): Key | null { return this.keys[this.keys.length - 1] ?? null; }

  getChildren(): Iterable<CollectionNode<T>> { return []; }

  getTextValue(key: Key): string { return this.getItem(key)?.textValue ?? ""; }
}

const NO_CHILDREN: readonly CollectionNode<never>[] = Object.freeze([]);

/** A row's node, as `<Item key textValue>{text}</Item>` makes it, its text worked out as it is first read. */
class PickerNode<T> implements CollectionNode<T> {
  readonly type = "item";
  readonly level = 0;
  readonly parentKey = null;
  readonly hasChildNodes = false;
  readonly childNodes = NO_CHILDREN;
  readonly "aria-label" = undefined;
  private text?: string;
  private shownProps?: { textValue: string; children: string };

  constructor(readonly key: string, readonly value: T, readonly index: number, private readonly textOf: (item: T) => string,
    readonly prevKey: string | undefined, readonly nextKey: string | undefined) {}

  get textValue() { return this.text ??= this.textOf(this.value); }

  get rendered() { return this.textValue; }

  get props() { return this.shownProps ??= { textValue: this.textValue, children: this.textValue }; }
}
