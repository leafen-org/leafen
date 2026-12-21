// Commenting on what the preview shows: which comments stand beside it and
// where, the part picked for a new one — words, an area of a picture, or a
// film's moment — and sending one, once the people it names may open the file.
import { useEffect, useLayoutEffect, useMemo, useState, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import type { DriveFile } from "../api";
import { sharingApi } from "../share/sharingApi";
import { useDriveIfAny } from "../state";
import { boxesOf, regionsOf, type Box, type Region } from "./anchors";
import { AccessForNamed } from "./CommentDialogs";
import { commentBody, namedIn, regionsOfComment, timeOf, useComments, type CommentsShown, type Draft } from "./comments";
import type { Tools } from "./kinds";
import { filmTo, stopFilm, type Stamp } from "./MediaView";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { previewApi, type DriveComment } from "./previewApi";

/** A failure no one is told of. */
const unsaid = () => undefined;
const topOf = (boxes: Box[] | undefined) => (boxes?.length ? Math.min(...boxes.map((box) => box.top)) : 0);

export function useCommenting({ file, doc, select, pages, drawn, zoom, room, off, timed = false }: {
  file: DriveFile | null;
  doc: RefObject<HTMLDivElement | null>;
  /** What of the document a comment is made on by picking it: none for a kind it is made on whole. */
  select: Tools["select"];
  pages: number;
  /** Changes as the document is drawn anew, so its parts are found again. */
  drawn: number;
  zoom: number;
  room: object;
  /** Nothing is shown to comment on. */
  off: boolean;
  /** A film: its comments are made at the moment it is at, or on the whole of it, as the original's. */
  timed?: boolean;
}) {
  // Read with no sign-in, a file's comments are only read (link/LinkFile.tsx): no drive is round it to tell of a failure.
  const drive = useDriveIfAny();
  const fail = drive?.fail ?? unsaid;
  const { comments, change } = useComments(file?.id, fail);
  const [shown, setShown] = useState<CommentsShown>("open");
  const [active, setOpen] = useState<string | null>(null);
  const [picking, setPicking] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [selected, setSelected] = useState<{ draft: Draft; top: number } | null>(null);
  const [area, setArea] = useState<Box | null>(null);
  const allowed = file !== null && !off && !file.trashed && file.capabilities?.canComment !== false;
  const visible = useMemo(
    () => (shown === "hidden" || off ? [] : comments.filter((comment) => shown === "all" || !comment.resolved || comment.id === active)),
    [comments, shown, active, off],
  );
  const [marks, setMarks] = useState<Map<string, Box[]>>(new Map());
  useLayoutEffect(() => {
    const box = doc.current;
    if (!box) return;
    const next = new Map<string, Box[]>();
    for (const comment of visible) next.set(comment.id, boxesOf(box, regionsOfComment(comment)));
    if (draft) next.set("draft", boxesOf(box, draft.regions));
    setMarks((was) => (JSON.stringify([...was]) === JSON.stringify([...next]) ? was : next));
  }, [visible, draft, drawn, zoom, room]);
  // A film's cards have no part to stand by: they stand one under another, those at moments in the order of their moments, then those on the whole.
  const moments = useMemo(() => {
    const at = new Map<string, number>(visible.flatMap((comment) => ((time) => (time === undefined ? [] : [[comment.id, time] as const]))(timeOf(regionsOfComment(comment)))));
    const draftAt = draft ? timeOf(draft.regions) : undefined;
    const ranked = [...visible.map((comment) => ({ id: comment.id, time: at.get(comment.id) })), ...(draft ? [{ id: "draft", time: draftAt }] : [])]
      .sort((a, b) => (a.time ?? Infinity) - (b.time ?? Infinity));
    const numbered = ranked.filter((one) => one.time !== undefined);
    return {
      rank: new Map(ranked.map((one, index) => [one.id, index])),
      stamps: numbered.map((one, index): Stamp => ({ id: one.id, time: one.time ?? 0, n: index + 1, on: one.id === active || one.id === "draft" })),
      at, draftAt,
    };
  }, [visible, draft, active]);
  const tops = useMemo(
    () => new Map(visible.map((comment) => [comment.id, timed ? (moments.rank.get(comment.id) ?? 0) : topOf(marks.get(comment.id))])),
    [visible, marks, timed, moments],
  );
  /** Opens a comment to read; one at a film's moment takes the film there, as the original's. */
  const setActive = (id: string | null) => {
    setOpen(id);
    const time = id === null ? undefined : moments.at.get(id);
    if (time !== undefined) filmTo(time);
  };
  useEffect(() => {
    if (!active) return;
    doc.current?.parentElement?.querySelector(`[data-mark="${CSS.escape(active)}"], [data-card="${CSS.escape(active)}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active, comments.length]);
  const begin = (from: Draft) => {
    setDraft(from);
    setSelected(null);
    setActive(null);
    setPicking(false);
    if (shown === "hidden") setShown("open");
    window.getSelection()?.removeAllRanges();
  };
  /** The comment button: starts picking a part, or a comment where there is none to pick; pressed again, lets go. */
  const start = () => {
    if (!allowed) return;
    if (draft || picking) return (setDraft(null), setPicking(false));
    if (selected) return begin(selected.draft);
    // A film takes one at the moment it stops at, as the original's; another kind with no part to pick, one on the whole of it.
    if (timed) return begin({ regions: [{ time: stopFilm() }] });
    if (!select) return begin({ regions: [] });
    setPicking(true);
  };
  /** A film's comment button's other ways, as the original's ▾: at the moment it is at, or on the whole file. */
  const kinds: MenuItem[] | undefined = timed && allowed
    ? [
        { label: t("comment.withTime"), onSelect: () => begin({ regions: [{ time: stopFilm() }] }) },
        { label: t("comment.onWholeFile"), onSelect: () => begin({ regions: [] }) },
      ]
    : undefined;
  const onSelected = () => {
    if (select !== "text" || !allowed) return;
    window.setTimeout(() => {
      const box = doc.current;
      const found = box && regionsOf(box, window.getSelection());
      if (!box || !found) return setSelected(null);
      if (picking) return begin({ regions: found.regions, words: found.words });
      const range = window.getSelection()!.getRangeAt(0).getBoundingClientRect();
      setSelected({ draft: { regions: found.regions, words: found.words }, top: range.top - box.getBoundingClientRect().top + range.height / 2 });
    });
  };
  /** Draws out the part of a picture a comment is about. */
  const onArea = (event: ReactPointerEvent) => {
    const box = doc.current;
    const picture = box?.querySelector<HTMLElement>('[data-page="0"]');
    if (!picking || select !== "area" || event.button !== 0 || !box || !picture) return;
    event.preventDefault();
    const origin = box.getBoundingClientRect();
    const within = picture.getBoundingClientRect();
    const hold = (x: number, y: number) => [Math.max(within.left, Math.min(within.right, x)), Math.max(within.top, Math.min(within.bottom, y))] as const;
    const from = hold(event.clientX, event.clientY);
    const rectTo = (move: { clientX: number; clientY: number }) => {
      const to = hold(move.clientX, move.clientY);
      return { left: Math.min(from[0], to[0]), top: Math.min(from[1], to[1]), width: Math.abs(to[0] - from[0]), height: Math.abs(to[1] - from[1]) };
    };
    const move = (moved: PointerEvent) => {
      const rect = rectTo(moved);
      setArea({ ...rect, left: rect.left - origin.left, top: rect.top - origin.top });
    };
    const stop = (up: PointerEvent) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      setArea(null);
      const rect = rectTo(up);
      if (rect.width < 6 || rect.height < 6) return;
      const region: Region = { page: 0, rect: { x: (rect.left - within.left) / within.width, y: (rect.top - within.top) / within.height, w: rect.width / within.width, h: rect.height / within.height } };
      begin({ regions: [region] });
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
  };
  /** Lets the people a comment names who can't open the file yet open it, where the person says so. */
  const access = async (text: string): Promise<boolean> => {
    const named = namedIn(text);
    if (!file || !drive || !named.length || file.capabilities?.canShare === false) return true;
    const without = await sharingApi.withoutAccess(file.id, named);
    if (!without.length) return true;
    return new Promise((answer) => drive.openDialog(<AccessForNamed file={file} people={without} onAnswer={answer} />));
  };
  const send = async (work: () => Promise<unknown>, text: string) => {
    try {
      if (!(await access(text))) return false;
    } catch (error) {
      fail(error);
      return false;
    }
    return change(work);
  };
  const onDraft = (text: string, assignee: string | null) =>
    send(async () => {
      if (!file || !draft) return;
      const made = await previewApi.createComment(file.id, { ...commentBody(draft, text, file.headRevisionId, pages), ...(assignee ? { assigneeEmailAddress: assignee } : {}) });
      setDraft(null);
      setActive(made.id);
    }, text);
  const onReply = (on: DriveComment, text: string, assignee: string | null) =>
    send(() => previewApi.reply(file?.id ?? "", on.id, { content: text, ...(assignee ? { assigneeEmailAddress: assignee } : {}) }), text);
  /** Lets go of what is being picked or written, saying whether there was any. */
  const letGo = (): boolean => {
    if (!picking && !draft && !selected) return false;
    setPicking(false);
    setDraft(null);
    setSelected(null);
    return true;
  };
  const reset = () => {
    letGo();
    setActive(null);
  };
  const draftTop = timed ? (moments.rank.get("draft") ?? 0) : topOf(marks.get("draft"));
  return {
    allowed, shown, setShown, active, setActive, picking, setPicking, draft, setDraft, selected, begin, start, letGo, reset,
    visible, marks, tops, area, draftTop, beside: visible.length > 0 || draft !== null,
    onSelected, onArea, onDraft, onReply, change, timed, kinds, stamps: moments.stamps,
    draftCard: draft ? { top: draftTop, time: moments.draftAt } : null,
  };
}

export type Commenting = ReturnType<typeof useCommenting>;
