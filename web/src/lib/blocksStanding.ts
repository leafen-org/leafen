import { compareGraphOrder, type GraphBlock } from "@/contentGraph";

/** Where a page's blocks stand: under which block, and in what order there. */
export type BlocksStanding = {
  has(id: string): boolean;
  /** The block it is under, null at the page's top level; undefined for one not there. */
  parentOf(id: string): string | null | undefined;
  /** The block right before it, null for the first. */
  before(id: string): string | null;
  /** The last block under `parentId` but for `except`, null with none. */
  last(parentId: string | null, except: string): string | null;
  /** Puts a block after another, or first (null), with those under it. */
  put(id: string, parentId: string | null, afterId: string | null): void;
  /** Takes a block out with those under it. */
  remove(id: string): void;
  copy(): BlocksStanding;
};

function standing(parents: Map<string, string | null>, children: Map<string | null, string[]>): BlocksStanding {
  const under = (parentId: string | null) => {
    const ids = children.get(parentId) ?? [];
    children.set(parentId, ids);
    return ids;
  };
  const lift = (id: string) => {
    const parentId = parents.get(id);
    if (parentId === undefined) return;
    const ids = under(parentId);
    ids.splice(ids.indexOf(id), 1);
    parents.delete(id);
  };
  const remove = (id: string) => {
    for (const child of [...children.get(id) ?? []]) remove(child);
    lift(id);
  };
  return {
    has: (id) => parents.has(id),
    parentOf: (id) => parents.get(id),
    before(id) {
      const parentId = parents.get(id);
      if (parentId === undefined) return null;
      const ids = under(parentId);
      return ids[ids.indexOf(id) - 1] ?? null;
    },
    last(parentId, except) {
      const ids = under(parentId);
      return (ids.at(-1) === except ? ids.at(-2) : ids.at(-1)) ?? null;
    },
    put(id, parentId, afterId) {
      lift(id);
      const ids = under(parentId);
      ids.splice(afterId === null ? 0 : ids.indexOf(afterId) + 1, 0, id);
      parents.set(id, parentId);
    },
    remove,
    copy: () => standing(new Map(parents), new Map([...children].map(([parentId, ids]) => [parentId, [...ids]]))),
  };
}

/** The blocks of a page as they stand. */
export function blocksStanding(blocks: readonly GraphBlock[]): BlocksStanding {
  const parents = new Map<string, string | null>(), children = new Map<string | null, string[]>();
  for (const { id, parentId } of [...blocks].sort(compareGraphOrder)) {
    parents.set(id, parentId);
    const ids = children.get(parentId);
    if (ids) ids.push(id);
    else children.set(parentId, [id]);
  }
  return standing(parents, children);
}
