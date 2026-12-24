// A canvas's right margin: at the end of a block the emoji put on it and how
// many — pressed, each with who put it there, and putting on another —, and how
// many comments it has — a clock where only one of the reader's own waits to be
// made —; or, the pointer on it, a button for each that puts the
// first. Nothing comes in at the right of what is there already: a button stays
// where it was reached for.
import type { Editor } from "@tiptap/core";
import { useEffect, useRef, useState, type RefObject } from "react";

import type { Talk } from "../Comments";
import { emojiTitle } from "../emoji";
import { EmojiFace } from "../EmojiFace";
import * as I from "../icons";
import { Catch } from "../Under";
import type { Words } from "../words";
import type { Talking } from "./CanvasTalks";
import { saidKey, type Said } from "./talkWords";
import type { Over } from "./useBlockOver";
import type { Reacted } from "./useCanvasReactions";

/** Words an emoji is being picked for, and where the pick stands. */
export type Reacting = { anchor: string; quote: string; at: DOMRect } | null;

export function CanvasMargin(props: {
  t: Words;
  editor: Editor;
  box: RefObject<HTMLDivElement | null>;
  over: Over | null;
  me: string;
  // Whether the reader may comment and react, not only look.
  says: boolean;
  talks: Talk[];
  // The comments of the reader's own waiting to begin a thread.
  waiting: { anchor: string; quote?: string }[];
  talking: Talking;
  onOpen: (talking: Talking) => void;
  reactions: Reacted[];
  onReact: (one: { anchor: string; name: string; quote: string }) => void;
  reacting: Reacting;
  onReacting: (reacting: Reacting) => void;
}) {
  const { t, editor, box, over, reactions, reacting } = props;
  const open = props.talks.filter((talk) => !talk.first.resolved && talk.first.anchor);
  const [places, setPlaces] = useState<Record<string, number>>({});
  const [seeing, setSeeing] = useState("");
  const anchors = [...new Set([...open.map((talk) => talk.first.anchor), ...reactions.map((one) => one.anchor), ...props.waiting.map((one) => one.anchor).filter(Boolean)])].join(",");
  // Where each such block stands, as the canvas changes under them.
  useEffect(() => {
    const page = box.current;
    if (!page || !anchors) return setPlaces({});
    const look = () => {
      const from = page.getBoundingClientRect().top - page.scrollTop;
      const next: Record<string, number> = {};
      for (const anchor of anchors.split(",")) {
        const block = page.querySelector(`[data-id="${CSS.escape(anchor)}"]`);
        if (block) next[anchor] = block.getBoundingClientRect().top - from;
      }
      setPlaces(next);
    };
    look();
    const sized = new ResizeObserver(look);
    sized.observe(editor.view.dom);
    editor.on("update", look);
    return () => {
      sized.disconnect();
      editor.off("update", look);
    };
  }, [editor, box, anchors]);
  // The words commented or reacted on, and those a comment is being written or an emoji picked for.
  const { talking } = props;
  const lit = talking && typeof talking === "object" && "talk" in talking ? talking.talk : "";
  const said: Said[] = [
    ...open.map(({ first }) => ({ anchor: first.anchor!, quote: first.quote ?? "", talk: first.id, rest: first.id !== lit })),
    ...reactions.map((one) => ({ anchor: one.anchor, quote: one.quote, talk: "", reacted: one.anchor !== seeing })),
  ];
  if (talking && typeof talking === "object" && "anchor" in talking) said.push({ anchor: talking.anchor, quote: talking.quote, talk: "" });
  if (reacting) said.push({ anchor: reacting.anchor, quote: reacting.quote, talk: "" });
  const saying = JSON.stringify(said);
  useEffect(() => {
    if (!editor.isDestroyed) editor.view.dispatch(editor.state.tr.setMeta(saidKey, JSON.parse(saying)).setMeta("addToHistory", false));
  }, [editor, saying]);
  const opening = useRef(props.onOpen);
  opening.current = props.onOpen;
  useEffect(() => {
    const page = box.current;
    const press = (event: MouseEvent) => {
      const talk = (event.target as HTMLElement).closest<HTMLElement>("[data-talk]")?.dataset.talk;
      if (talk && window.getSelection()?.isCollapsed) opening.current({ talk });
    };
    page?.addEventListener("click", press);
    return () => page?.removeEventListener("click", press);
  }, [box]);
  const pick = (button: HTMLElement, anchor: string, quote: string) => (setSeeing(""), props.onReacting({ anchor, quote, at: button.getBoundingClientRect() }));
  const lines = { ...places, ...(over?.id && !(over.id in places) ? { [over.id]: over.top } : {}) };
  return (
    <>
      {Object.entries(lines).map(([anchor, top]) => {
        const here = open.filter((talk) => talk.first.anchor === anchor);
        const count = here.reduce((sum, talk) => sum + 1 + talk.replies.length, 0);
        const put = reactions.filter((one) => one.anchor === anchor);
        const total = put.reduce((sum, one) => sum + one.users.length, 0);
        const pointed = over?.id === anchor;
        const later = props.waiting.find((one) => one.anchor === anchor);
        const words = pointed ? over.words : "";
        return (
          <div key={anchor} className="m-canvas-margin" style={{ top }}>
            {total > 0 ? (
              <button type="button" className="m-canvas-talk m-canvas-put" aria-label={t("seeReactions")} title={t("seeReactions")} aria-expanded={seeing === anchor} onClick={() => setSeeing(seeing === anchor ? "" : anchor)}>
                {put.slice(0, 3).map((one) => <EmojiFace key={one.name} name={one.name} />)} {total}
              </button>
            ) : pointed && props.says && count === 0 && (
              <button type="button" className="m-canvas-talk" aria-label={t("reactToSection")} title={t("reactToSection")} onClick={(event) => pick(event.currentTarget, anchor, words)}><I.Smile size={16} /></button>
            )}
            {count > 0 ? (
              <button type="button" className="m-canvas-talk" aria-label={t("commentCount", { count })} title={t("commentCount", { count })} onClick={() => props.onOpen(here.length === 1 ? { talk: here[0]!.first.id } : "all")}>
                <I.Thread size={16} /> {count}
              </button>
            ) : later ? (
              <button type="button" className="m-canvas-talk" aria-label={t("tabScheduled")} title={t("tabScheduled")} onClick={() => props.onOpen({ anchor, quote: later.quote ?? "" })}><I.Clock size={16} /></button>
            ) : pointed && props.says && total === 0 && (
              <button type="button" className="m-canvas-talk" aria-label={t("addComment")} title={t("addComment")} onClick={() => props.onOpen({ anchor, quote: words })}><I.Thread size={16} /></button>
            )}
            {seeing === anchor && total > 0 && (
              <>
                <Catch onClose={() => setSeeing("")} />
                <div className="m-canvas-pills" role="dialog" aria-label={t("seeReactions")}>
                  {put.map((one) => {
                    const mine = one.users.includes(props.me);
                    return (
                      <button
                        key={one.name}
                        type="button"
                        className={`m-reaction${mine ? " m-mine" : ""}`}
                        aria-pressed={mine}
                        disabled={!props.says && !mine}
                        aria-label={t("reactionPill", { count: one.users.length, emoji: emojiTitle(one.name, true) })}
                        onClick={() => props.onReact(one)}
                      >
                        <span><EmojiFace name={one.name} /></span>
                        <span>{one.users.length}</span>
                      </button>
                    );
                  })}
                  {props.says && <button type="button" className="m-reaction" aria-label={t("addReaction")} title={t("addReaction")} onClick={(event) => pick(event.currentTarget, anchor, put[0]!.quote)}><I.Smile size={14} /></button>}
                </div>
              </>
            )}
          </div>
        );
      })}
    </>
  );
}
