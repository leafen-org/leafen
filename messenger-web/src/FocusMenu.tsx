// The rail's moon, Slack's focus mode: pressed, it goes on at once — the
// theme grays, badges shrink to dots, notifications pause and the status
// says so — with a card beside it for how long it lasts and the settings it
// goes by; pressed again, it goes off.
import { useEffect, useState } from "react";

import { act } from "./act";
import { CustomPause } from "./CustomPause";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { useMyPref } from "./myPrefs";
import { drawFocus } from "./palette";
import { untilWords } from "./Presence";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

// The end of a focus that lasts until it is turned off.
const FOR_GOOD = 253370764800;

/** Until when the reader focuses (unix seconds), 0 when they don't. */
export function useFocus() {
  const until = Number(useMyPref("focus_until") || 0);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 15_000);
    return () => window.clearInterval(timer);
  }, [until]);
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
            <SelectField
              id="m-focus-lasts"
              small
              label={t("focusLasts")}
              value={limited ? "kept" : "0"}
              onChange={(value) => {
                if (value === "custom") setCustom(true);
                else if (value !== "kept") start(Number(value));
              }}
              options={[
                ...(limited ? [{ value: "kept", label: untilWords(t, language, focus.until) }] : []),
                { value: "30", label: t("minutes30") },
                { value: "60", label: t("forOneHour") },
                { value: "120", label: t("hours2") },
                { value: "0", label: t("focusStays") },
                { value: "custom", label: t("customPause") },
              ]}
            />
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
