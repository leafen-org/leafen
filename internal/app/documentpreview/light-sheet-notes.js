// The notes and comments a sheet's file keeps with its cells, in the light view (light-sheet-more.js): a mark at the
// corner of each cell that has one, and what it says beside the cell, while the pointer is over the cell or it is chosen.
import { allOf, childOf, childrenOf, relationsOf, xmlOf } from "./light-sheet-parts.js";

const wordsIn = (element) => allOf(element, "t").map(({ textContent }) => textContent).join("");

/** What the notes of a sheet's part say, by their cell's address: each a `who` and `words`, a comment's replies after it. */
export function notesOf(book, sheetPart) {
  const notes = new Map();
  const relations = [...relationsOf(book, sheetPart).values()];
  const root = xmlOf(book, relations.find(({ kind }) => kind === "comments")?.path);
  const authors = childrenOf(childOf(root, "authors"), "author").map(({ textContent }) => textContent);
  for (const comment of childrenOf(childOf(root, "commentList"), "comment")) {
    const who = authors[Number(comment.getAttribute("authorId"))] ?? "";
    // Excel begins a note's words with its author's name, which is said over them.
    const said = wordsIn(childOf(comment, "text"));
    const words = who && said.startsWith(`${who}:`) ? said.slice(who.length + 1).trimStart() : said;
    notes.set(comment.getAttribute("ref"), [{ who: /^tc=\{/u.test(who) ? "" : who, words }]);
  }
  // A conversation is in a part of its own, what the note says for older readers in its place.
  const talks = xmlOf(book, relations.find(({ kind }) => kind === "threadedComment")?.path);
  if (!talks) return notes;
  const people = new Map(Object.keys(book.files ?? {}).filter((path) => /^xl\/persons\/[^/]+\.xml$/u.test(path))
    .flatMap((path) => childrenOf(xmlOf(book, path), "person")).map((person) => [person.getAttribute("id"), person.getAttribute("displayName")]));
  const threads = new Map();
  for (const comment of childrenOf(talks, "threadedComment")) {
    const [ref, one] = [comment.getAttribute("ref"), { who: people.get(comment.getAttribute("personId")) ?? "", words: childOf(comment, "text")?.textContent ?? "" }];
    threads.set(ref, [...(threads.get(ref) ?? []), one]);
  }
  for (const [ref, thread] of threads) notes.set(ref, thread);
  return notes;
}

/** Shows what a cell's note says beside it in `grid`: `at(r, c)` is its note, corner(r, c) where it stands. Answers `chosen`, told of the cell chosen, and `stop`. */
export function noteCard(grid, at, corner) {
  const card = Object.assign(document.createElement("div"), { className: "note-card", hidden: true });
  card.setAttribute("role", "note");
  let [chosen, over] = [null, null];
  const show = () => {
    const place = over ?? chosen;
    const note = place && at(place.r, place.c);
    const [from, room] = note ? [corner(place.r, place.c + (place.wide ?? 1)), grid.getBoundingClientRect()] : [];
    card.hidden = !from;
    if (!from) return;
    card.replaceChildren(...note.flatMap(({ who, words }) => [...(who ? [Object.assign(document.createElement("b"), { textContent: who, dir: "auto" })] : []), Object.assign(document.createElement("p"), { textContent: words, dir: "auto" })]));
    Object.assign(card.style, { insetInlineStart: `${from.x + 6}px`, insetBlockStart: `${Math.max(0, from.y - 2)}px`, translate: "" });
    // Kept within what is seen: past its end, it is on the cell's other side, and past its foot as far up as it takes.
    const box = card.getBoundingClientRect();
    const fromRight = getComputedStyle(grid).direction === "rtl";
    const cell = corner(place.r, place.c);
    if (fromRight ? box.left < room.left : box.right > room.right) card.style.insetInlineStart = `${Math.max(0, cell.x - card.offsetWidth - 6)}px`;
    const below = card.getBoundingClientRect().bottom - (room.top + grid.clientHeight);
    if (below > 0) card.style.insetBlockStart = `${Math.max(0, from.y - 2 - (below * card.offsetHeight) / Math.max(1, box.height))}px`;
  };
  const placeOf = (target) => {
    const td = target.closest?.("td[data-r]");
    return td && at(Number(td.dataset.r), Number(td.dataset.c)) ? { r: Number(td.dataset.r), c: Number(td.dataset.c), wide: td.colSpan } : null;
  };
  const moved = ({ target, pointerType }) => {
    if (pointerType === "touch" || card.contains(target)) return;
    const next = placeOf(target);
    if (next?.r === over?.r && next?.c === over?.c) return;
    over = next;
    show();
  };
  const gone = () => ((over = null), show());
  grid.append(card);
  grid.addEventListener("pointerover", moved);
  grid.addEventListener("pointerleave", gone);
  return {
    chosen: (place) => ((chosen = place), show()),
    stop() {
      grid.removeEventListener("pointerover", moved);
      grid.removeEventListener("pointerleave", gone);
      card.remove();
    },
  };
}
