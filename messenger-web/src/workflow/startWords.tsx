// What starts a workflow, said in one line: on its builder's card, in the window
// publishing it and once it is published.
import type { ReactNode } from "react";

import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { EmojiFace } from "../EmojiFace";
import { listed } from "../namesSaid";
import { whenLabel } from "../schedule";
import type { Word, Words } from "../words";
import type { Trigger } from "./model";
import { EVERY } from "./triggers";

/** The emojis whose reactions start it: the first, then the others. */
export const emojisOf = (trigger: Trigger): string[] => [trigger.emoji, ...(trigger.emojis ?? [])].flatMap((one) => (one ? [one.replace(/^:|:$/g, "")] : []));

/** The day and clock a schedule first starts it at, as they are written. */
export const firstStart = (trigger: Trigger): Date | null => {
  const at = new Date(trigger.start ?? "");
  return Number.isNaN(at.getTime()) ? null : at;
};

/** The moment that is: a clock of the schedule's own time zone, said by the reader's. */
export const startMoment = (trigger: Trigger): Date | null => {
  const at = firstStart(trigger);
  if (!at || !trigger.tz) return at;
  try {
    // How far that zone's clock is from the reader's then.
    const there = new Date(at.toLocaleString("en-US", { timeZone: trigger.tz }));
    return new Date(2 * at.getTime() - there.getTime());
  } catch {
    return at;
  }
};

export function startLine(t: Words, language: string, trigger: Trigger, named: (value: string) => string): ReactNode {
  const places = listed((trigger.channels ?? []).map(named));
  switch (trigger.type) {
    case "link":
      return t("wfLineLink");
    case "webhook":
      return t("wfLineWebhook");
    case "schedule": {
      const at = startMoment(trigger);
      const when = at ? whenLabel(t, language, at) : "";
      const every = EVERY.find(([one]) => one === (trigger.every ?? "once"));
      return every && every[0] !== "once" ? t("wfLineScheduleEvery", { when, every: t(every[1] as Word) }) : t("wfLineSchedule", { when });
    }
    case "reaction":
      return sentencePlaces({ emojis: <span className="m-wf-line-emojis">{emojisOf(trigger).map((name) => <EmojiFace key={name} name={name} />)}</span>, places }, (at) => t("wfLineReaction", at));
    case "keyword":
      return t("wfLineKeyword", { places, words: (trigger.groups ?? []).map((group) => group.join(" + ")).join(" / ") });
    case "joined":
      return t("wfLineJoined", { places });
    case "list_item":
      return t(trigger.on === "created" ? "wfLineListMade" : "wfLineList", { list: named(trigger.list ?? "") });
  }
  return "";
}
