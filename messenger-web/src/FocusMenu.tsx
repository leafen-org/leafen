// The rail's moon, Slack's focus mode: pressed, it goes on at once — the
// theme grays, badges shrink to dots, notifications pause and the status
// says so — with a card beside it for how long it lasts and the settings it
// goes by; pressed again, it goes off.
import { useCallback, useEffect, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { CustomPause } from "./CustomPause";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { drawFocus } from "./palette";
import { untilWords } from "./Presence";
import type { Words } from "./words";

// The end of a focus that lasts until it is turned off.
const FOR_GOOD = 253370764800;

/** Until when the reader focuses (unix seconds), 0 when they don't. */
export function useFocus() {
  const [until, setUntil] = useState(0);
  const load = useCallback(async () => {
    const answer = await callMethod("users.prefs.get");
    if (answer.ok) setUntil(Number((answer.prefs as Record<string, string>).focus_until ?? 0));
  }, []);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    void load();
    const timer = window.setInterval(() => setNow(Date.now()), 15_000);
    return () => window.clearInterval(timer);
  }, [load]);
  useLive((event) => {
    if (event.type === "pref_change" && event.name === "focus_until") {
      setUntil(Number(event.value || 0));
      setNow(Date.now());
    }
  });
  const on = until * 1000 > now;
  useEffect(() => drawFocus(on), [on]);
  return { on, until: on ? until : 0 };
}

export function FocusMenu({ t, language }: { t: Words; language: string }) {
  const focus = useFocus();
  const [open, setOpen] = useState(false);
  const [custom, setCustom] = useState(false);
  const start = (minutes: number) => void act("users.setFocus", { num_minutes: String(minutes) });
  const toggle = () => {
    if (focus.on) {
      setOpen(false);
      void act("users.endFocus");
    } else {
      setOpen(true);
      start(0);
    }
  };
  const limited = focus.until > 0 && focus.until < FOR_GOOD;
  return (
    <span className="m-menu-holder">
      <button
        type="button"
        className={`m-rail-round m-moon${focus.on ? " m-on" : ""}`}
        aria-label={t(focus.on ? "focusOff" : "focusOn")}
        aria-pressed={focus.on}
        title={focus.on ? undefined : `${t("focusOn")}\n${t("focusHint")}`}
        onClick={toggle}
      >
        <I.Moon size={18} filled={focus.on} />
      </button>
      {open && focus.on && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <div className="m-menu m-focus-card" role="dialog" aria-label={t("focusIsOn")}>
            <div className="m-focus-head">
              <strong>{t("focusIsOn")}</strong>
              <button
                type="button"
                className="m-icon-button"
                aria-label={t("focusSettings")}
                onClick={() => {
                  setOpen(false);
                  broadcast({ type: "open_preferences", section: "availability" });
                }}
              >
                <I.Gear size={18} />
              </button>
            </div>
            <div className="m-focus-calm">
              <span aria-hidden="true">🔭</span>
              <span>
                <strong>{t("focusCalm")}</strong>
                <small>{t("notificationsPaused")}</small>
              </span>
            </div>
            <label className="m-field-label" htmlFor="m-focus-lasts">{t("focusLasts")}</label>
            <select
              id="m-focus-lasts"
              className="m-status-lasts"
              value={limited ? "kept" : "0"}
              onChange={(event) => {
                if (event.target.value === "custom") setCustom(true);
                else if (event.target.value !== "kept") start(Number(event.target.value));
              }}
            >
              {limited && <option value="kept">{untilWords(t, language, focus.until)}</option>}
              <option value="30">{t("minutes30")}</option>
              <option value="60">{t("forOneHour")}</option>
              <option value="120">{t("hours2")}</option>
              <option value="0">{t("focusStays")}</option>
              <option value="custom">{t("customPause")}</option>
            </select>
          </div>
        </>
      )}
      {custom && (
        <CustomPause
          t={t}
          language={language}
          title={t("focusLasts")}
          onClose={() => setCustom(false)}
          onPause={(minutes) => {
            setCustom(false);
            start(minutes);
          }}
        />
      )}
    </span>
  );
}
