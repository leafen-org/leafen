// A placeholder standing in a canvas: a dashed box the width of the words with
// a mark, its title and what goes there. Whoever writes in the canvas presses
// it and puts the thing in its place; to a reader it only says what is missing.
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { useState } from "react";

import { Confirm } from "../Confirm";
import type { Words } from "../words";
import { askCanvas } from "./blockAsks";
import { useNames } from "./canvasNames";
import { placeOf, type PlaceKind } from "./placeholderKinds";
import "./placeholders.css";

export function PlaceholderBlock({ node, selected, editor }: NodeViewProps) {
  const { t } = useNames();
  const { kind, Icon, title, ...place } = placeOf(node.attrs.kind);
  const said = String(node.attrs.title ?? "").trim() || t(title);
  const about = "about" in place ? t(place.about) : "";
  const writes = editor.isEditable;
  const inside = (
    <>
      <span aria-hidden="true"><Icon size={16} /></span>
      <strong>{said}</strong>
      {writes && <small>{about}</small>}
    </>
  );
  return (
    <NodeViewWrapper className={`m-canvas-place${selected ? " m-chosen" : ""}`} data-drag-handle="">
      {writes
        ? <button type="button" aria-label={[said, about].filter(Boolean).join(". ")} onClick={() => askCanvas(editor, { ask: "fill", id: String(node.attrs.id ?? ""), kind })}>{inside}</button>
        : <div>{inside}</div>}
    </NodeViewWrapper>
  );
}

/** The title a placeholder is put in by: its kind's own word to begin with. */
export function PlaceAsk({ t, kind, onClose, onPut }: { t: Words; kind: PlaceKind; onClose: () => void; onPut: (title: string) => void }) {
  const word = t(placeOf(kind).word);
  const [title, setTitle] = useState(word);
  const put = () => title.trim() && (onClose(), onPut(title.trim()));
  return (
    <Confirm t={t} roomy className="m-place-ask" title={t("placeAskTitle", { kind: word })} no={t("close")} yes={t("insertWord")} off={!title.trim()} onClose={onClose} onYes={put}>
      <label className="m-place-title">
        <strong>{t("placeTitle")}</strong>
        <span>{t("placeTitleHelp")}</span>
        <input autoFocus value={title} maxLength={200} onChange={(event) => setTitle(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && (event.preventDefault(), put())} />
      </label>
    </Confirm>
  );
}

/** The address a link's placeholder is filled with. */
export function PlaceLinkAsk({ t, onClose, onPut }: { t: Words; onClose: () => void; onPut: (address: string) => void }) {
  const [address, setAddress] = useState("");
  const typed = address.trim();
  const whole = typed && !/^[a-z][a-z0-9+.-]*:/i.test(typed) ? `https://${typed}` : typed;
  // Only a web page has a card.
  const opens = /^https?:\/\/[^\s/]+/i.test(whole);
  const put = () => opens && (onClose(), onPut(whole));
  return (
    <Confirm t={t} roomy className="m-place-ask" title={t("addLink")} no={t("close")} yes={t("save")} off={!opens} onClose={onClose} onYes={put}>
      <label className="m-place-title">
        <input autoFocus type="url" value={address} aria-label={t("linkUrl")} placeholder="https://" onChange={(event) => setAddress(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && (event.preventDefault(), put())} />
      </label>
    </Confirm>
  );
}
