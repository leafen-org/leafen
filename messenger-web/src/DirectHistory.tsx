// "대화 내역을 포함하시겠습니까?", the second window of adding people to a
// direct message: which of its history those added may read — none, from today
// (its choice at first), from its beginning, or from a day picked between them
// —, what that holds shown under it, and that once included it can't be undone.
// Its history moves into the group of them all (conversations.addToDirect).
import { useEffect, useState } from "react";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";

import { callMethod, list } from "./api";
import { DateField, startOfDay } from "./Calendar";
import { Over } from "./Confirm";
import * as I from "./icons";
import { dayLabel } from "./Message";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { MovedLine, movedOf } from "./MovedLine";
import { clockShape } from "./myPrefs";
import { namesTogether } from "./namesSaid";
import type { RawMessage } from "./raw";
import { richBlocks } from "./richtext";
import { longDay } from "./threadTime";
import { Avatar } from "./ui";
import type { Words } from "./words";

type Choice = "none" | "today" | "start" | "custom";

export function DirectHistory(props: {
  t: Words;
  language: string;
  id: string;
  // The names of those added, as its words say them.
  added: string[];
  names: Record<string, string>;
  me: string;
  going: boolean;
  onBack: () => void;
  onClose: () => void;
  // history: "none", "start" or the unix second it begins at.
  onDone: (history: string) => void;
}) {
  const { t, language, names } = props;
  const [choice, setChoice] = useState<Choice>("today");
  const [day, setDay] = useState<Date | null>(null);
  // Its first day, as the conversation began.
  const [first, setFirst] = useState<Date | null>(null);
  const [shown, setShown] = useState<RawMessage[] | null>(null);
  useEffect(() => {
    // quiet: unread, its first day stays "…" and any day up to today can be picked.
    void callMethod("conversations.info", { channel: props.id }).then((answer) => answer.ok && setFirst(new Date(answer.channel.created * 1000)));
  }, [props.id]);
  const today = startOfDay(new Date());
  const from = choice === "today" ? today : choice === "start" ? new Date(0) : choice === "custom" ? day : null;
  const since = from ? String(Math.floor(from.getTime() / 1000)) : "";
  // What would move, the oldest first, as the conversation shows it.
  useEffect(() => {
    setShown(null);
    if (!since) return;
    let alive = true;
    void callMethod("conversations.history", { channel: props.id, oldest: since, limit: "100" }).then((answer) => {
      // A line the conversation draws by itself (who came) has no words to show here.
      if (alive) setShown((list<RawMessage>(answer, "messages") ?? []).filter((one) => one.text || richBlocks(one.blocks).length > 0).reverse());
    });
    return () => void (alive = false);
  }, [props.id, since]);
  const history = choice === "none" ? "none" : choice === "start" ? "start" : since;
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const radio = (value: Choice, words: string) => (
    <label className="m-direct-choice">
      <input type="radio" name="direct-history" checked={choice === value} onChange={() => setChoice(value)} />
      <span>{words}</span>
    </label>
  );
  let lastDay = "";
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-edit-dialog m-direct-history" role="dialog" aria-label={t("dmHistoryTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("dmHistoryTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <p className="m-direct-help">{t("dmHistoryHelp", { names: namesTogether(props.added) })}</p>
        <div className="m-direct-body">
          {radio("none", t("dmHistoryNone"))}
          {radio("today", t("dmHistoryToday"))}
          {radio("start", t("dmHistoryStart", { date: first ? longDay(language, first) : "…" }))}
          {radio("custom", t("dmHistoryCustom"))}
          <div className="m-direct-day">
            <DateField t={t} language={language} label={t("dmHistoryDate")} value={day} min={first ?? undefined} max={today} whole icon
              onPick={(picked) => (setDay(picked), setChoice("custom"))} />
          </div>
          {choice !== "none" && (
            <>
              <p className="m-direct-preview-head">{t("dmHistoryPreview")}</p>
              <div className="m-direct-preview">
                {!from && <p className="m-direct-preview-empty">{t("dmHistoryPickFirst")}</p>}
                {from && shown?.map((message) => {
                  const at = new Date(Number(message.ts) * 1000);
                  const day = at.toDateString();
                  const newDay = day !== lastDay;
                  lastDay = day;
                  const moved = movedOf(message.metadata);
                  const bot = message.user === "USLACKBOT";
                  const name = bot ? t("systemName") : names[message.user ?? ""] ?? message.user ?? "";
                  return (
                    <div key={message.ts}>
                      {newDay && <div className="m-day"><span className="m-direct-day-pill">{dayLabel(t, language, at)}</span></div>}
                      <div className="m-direct-row">
                        {bot ? <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
                          : <Avatar name={name} size={36} id={message.user} />}
                        <div>
                          <strong>{name}</strong> <span className="m-time">{clock.format(at)}</span>
                          <div className="m-text">
                            {moved ? <MovedLine t={t} language={language} moved={moved} names={names} me={props.me} />
                              : richBlocks(message.blocks).length > 0 ? <RichBlocks blocks={richBlocks(message.blocks)} names={names} me={props.me} />
                                : <MrkdwnText text={message.text ?? ""} names={names} me={props.me} />}
                          </div>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            </>
          )}
        </div>
        <div className="m-modal-buttons m-direct-foot">
          <p>{t("dmHistoryFinal")}</p>
          <button type="button" className="m-plain" onClick={props.onBack}>{t("stepBack")}</button>
          <button type="button" className="m-green" disabled={!history || props.going} onClick={() => props.onDone(history)}>{t("dmHistoryDone")}</button>
        </div>
      </div>
    </Over>
  );
}
