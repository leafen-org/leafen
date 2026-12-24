// The workspace made its own, in tabs: its emoji (the three reactions one press
// on a message gives, and its own emoji), automated messages, its icon, the
// statuses it suggests and its channel prefixes.
import { useEffect, useState } from "react";

import { callMethod } from "./adminCalls";
import { EmojiFace } from "../EmojiFace";
import { EmojiPicker } from "../EmojiPicker";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { statusWords } from "../Presence";
import { SelectField } from "../SelectField";
import type { TeamPrefs } from "../teamWire.generated";
import { Under } from "../Under";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { AutomatedParts } from "./AutomatedParts";
import { QuickExample } from "./QuickExample";
import { CustomEmoji } from "./CustomEmoji";
import { WorkspaceIconPart } from "./WorkspaceIconPart";

type Preset = TeamPrefs["custom_status_presets"][number];
type Tab = "emoji" | "replies" | "icon" | "status" | "prefixes";
const TABS: [Tab, Word][] = [["emoji", "customizeEmoji"], ["replies", "autoReplies"], ["icon", "customizeIcon"], ["status", "customizeStatus"], ["prefixes", "prefixTitle"]];
const LASTS: [string, Word][] = [
  ["no_expiration", "lastsNever"], ["thirty_minutes", "minutes30"], ["one_hour", "forOneHour"], ["four_hours", "hours4"], ["all_day", "today"], ["this_week", "thisWeek"],
];

export default function Customize(shared: AdminShared) {
  const { t, say } = shared;
  const [quick, setQuick] = useState<string[]>([]);
  const [presets, setPresets] = useState<Preset[]>([]);
  const [picking, setPicking] = useState("");
  const [tab, setTab] = useState<Tab>(TABS.find(([id]) => id === shared.tab)?.[0] ?? "emoji");
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("team.prefs.get").then((answer) => {
      if (!answer.ok) return setWhy(answer.error);
      const prefs = answer.prefs;
      setQuick(prefs.quick_reactions);
      setPresets(prefs.custom_status_presets);
    });
  }, []);
  const save = async (args: Record<string, unknown>) => {
    const answer = await callMethod("admin.customize.set", Object.fromEntries(Object.entries(args).map(([name, value]) => [name, JSON.stringify(value)])));
    setWhy(answer.ok ? "" : answer.error);
    if (answer.ok) say(t("adminSaved"));
  };
  const change = (at: number, next: Partial<Record<0 | 1 | 2 | 3, string>>) =>
    setPresets(presets.map((one, i) => (i === at ? (Object.assign([...one], next) as Preset) : one)));
  const face = (key: string, name: string, label: string, onPick: (name: string) => void) => (
    <span key={key} className="m-menu-holder">
      <button type="button" className="m-outline m-emoji-button" aria-label={label} aria-expanded={picking === key} onClick={() => setPicking(picking === key ? "" : key)}>
        <EmojiFace name={name} />
      </button>
      {picking === key && (
        <Under plain label={label} onClose={() => setPicking("")}>
          <EmojiPicker t={t} onClose={() => setPicking("")} onPick={(picked) => (setPicking(""), onPick(picked))} />
        </Under>
      )}
    </span>
  );
  return (
    <>
      <AdminHead title={t("customizeTitle")} help={t("adminCustomizeHelp")} />
      <div className="m-tabs" role="tablist">
        {TABS.map(([id, word]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>)}
      </div>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {quick.length > 0 && (
        <div className="m-app-parts">
          {tab === "emoji" && <section className="m-app-part">
            <h2>{t("quickReactions")}</h2>
            <p className="m-dim">{t("quickReactionsHelp")}</p>
            <div className="m-app-buttons">
              {quick.map((name, at) => face(`quick-${at}`, name, t("quickReaction", { count: at + 1 }), (picked) => {
                const next = quick.map((one, i) => (i === at ? picked : one));
                setQuick(next);
                void save({ quick_reactions: next });
              }))}
            </div>
            <QuickExample t={t} quick={quick} />
          </section>}
          {tab === "emoji" && <CustomEmoji {...shared} />}
          {tab === "icon" && (
            <section className="m-app-part">
              <p className="m-dim">{t("customizeIconHelp")}</p>
              <WorkspaceIconPart t={t} place={shared.place} workspace={shared.workspace} upload={t("customizeUploadIcon")} />
            </section>
          )}
          {tab === "status" && <section className="m-app-part">
            <h2>{t("suggestedStatuses")}</h2>
            <p className="m-dim">{t("suggestedStatusesHelp")}</p>
            <form onSubmit={(event) => (event.preventDefault(), void save({ custom_status_presets: presets }))}>
              {presets.map((one, at) => (
                <div key={at} className="m-admin-preset">
                  {face(`status-${at}`, one[0], t("statusEmoji"), (picked) => change(at, { 0: `:${picked}:` }))}
                  <input value={statusWords(t, one[1], one[2])} maxLength={100} required aria-label={t("whatStatus")} onChange={(event) => change(at, { 1: event.target.value, 2: "" })} />
                  <SelectField small label={t("clearAfter")} value={one[3]} onChange={(last) => change(at, { 3: last })} options={LASTS.map(([id, word]) => ({ value: id, label: t(word) }))} />
                  <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => setPresets(presets.filter((_, i) => i !== at))}><I.Close size={16} /></button>
                </div>
              ))}
              <div className="m-app-buttons">
                {presets.length < 5 && <button type="button" className="m-plain" onClick={() => setPresets([...presets, [":speech_balloon:", "", "", "no_expiration"]])}>{t("addStatus")}</button>}
                <button type="submit" className="m-green">{t("save")}</button>
              </div>
            </form>
          </section>}
          {(tab === "replies" || tab === "prefixes") && <AutomatedParts {...shared} only={tab} />}
        </div>
      )}
    </>
  );
}
