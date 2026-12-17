// The sidebar's "대화 일괄 관리" (its gear's bulk management), as Slack's:
// every conversation row gets a box, a press ticks it, and a bar at the
// sidebar's foot says how many are ticked — "선택 지우기" unticks them —,
// moves them together to Starred or a section (or a new one), leaves or
// closes them, and its ✓ ends it.
import { useState } from "react";

import "./bulk.css";

import { act } from "./act";
import { callMethod } from "./api";
import { MoveLines } from "./HeaderMenus";
import * as I from "./icons";
import { isDirect } from "./SectionDialogs";
import type { Sections } from "./useSections";
import { Catch } from "./Under";
import type { Words } from "./words";

/** A ticked row's conversation: a person shown with no direct message yet
 * is ticked by their ID, and theirs is opened to move it. */
async function conversationOf(id: string): Promise<string> {
  if (!id.startsWith("U")) return id;
  const answer = await callMethod("conversations.open", { users: id });
  return answer.ok ? (answer.channel?.id ?? "") : "";
}

export function BulkBar(props: {
  t: Words;
  sections: Sections;
  chosen: string[];
  // The ticked channels the reader can't leave (the general one, an archived one).
  kept: (id: string) => boolean;
  onClear: () => void;
  onDone: () => void;
}) {
  const { t, sections: sx, chosen } = props;
  const [moving, setMoving] = useState(false);
  const own = sx.sections.filter((one) => one.type === "standard");
  const ids = async () => (await Promise.all(chosen.map(conversationOf))).filter(Boolean);
  const toSection = async (section: string | null) => {
    const all = await ids();
    props.onClear();
    const target = own.find((one) => one.id === section);
    if (target) return sx.move(target.id, all, isDirect, t("sectionMovedMany", { count: all.length, section: target.name }));
    // Ticking the section they are in takes them out of it, to their own.
    for (const type of ["channels", "direct_messages"] as const) {
      const back = all.filter((id) => isDirect(id) === (type === "direct_messages"));
      if (back.length > 0) await sx.move(sx.sections.find((one) => one.type === type)?.id ?? type, back, isDirect);
    }
  };
  const star = async (add: boolean) => {
    const all = await ids();
    props.onClear();
    for (const id of all) await act(add ? "stars.add" : "stars.remove", { channel: id });
  };
  // Channels are left; direct messages and groups closed, as each row's own menu does.
  const leave = async () => {
    const all = (await ids()).filter((id) => !props.kept(id));
    props.onClear();
    for (const id of all) await act(isDirect(id) ? "conversations.close" : "conversations.leave", { channel: id });
  };
  const here = (section: string) => chosen.length > 0 && chosen.every((id) => own.find((one) => one.id === section)?.ids.includes(id));
  return (
    <div className="m-bulk-bar" role="region" aria-label={t("bulkManage")}>
      <p>
        {t("bulkChosen", { count: chosen.length })}
        {chosen.length > 0 && (
          <>
            {" | "}
            <button type="button" className="m-link-button" onClick={props.onClear}>{t("bulkClear")}</button>
          </>
        )}
      </p>
      <div className="m-bulk-buttons">
        {chosen.length === 0 ? (
          <button type="button" className="m-outline" onClick={() => sx.setDialog({ kind: "new" })}>{t("bulkNewSection")}</button>
        ) : (
          <span className="m-menu-holder">
            <button type="button" className="m-outline" aria-expanded={moving} onClick={() => setMoving(!moving)}>{t("moveTo")}</button>
            {moving && <Catch onClose={() => setMoving(false)} />}
            {moving && (
              <div className="m-menu m-move-menu m-bulk-move" role="menu">
                <MoveLines
                  t={t}
                  starred={false}
                  onStar={(add) => void star(add)}
                  onDone={() => setMoving(false)}
                  move={{
                    places: own.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: here(one.id) })),
                    onMove: (section) => void toSection(section),
                    onNewSection: () => void ids().then((all) => (props.onClear(), sx.setDialog({ kind: "new", moving: all }))),
                  }}
                />
              </div>
            )}
          </span>
        )}
        <button type="button" className="m-outline" onClick={() => chosen.length > 0 && void leave()}>{t("bulkLeave")}</button>
        <button type="button" className="m-green m-bulk-done" aria-label={t("bulkDone")} title={t("bulkDone")} onClick={props.onDone}>
          <I.Check size={18} />
        </button>
      </div>
    </div>
  );
}
