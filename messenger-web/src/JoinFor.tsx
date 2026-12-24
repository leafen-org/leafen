// Joining a channel for a while: beside the join button a caret ("일시적으로
// 채널에 참여") whose menu — "참여…": 오늘만 · 48시간 동안 · 1주 동안 — joins
// until then, after which the reader leaves it; and the bar a temporary member
// sees above the box, whose link keeps the membership.
import { useState } from "react";

import * as I from "./icons";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

type While = "today" | "twoDays" | "week";

/** When joining for a while ends, in unix seconds: today's last minute, or
 * 48 hours or a week from now. */
export function joinUntil(choice: While, now = new Date()): number {
  if (choice === "today") {
    const end = new Date(now);
    end.setHours(23, 59, 0, 0);
    return Math.floor(end.getTime() / 1000);
  }
  return Math.floor(now.getTime() / 1000) + (choice === "twoDays" ? 48 : 24 * 7) * 3600;
}

/** The join button and its caret's menu. */
export function JoinSplit(props: { t: Words; label: string; green?: boolean; onJoin: (until?: number) => void }) {
  const { t } = props;
  const [open, setOpen] = useState(false);
  const look = props.green ? "m-green" : "m-outline";
  return (
    <div className="m-menu-holder m-join-split" role="group" aria-label={t("joinActions")}>
      <button type="button" className={look} onClick={(event) => (event.stopPropagation(), props.onJoin())}>{props.label}</button>
      <button type="button" className={look} aria-label={t("joinForAWhile")} aria-expanded={open} onClick={(event) => (event.stopPropagation(), setOpen(!open))}>
        <I.Caret size={14} />
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={(event) => (event.stopPropagation(), setOpen(false))} />
          <div className="m-menu m-join-menu" role="menu">
            <div className="m-menu-group">{t("joinFor")}</div>
            {(["today", "twoDays", "week"] as const).map((choice) => (
              <button
                key={choice}
                type="button"
                role="menuitem"
                onClick={(event) => {
                  event.stopPropagation();
                  setOpen(false);
                  props.onJoin(joinUntil(choice));
                }}
              >
                {t(({ today: "joinToday", twoDays: "joinTwoDays", week: "joinWeek" } as const)[choice])}
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

/** "이용 중인 임시 멤버십은 오후 11:59에 만료됩니다. 계속 이용하시겠어요?" — the
 * time alone when it ends today, its day too when later. */
export function TemporaryBar(props: { t: Words; language: string; until: number; onKeep: () => void }) {
  const at = new Date(props.until * 1000);
  const today = at.toDateString() === new Date().toDateString();
  const when = new Intl.DateTimeFormat(props.language, today ? clockShape() : { month: "long", day: "numeric", ...clockShape() }).format(at);
  return (
    <div className="m-temporary-bar">
      <I.Hourglass size={16} />
      <span>{today ? props.t("temporaryEnds", { when }) : props.t("temporaryEndsOn", { date: when })}</span>
      <button type="button" className="m-marker-link" onClick={props.onKeep}>{props.t("temporaryKeep")}</button>
    </div>
  );
}
