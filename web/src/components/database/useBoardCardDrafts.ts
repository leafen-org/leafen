import { useRef, useState } from "react";
import type { GraphRow } from "../../contentGraph";
import { whenPressEnds } from "@/lib/whenPressEnds";
import type { BoardDraft } from "./BoardDraftCard";

/**
 * A board's cards being made in place: the group (or a sub-group's cell)
 * whose "+ 새 페이지" or head "+" card is being named, the row each stands
 * for, made as it is pressed, and the cards made one after another with
 * Enter (BoardView). Pressed while the view is searched, either clears the
 * search first, its box left open, the group's cards all back, and puts the
 * card beside those the search showed there: the head's "+" before the first,
 * "+ 새 페이지" after the last (each made after it with Enter after the one
 * before), so it stands among the cards it was made from, not at the far end.
 */
export function useBoardCardDrafts({ addRow, laneRows, draftTitle, titlePropertyId, writeTitle, templateIcon, choose, openRow, openRowMenu,
  searched, clearSearch }: {
  /** Makes a card's row in a group (BoardView's addRow): `before` the card it goes before, `after` the one it follows. */
  addRow(groupKey: string, title: string, laneKey?: string, atTop?: boolean, before?: string, after?: string): Promise<GraphRow | null>;
  /** A column's cards, or a sub-group's cell's, in order. */
  laneRows(groupKey: string, laneKey?: string): readonly { id: string }[];
  /** The title a card made in a group starts with: a title's group's own (undefined where cards start untitled). */
  draftTitle(groupKey: string): string | undefined;
  /** The database's title property, whose value a row made from a template comes with. */
  titlePropertyId?: string;
  /** Writes a card's name, typed in it, to its row. */
  writeTitle(rowId: string, title: string): void;
  /** The icon of the template new cards are made from. */
  templateIcon?: string;
  /** Chooses a card left with Escape. */
  choose(rowId: string): void;
  openRow(rowId: string): void;
  openRowMenu(rowId: string, element: HTMLElement): void;
  /** Whether the view is searched now, and what clears its search, its box left open. */
  searched?(): boolean;
  clearSearch?(): void;
}) {
  // The group whose "+ 새 페이지" card is being named.
  const [draftGroup, setDraftGroup] = useState<string | null>(null);
  const [draftSerial, setDraftSerial] = useState(0);
  // The row a card being made stands for, made as its "+" is pressed.
  const draftRow = useRef<Promise<GraphRow | null> | null>(null);
  const [draftRowId, setDraftRowId] = useState<string | null>(null);
  const [draftMadeTitle, setDraftMadeTitle] = useState("");
  // Where the cards being made go: the head's "+" puts them at the group's
  // top, before the card first there as it was pressed; "+ 새 페이지" at its
  // end, or after the last card a search showed (`after`, then each card made
  // after it). Each after the first (Enter's) is made only once named, the
  // card before it chosen if it is left empty.
  const draftPlace = useRef<{ before?: string; after?: string; chained: boolean; serial: number }>({ chained: false, serial: 0 });
  const previousDraft = useRef<Promise<GraphRow | null> | null>(null);
  // The card a press left, drawn till that press is through (endDraft), by the serial it was started with.
  const leftSerial = useRef<number | null>(null);
  // Cards made one after another with Enter are written in turn, none dropped.
  const draftWrites = useRef<Promise<unknown>>(Promise.resolve());
  const latestAddRow = useRef(addRow);
  latestAddRow.current = addRow;
  // A draft card sits in one column, or in one sub-group's cell of it.
  const draftKey = (groupKey: string, laneKey?: string) => laneKey === undefined ? groupKey : `${groupKey}\n${laneKey}`;
  function makeDraftRow(groupKey: string, title: string, laneKey?: string) {
    const { before, after, serial } = draftPlace.current;
    // Going after a card, it follows the one made before it with Enter, once that is made.
    const made = draftWrites.current.then(() => latestAddRow.current(groupKey, title, laneKey, false, before,
      draftPlace.current.serial === serial ? draftPlace.current.after : after));
    draftWrites.current = made.catch(() => null);
    return made;
  }
  // "+ 새 페이지" makes its row at once, counted and seen by others while its name
  // is typed, which is written as it is (BoardDraftCard) and again as it ends; left empty, the row stays. The card being
  // made stands in for it meanwhile.
  function startDraftRow(groupKey: string, laneKey?: string) {
    const made = makeDraftRow(groupKey, draftTitle(groupKey) ?? "", laneKey);
    draftRow.current = made;
    setDraftRowId(null);
    setDraftMadeTitle("");
    void made.then((row) => {
      if (draftRow.current !== made) return;
      setDraftRowId(row?.id ?? null);
      // Its template's title shows in it.
      const name = titlePropertyId && row?.values[titlePropertyId]?.value;
      setDraftMadeTitle(typeof name === "string" ? name : "");
    });
    return made;
  }
  // A name is written by the view as it is then, after the next card's row:
  // a row made while another write lands comes back without its id.
  const latestNameRow = useRef(writeTitle);
  latestNameRow.current = writeTitle;
  function startDraft(groupKey: string, laneKey?: string, atTop = false) {
    setDraftGroup(draftKey(groupKey, laneKey));
    const shown = laneRows(groupKey, laneKey), whileSearched = searched?.() === true;
    if (whileSearched) clearSearch?.();
    draftPlace.current = { before: atTop ? shown[0]?.id : undefined, after: !atTop && whileSearched ? shown.at(-1)?.id : undefined,
      chained: false, serial: draftPlace.current.serial + 1 };
    previousDraft.current = null;
    // A fresh card, the one the press left still drawn (endDraft).
    setDraftSerial((serial) => serial + 1);
    startDraftRow(groupKey, laneKey);
  }
  function closeDraft() { setDraftGroup(null); setDraftRowId(null); }
  // A press that turned into a drag — a card's, or a box's from the board's empty room — is no press on what stood under
  // the card it left: that card goes as the drag begins, its row back among the cards a drop counts its place by and a
  // box chooses. Drawn on, it put a card dropped in its column one place early. A card still being named stays.
  function letGoLeftDraft() { if (leftSerial.current === draftPlace.current.serial) closeDraft(); }
  // Whatever ends the card, its row keeps the name typed.
  // `keepEmpty`: an empty card Enter started is made anyway, to be opened. `left`: by a press elsewhere or the focus going
  // on — its name is written at once, while the card stays drawn till that press is through: gone as the button went
  // down, what stood under it came up, and the first press on "+ 새 페이지" or on a card there reached nothing. One
  // opened by that press takes its place.
  function endDraft(groupKey: string, laneKey: string | undefined, title: string, next = false, keepEmpty = false, left = false) {
    const named = title !== (draftTitle(groupKey) ?? "");
    const lazy = !draftRow.current && draftPlace.current.chained;
    const made = draftRow.current ?? (lazy && (named || keepEmpty) ? makeDraftRow(groupKey, named ? title : draftTitle(groupKey) ?? "", laneKey) : Promise.resolve(null));
    const previous = previousDraft.current;
    if (next) {
      setDraftSerial((serial) => serial + 1);
      previousDraft.current = made; draftPlace.current = { ...draftPlace.current, chained: true };
      // The card Enter starts after one made after a searched card goes after this one.
      const { serial } = draftPlace.current, follows = (id?: string | null) => {
        if (id && draftPlace.current.after && draftPlace.current.serial === serial) draftPlace.current = { ...draftPlace.current, after: id };
      };
      if (draftRowId) follows(draftRowId); else void made.then((row) => follows(row?.id), () => undefined);
      draftRow.current = null; setDraftRowId(null); setDraftMadeTitle("");
    } else {
      draftRow.current = null; previousDraft.current = null;
      const { serial } = draftPlace.current;
      if (left) {
        leftSerial.current = serial;
        whenPressEnds(() => { if (draftPlace.current.serial === serial) closeDraft(); });
      } else closeDraft();
    }
    return made.then(async (row) => {
      if (!row) return lazy && previous ? previous.catch(() => null) : null;
      if (named && !lazy) {
        await new Promise((resolve) => requestAnimationFrame(resolve));
        latestNameRow.current(row.id, title);
      }
      return row;
    });
  }
  function draftFor(groupKey: string, laneKey?: string): BoardDraft {
    // One going after a card sits before the card that follows it, its own row aside.
    const { before, after } = draftPlace.current, rows = after ? laneRows(groupKey, laneKey).filter((row) => row.id !== draftRowId) : [];
    const following = after ? rows[rows.findIndex((row) => row.id === after) + 1]?.id : undefined;
    return {
      serial: draftSerial,
      before: before ?? (rows.some((row) => row.id === after) ? following : undefined),
      rowId: draftRowId ?? undefined,
      // A slot pressed on a card Enter started makes its row first.
      ensureRow: async () => {
        if (!draftRow.current) startDraftRow(groupKey, laneKey);
        const row = await (draftRow.current ?? Promise.resolve(null)).catch(() => null);
        return row?.id ?? null;
      },
      title: draftTitle(groupKey),
      madeTitle: draftMadeTitle,
      templateIcon,
      onDone: (title, next, escaped) => void endDraft(groupKey, laneKey, title, next, false, !next && !escaped).then((row) => { if (row && escaped) choose(row.id); }),
      onOpen: (title) => void endDraft(groupKey, laneKey, title, false, true).then((row) => { if (row) openRow(row.id); }),
      onMenu: (title, element) => void endDraft(groupKey, laneKey, title, false, true).then((row) => { if (row) openRowMenu(row.id, element); }),
    };
  }
  return { draftGroup, draftRowId, draftKey, startDraft, draftFor, letGoLeftDraft };
}
