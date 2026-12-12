import type { Collection, Key, Node as CollectionNode } from "react-stately";

/**
 * A picker's rows as Aria's list collection, in place of the one Aria builds
 * from an `<Item>` for each row: its keys are read once for each list of
 * rows and a row's node is made the first time something reads it, so a
 * list of 100,000 rows (a relation to a large database, 2026-11-11) opens
 * and moves its highlight without an element and a node for every row.
 * Each row is an item of its own, named by its text, as `<Item key
 * textValue>{text}</Item>` makes it; a key given twice keeps its first
 * place and its last row, as Aria's list collection does. A node's text is
 * read the first time something reads it (PickerNode): Aria counts a list's
 * rows by going over every node (its combobox's announcement), and 100,000
 * names worked out for it held the tab ~0.1 s (CPU ×4) each time the rows changed.
 */
export class PickerCollection<T> implements Collection<CollectionNode<T>> {
  private readonly keys: string[] = [];
  private readonly rows: T[] = [];
  private readonly places = new Map<Key, number>();
  private readonly nodes: (CollectionNode<T> | undefined)[] = [];

  constructor(items: Iterable<T>, keyOf: (item: T) => string, private readonly textOf: (item: T) => string) {
    for (const item of items) {
      const key = keyOf(item), place = this.places.get(key);
      if (place !== undefined) { this.rows[place] = item; continue; }
      this.places.set(key, this.keys.length);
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
    return key == null ? -1 : this.places.get(key) ?? -1;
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
