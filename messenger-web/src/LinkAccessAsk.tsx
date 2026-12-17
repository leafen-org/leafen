// Asked of whoever put a link to a thing of the server's services in a
// conversation, seen by them alone, as Slack's Google Drive app asks whoever
// shared a file someone there can't open (2026-12-14 in the test Slack):
// "It looks like <title> isn't viewable by everyone here…", then "Choose an
// option:" — what everyone here may do with it, given at once as chosen —
// or "Skip this", each answered in a line of its own. Access is given within
// the asker's own rights, by the holding service's rules (links.share);
// whom it couldn't be given says why. Where Drive offers a share to anyone
// with the link, Leafen gives it to the people of the conversation. The
// question goes with the screen, as Slack's own words for one reader go once
// it is reloaded, and stands right after the message it asks of — where
// Slack's words for one reader stand, at their time, those said after below
// them —, its answer in its place.
import { useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { cardOf, linksIn, readAgain, type ServiceCard } from "./serviceLinks";
import type { Word, Words } from "./words";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";

type Ask = {
  key: string;
  // The message it asks of.
  ts: string;
  link: string;
  title: string;
  kind: string;
  cant: string[];
  roles: string[];
  state: "asked" | "giving" | "done";
  said?: string;
};

const ROLES = ["reader", "commenter", "writer"];
const roleWords: Record<string, Word> = { reader: "linkEveryoneView", commenter: "linkEveryoneComment", writer: "linkEveryoneEdit" };
// What the thing is called in the lines about its access.
const thingWords: Record<string, Word> = { page: "linkThingPage", database: "linkThingDatabase", folder: "linkThingFolder", shared_drive: "linkThingFolder" };
const reasonWords: Record<string, Word> = {
  unasked: "linkRefusedUnasked",
  not_permitted: "linkRefusedNotPermitted",
  policy: "linkRefusedPolicy",
  no_account: "linkRefusedNoAccount",
  deleted: "linkRefusedDeleted",
};

/** The questions of the links the reader put in a conversation, by the
 * message each asks of (its ts), to show right after it. */
export function useLinkAsks({ t, channel, me, names, clock }: { t: Words; channel: string; me: string; names: Record<string, string>; clock: Intl.DateTimeFormat }): Map<string, ReactNode[]> {
  const [asks, setAsks] = useState<(Ask & { at: Date })[]>([]);
  const name = (id: string) => names[id] || id;
  const change = (key: string, to: Partial<Ask>) => setAsks((now) => now.map((one) => (one.key === key ? { ...one, ...to } : one)));
  // A message of the reader's, new here: who can't open each of its links
  // they may share — Drive's app asks nothing of a file its sharer can't.
  useLive((event) => {
    if (!channel || !me || event.type !== "message" || event.subtype || event.channel !== channel || event.user !== me || typeof event.ts !== "string") return;
    if ((event as { is_ephemeral?: boolean }).is_ephemeral) return;
    const ts = event.ts;
    for (const link of linksIn(String(event.text ?? ""), event.blocks)) {
      void (async () => {
        if (!(await cardOf(link))?.can_share) return;
        const answer = await callMethod("links.reach", { channel, link });
        if (!answer.ok) return;
        const cant = (answer.cant as string[]) ?? [];
        const card = answer.card as ServiceCard;
        if (cant.length === 0 || !card.can_share) return;
        const roles = ROLES.slice(0, Math.max(1, ROLES.indexOf(card.role ?? "reader") + 1));
        const key = `${ts} ${link}`;
        const ask = { key, ts, link, title: card.title || link, kind: card.kind ?? "", cant, roles, state: "asked" as const, at: new Date() };
        setAsks((now) => (now.some((one) => one.key === key) ? now : [...now, ask]));
      })();
    }
  });
  const thing = (ask: Ask) => t(thingWords[ask.kind] ?? "linkThingFile");
  const give = async (ask: Ask, role: string) => {
    change(ask.key, { state: "giving" });
    // Everyone here as they are now: whoever came in since the question
    // was asked is among them (the server counts them as it gives).
    const answer = await callMethod("links.share", { channel, link: ask.link, role });
    if (!answer.ok) {
      const why = reasonWords[answer.error];
      return change(ask.key, { state: "done", said: t("linkNotGiven", { why: why ? t(why) : answer.error }) });
    }
    readAgain(ask.link);
    const given = (answer.given as string[]) ?? [];
    const refused = Object.entries((answer.refused as Record<string, { reason: string }>) ?? {});
    const lines = [given.length > 0 ? t("linkUpdated", { thing: thing(ask) }) : ""];
    for (const [id, why] of refused) {
      const word = reasonWords[why.reason];
      lines.push(t("linkRefusedOne", { name: name(id), why: word ? t(word) : why.reason }));
    }
    change(ask.key, { state: "done", said: lines.filter(Boolean).join("\n") });
  };
  const shown = new Map<string, ReactNode[]>();
  for (const ask of asks) {
    const [before, after] = t("linkNotViewable", { thing: thing(ask) }).split("{title}");
    shown.set(ask.ts, [
      ...(shown.get(ask.ts) ?? []),
      <div key={ask.key} className="m-message m-ephemeral m-link-ask" role="listitem">
        <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
        <div>
          <div className="m-ephemeral-head">{t("onlyYou")}</div>
          <span className="m-sender">{t("systemName")}</span>
          <span className="m-time">{clock.format(ask.at)}</span>
          {ask.state === "done" ? (
            <div className="m-text m-link-ask-said">{ask.said}</div>
          ) : (
            <>
              <div className="m-text">
                {before}
                <strong>{ask.title}</strong>
                {after}
              </div>
              <div className="m-link-ask-choices">
                <span>{t("linkChooseOption")}</span>
                <div>
                  <select
                    aria-label={t("linkChooseOption")}
                    value=""
                    disabled={ask.state === "giving"}
                    onChange={(event) => event.target.value && void give(ask, event.target.value)}
                  >
                    <option value="" disabled>{t("linkSelectOne")}</option>
                    <optgroup label={t("linkShareHere")}>
                      {ask.roles.map((role) => (
                        <option key={role} value={role}>{t(roleWords[role]!)}</option>
                      ))}
                    </optgroup>
                  </select>
                  <button type="button" className="m-outline" disabled={ask.state === "giving"} onClick={() => change(ask.key, { state: "done", said: t("linkSkipped") })}>
                    {t("linkSkip")}
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>,
    ]);
  }
  return shown;
}
