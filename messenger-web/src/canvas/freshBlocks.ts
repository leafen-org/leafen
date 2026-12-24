// The blocks someone else put in a canvas. While the reader looks on, a new
// one is lit for a few seconds where it stands; those put in while they were
// away stay lit, with a word at the canvas's top that there are some ("새로운
// 편집"), until they go to them or say they have seen them. Words added to a
// block already there are no new block: whose caret writes them shows that.
import type { Editor } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey, type EditorState, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet, type EditorView } from "@tiptap/pm/view";

import "./freshBlocks.css";
import { keep, keptJSON } from "../kept";
import { isOthers } from "./schema";

// How long one is lit that was put in as the reader looked, or that they went to.
const LIT = 5_000;

// A block put in while the reader was away, or when one's light goes out.
type Fresh = Map<string, "away" | number>;
type State = { fresh: Fresh; marks: DecorationSet };
type Said = { since: Set<string> } | { looked: true } | { over: true } | { seen: true };

const key = new PluginKey<State>("canvas-fresh");
const NONE: State = { fresh: new Map(), marks: DecorationSet.empty };

const idOf = (node: Node) => String(node.attrs.id ?? "");

function idsOf(doc: Node): Set<string> {
  const ids = new Set<string>();
  doc.descendants((node) => {
    if (node.isTextblock || node.isAtom) return void ids.add(idOf(node)), false;
    ids.add(idOf(node));
    return true;
  });
  return ids;
}

// The new blocks of a document: one that holds others is new with all it holds.
function newIn(doc: Node, known: (id: string) => boolean): string[] {
  const found: string[] = [];
  doc.descendants((node) => {
    const id = idOf(node);
    if (!id || known(id)) return !node.isTextblock;
    found.push(id);
    return false;
  });
  return found;
}

function lit(doc: Node, fresh: Fresh): State {
  if (fresh.size === 0) return NONE;
  const marks: Decoration[] = [];
  doc.descendants((node, at) => {
    const how = fresh.get(idOf(node));
    if (how === undefined) return !node.isTextblock;
    marks.push(Decoration.node(at, at + node.nodeSize, { class: how === "away" ? "m-canvas-fresh" : "m-canvas-fresh m-canvas-fresh-going" }));
    return false;
  });
  return { fresh, marks: DecorationSet.create(doc, marks) };
}

function said(state: State, doc: Node, say: Said): State {
  if ("seen" in say) return NONE;
  if ("since" in say) return lit(doc, new Map(newIn(doc, (id) => say.since.has(short(id))).map((id) => [id, "away"])));
  const now = Date.now();
  if ("looked" in say) return lit(doc, new Map([...state.fresh].map(([id, how]) => [id, how === "away" ? now + LIT : how])));
  return lit(doc, new Map([...state.fresh].filter(([, how]) => how === "away" || how > now)));
}

/** Lights them. `quiet` says whether what comes is the reader's own doing, come by way of the server. */
export function freshBlocks(onAway: (some: boolean) => void, quiet: () => boolean) {
  return new Plugin<State>({
    key,
    state: {
      init: () => NONE,
      apply(transaction, state, before) {
        const say = transaction.getMeta(key) as Said | undefined;
        if (say) return said(state, transaction.doc, say);
        if (!transaction.docChanged) return state;
        if (!isOthers(transaction)) return state === NONE ? state : { fresh: state.fresh, marks: state.marks.map(transaction.mapping, transaction.doc) };
        // What others change comes as the whole document anew: the blocks are known by their IDs.
        const known = idsOf(before.doc);
        const until = Date.now() + LIT;
        const come = quiet() ? [] : newIn(transaction.doc, (id) => known.has(id));
        if (come.length === 0 && state === NONE) return state;
        return lit(transaction.doc, new Map([...state.fresh, ...come.map((id): [string, number] => [id, until])]));
      },
    },
    props: { decorations: (state) => key.getState(state)?.marks },
    view(view) {
      let timer = 0;
      let away = false;
      const wait = (state: State) => {
        window.clearTimeout(timer);
        const ends = [...state.fresh.values()].filter((how) => how !== "away");
        if (ends.length > 0) timer = window.setTimeout(() => tell(view, { over: true }), Math.max(Math.min(...ends) - Date.now(), 0) + 1);
      };
      return {
        update(now, before) {
          const state = key.getState(now.state) ?? NONE;
          if (state.fresh === key.getState(before)?.fresh) return;
          wait(state);
          const some = [...state.fresh.values()].includes("away");
          if (some !== away) onAway((away = some));
        },
        destroy: () => window.clearTimeout(timer),
      };
    },
  });
}

const tell = (view: EditorView, say: Said) => view.dispatch(view.state.tr.setMeta(key, say));

/** They were seen, or are of no matter. */
export const freshSeen = (view: EditorView) => tell(view, { seen: true });

/** The reader goes to the first of them: from now on they go out. */
export function goToFresh(view: EditorView) {
  view.dom.querySelector(".m-canvas-fresh")?.scrollIntoView({ block: "center", behavior: "smooth" });
  tell(view, { looked: true });
}

// What the reader last saw of each canvas in this browser, the latest first:
// the first letters of its blocks' IDs, one after another.
const SEEN = "canvas-blocks-seen";
const CANVASES = 40;
const BLOCKS = 2_000;
const LETTERS = 6;
const short = (id: string) => id.slice(0, LETTERS);
type Seen = [canvas: string, blocks: string][];

/** Keeps what the reader sees of a canvas as they leave it. */
export function keepSeen(canvas: string, state: EditorState) {
  const ids = [...idsOf(state.doc)].filter(Boolean).slice(0, BLOCKS + 1);
  const others = keptJSON<Seen>(SEEN, []).filter(([id]) => id !== canvas).slice(0, CANVASES - 1);
  keep(SEEN, JSON.stringify(ids.length > BLOCKS ? others : [[canvas, ids.map(short).join("")], ...others]));
}

/** Keeps it too a moment after the reader wrote there: it is no news to them in another window. */
export function keepOwn(canvas: string, editor: Editor): () => void {
  let timer = 0;
  const onChange = ({ transaction }: { transaction: Transaction }) => {
    if (!transaction.docChanged || isOthers(transaction)) return;
    window.clearTimeout(timer);
    timer = window.setTimeout(() => keepSeen(canvas, editor.state), 1_000);
  };
  editor.on("transaction", onChange);
  return () => {
    window.clearTimeout(timer);
    editor.off("transaction", onChange);
  };
}

/** Lights what was put in a canvas since the reader last left it here. */
export function lightSince(canvas: string, view: EditorView) {
  const was = keptJSON<Seen>(SEEN, []).find(([id]) => id === canvas)?.[1];
  if (was === undefined) return;
  tell(view, { since: new Set(was.match(/.{6}/g)) });
}
