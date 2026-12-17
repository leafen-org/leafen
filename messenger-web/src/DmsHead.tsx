// The DMs tab's head and card, as Slack's: "다이렉트 메시지 ▾" opens a menu —
// "VIP 관리" (환경설정 › VIP) and "대화 필터링 ›", all people, the reader's
// organization's or those of others only —, and under its find field the
// "🐋 빠진 사람은 없나요?" card asks the reader to add coworkers (the
// invitation window).
import { useState } from "react";

import { EmojiFace } from "./EmojiFace";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Submenu, SubmenuRow } from "./Submenu";
import { Catch } from "./Under";
import type { Words } from "./words";

/** Whose direct messages the list shows. */
export type DmsWho = "all" | "internal" | "external";

const WHO: [DmsWho, "dmsFilterAll" | "dmsFilterInternal" | "dmsFilterExternal"][] = [
  ["all", "dmsFilterAll"],
  ["internal", "dmsFilterInternal"],
  ["external", "dmsFilterExternal"],
];

export function DmsHeadMenu({ t, who, onWho }: { t: Words; who: DmsWho; onWho: (who: DmsWho) => void }) {
  const [open, setOpen] = useState(false);
  const [sub, setSub] = useState(false);
  const close = () => (setOpen(false), setSub(false));
  return (
    <span className="m-menu-holder m-dms-title">
      <button type="button" aria-haspopup="menu" aria-expanded={open} onClick={() => (open ? close() : setOpen(true))}>
        <h1>{t("directMessages")}</h1>
        <I.Caret size={12} />
      </button>
      {open && <Catch onClose={close} />}
      {open && (
        <div className="m-menu m-dms-menu" role="menu">
          <button type="button" role="menuitem" onClick={() => (close(), broadcast({ type: "open_preferences", section: "vip" }))}>
            <span>{t("dmsVip")}</span>
          </button>
          <SubmenuRow open={sub} onOpen={() => setSub(true)} onClose={() => setSub(false)} row={<><span>{t("dmsFilter")}</span><I.CaretRight size={12} /></>}>
            <Submenu>
              {WHO.map(([value, word]) => (
                <button key={value} type="button" role="menuitemradio" aria-checked={who === value} onClick={() => (close(), onWho(value))}>
                  <span className="m-menu-check">{who === value && <I.Check size={14} />}</span>
                  <span className="m-menu-words">{t(word)}</span>
                </button>
              ))}
            </Submenu>
          </SubmenuRow>
        </div>
      )}
    </span>
  );
}

/** "빠진 사람은 없나요?": the whole team added, the conversation begun. */
export function MissingCard({ t }: { t: Words }) {
  return (
    <div className="m-dms-missing">
      <span className="m-dms-missing-face"><EmojiFace name="whale" /></span>
      <div>
        <p><strong>{t("dmsMissing")}</strong> {t("dmsMissingText")}</p>
        <button type="button" className="m-outline" onClick={() => broadcast({ type: "open_invite" })}>{t("dmsAddCoworkers")}</button>
      </div>
    </div>
  );
}
