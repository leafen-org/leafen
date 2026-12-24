// What an app asks for before it is installed, a page: on the left the app, who
// made it, where it is used and the channel its webhook posts to; on the right
// what it can view and what it can do, each scope in its own words in its group
// (scopeGroups.ts), and Allow or Cancel. An app's own site leads to it
// (Allow.tsx), and so does whoever looks after one here (InstallAsk.tsx).
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { useLayoutEffect, useMemo, useRef, useState } from "react";

import { PlacePicker } from "../PlacePicker";
import { whyWords } from "../FailedLine";
import { channelChoice } from "../channelMark";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { useGivenTitle } from "../useTabTitle";
import { isWord, type Words } from "../words";
import { AppMark } from "./AppMark";
import type { Place } from "../sidebar";
import { AskForApp } from "./AskForApp";
import { AddNow, placesRead, useOrgPlaces } from "./OrgInstall";
import { ACTIONS, BOT_GROUPS, VIEWS, YOU_GROUPS, type ScopeGroup } from "./scopeGroups";
import "./allow.css";
import { listed } from "../namesSaid";

export type Asked = {
  app: { id: string; name: string; description?: string; image?: string };
  bot_scopes: string[];
  user_scopes: string[];
  team: string;
  // The workspace it is installed into: its webhook's channel is one of its.
  team_id?: string;
  asks_channel?: boolean;
  bot_name?: string;
  unfurl_domains?: string[] | null;
  // One that may be installed over the whole organization, to its administrators.
  can_install_org?: boolean;
  org_name?: string;
};

const ICONS: Record<ScopeGroup, typeof I.Person> = { uc: I.Person, cc: I.Bubbles, wc: I.Apps, ua: I.Person, ca: I.Bubbles, wa: I.Apps, aa: I.Gear };

/** The sentences of what an app asks, by group: a person's first, then its bot's; one asking
 * anything of a person is told who they are too (identify). A scope with no words of its own shows
 * by its name. */
function grouped(t: Words, asked: Asked): Map<ScopeGroup, string[]> {
  const fill = { app: asked.app.name, bot: asked.bot_name || asked.app.name, domains: listed(asked.unfurl_domains ?? []) };
  const groups = new Map<ScopeGroup, string[]>();
  const add = (group: ScopeGroup, words: string) => groups.set(group, [...(groups.get(group) ?? []), words.replace(/ {2,}/g, " ")]);
  const you = asked.user_scopes.length > 0 && !asked.user_scopes.includes("identify") ? [...asked.user_scopes, "identify"] : asked.user_scopes;
  for (const [scopes, owned, prefix] of [[you, YOU_GROUPS, "scopeYou_"], [asked.bot_scopes, BOT_GROUPS, "scopeBot_"]] as const) {
    for (const scope of scopes) {
      if (scope === "incoming-webhook") continue;
      const word = `${prefix}${scope}`;
      add(owned[scope] ?? (prefix === "scopeYou_" ? "ua" : "ca"), isWord(word) ? t(word, fill) : scope);
    }
  }
  return groups;
}

function Group({ t, group, rows }: { t: Words; group: ScopeGroup; rows: string[] }) {
  const [open, setOpen] = useState(false);
  const Icon = ICONS[group];
  return (
    <div className="m-allow-group">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon size={16} /><span>{t(`scopeGroup_${group}`)}</span><I.CaretRight size={12} filled />
      </button>
      {open && (
        <ul>
          {rows.map((row) => <li key={row}><input type="checkbox" checked disabled aria-label={row} /><span>{row}</span></li>)}
        </ul>
      )}
    </div>
  );
}

export type Channel = { id: string; name: string; places?: string[] };

/** The channels a webhook may post in: those of the workspace the app goes
 * into (one of another workspace of the organization isn't there to post in). */
function channelsIn(channels: Channel[], team: string | undefined): Choice[] {
  return channels
    .filter((one) => !team || !one.places?.length || one.places.includes(team))
    .map(channelChoice);
}

/** A yes, and how: over the whole organization, added to the workspaces chosen, its webhook's channel. */
export type Yes = { org: boolean; places: string[]; channel: string };

/** What the installing methods take of a yes. */
export const yesArgs = ({ org, places, channel }: Yes): Record<string, string> => ({
  ...(org ? { is_enterprise_install: "true", ...(places.length ? { team_ids: places.join(",") } : {}) } : {}), ...(channel ? { channel } : {}),
});

export function AllowPage({ t, asked, why, failed, going, channels, orgFirst = true, onAllow, onCancel, onClose }: {
  t: Words;
  asked: Asked | null;
  why: string;
  /** The app that couldn't be asked for, and the address it gave to go back to. */
  failed?: { app: string; address: string };
  going: boolean;
  channels: Channel[];
  /** Over the organization at first, where it may be. */
  orgFirst?: boolean;
  onAllow: (yes: Yes) => void;
  onCancel: () => void;
  onClose: () => void;
}) {
  const [channel, setChannel] = useState("");
  const problem = failed?.app ? t("appAuthProblemOf", { app: failed.app }) : t("appAuthProblem");
  useGivenTitle(asked ? t("appAsks", { app: asked.app.name }) : why ? problem : undefined);
  // Over the whole organization, as its administrators may install one that
  // may be: the workspaces it is added to now.
  const [picked, setOrg] = useState<boolean | null>(null);
  const org = Boolean(asked?.can_install_org) && (picked ?? orgFirst);
  const [chosen, setChosen] = useState<string[]>([]);
  // Over the organization, the workspace its webhook posts in, chosen before its channel: where it goes, at first.
  const [hookPlace, setHookPlace] = useState("");
  const places = useOrgPlaces(Boolean(asked?.can_install_org));
  // "More permissions" while the list goes on below what is shown.
  const list = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const box = list.current;
    if (!box) return;
    const look = () => setMore(box.scrollTop + box.clientHeight < box.scrollHeight - 1);
    look();
    const sized = new ResizeObserver(look);
    sized.observe(box);
    for (const child of box.children) sized.observe(child);
    box.addEventListener("scroll", look);
    return () => (sized.disconnect(), box.removeEventListener("scroll", look));
  }, [asked]);
  const groups = asked ? grouped(t, asked) : null;
  const hookTeam = (org && hookPlace) || asked?.team_id;
  const choices = useMemo(() => channelsIn(channels, hookTeam), [channels, hookTeam]);
  // The organization's workspaces one may choose for it: those the person has channels in.
  const hookPlaces = places.items.filter((one) => one.id === asked?.team_id || channels.some((channel) => channel.places?.includes(one.id)));
  return (
    <div className="m-allow-page" role="dialog" aria-label={asked ? t("appAsks", { app: asked.app.name }) : t("appInstall")}>
      <header className="m-allow-top"><img src={serviceIconUrl("messenger", 28)} srcSet={serviceIconSrcSet("messenger", 28)} alt="" width={28} height={28} /><strong>Leafen</strong></header>
      <div className="m-allow-body">
        <section className="m-allow-app">
          {asked ? (
            <>
              <AppMark app={asked.app} size={56} />
              <h1>{t("appAsks", { app: asked.app.name })}</h1>
              <p className="m-dim">{org ? t("appAsksMadeInOrg", { org: asked.org_name ?? "" }) : t("appAsksMadeHere", { workspace: asked.team })}</p>
              <h3>{t("appAsksWhere", { app: asked.app.name })}</h3>
              {asked.can_install_org ? (
                <div className="m-allow-where" role="radiogroup" aria-label={t("appAsksWhere", { app: asked.app.name })}>
                  <label className="m-org-where"><input type="radio" name="where" checked={org} onChange={() => setOrg(true)} /> {t("orgAnOrganization")}</label>
                  {org && <div className="m-allow-place">{asked.org_name}</div>}
                  <label className="m-org-where"><input type="radio" name="where" checked={!org}
                    onChange={() => (setOrg(false), hookPlace && hookPlace !== asked.team_id && setChannel(""))} /> {t("orgAWorkspace")}</label>
                  {!org && <div className="m-allow-place">{asked.team}</div>}
                </div>
              ) : <div className="m-allow-place">{asked.team}</div>}
              {org && <AddNow t={t} places={places} chosen={chosen} onChange={setChosen} />}
              {asked.asks_channel && (
                <>
                  <h3>{t("appAsksChannel")}</h3>
                  {/* Over the organization, the workspace its webhook posts in — any of the organization's the
                      person is in, asked first —, then the channel there. */}
                  {org && <PlacePicker t={t} places={hookPlaces.length ? hookPlaces : [here(places.items, asked)]} place={hookTeam ?? ""} placeholder={t("appAsksHookPlaceFind")}
                    onPick={(id) => id !== hookTeam && (setHookPlace(id), setChannel(""))} />}
                  <PeoplePicker t={t} label={t("appAsksChannel")} placeholder={t("appAsksChannelFind")} choices={choices} picked={channel ? [channel] : []}
                    onPick={(ids) => setChannel(ids.at(-1) ?? "")} />
                  <p className="m-dim">{t("appAsksChannelWhy", { app: asked.app.name })}</p>
                </>
              )}
            </>
          ) : why ? (
            // The app couldn't be asked for: the page that says a problem came up, and what it was.
            <div className="m-allow-failed" role="alert">
              <p className="m-allow-failed-head"><I.Warning size={18} /> {problem}</p>
              <p>{t("appAuthProblemAgain")}</p>
              <h3>{t("appAuthDetails")}</h3>
              <p className="m-allow-failed-why">{whyWords(t, why)}{why === "bad_redirect_uri" && failed?.address && <><br />{t("appAuthPassed", { address: failed.address })}</>}</p>
            </div>
          ) : <p role="status">{t("kitLoading")}</p>}
          {asked && why && <p className="m-kit-wrong" role="alert"><I.Close size={14} /> {whyWords(t, why)}</p>}
          {asked && why === "app_approval_required" && <AskForApp t={t} id={asked.app.id} />}
          {!asked && <div className="m-modal-buttons"><button type="button" className="m-plain" onClick={onClose}>{t("close")}</button></div>}
        </section>
        {asked && groups && (
          <section className="m-allow-asks">
            {org && <p className="m-allow-warn" role="note"><I.Warning size={20} /><span>{t("orgInstallUpdates")}</span></p>}
            <div className="m-allow-list" ref={list}>
              {([["appAsksBot", VIEWS], ["appAsksYou", ACTIONS]] as const).map(([title, part]) => part.some((group) => groups.has(group)) && (
                <div key={title} className="m-allow-part">
                  <h4>{t(title, { app: asked.app.name })}</h4>
                  {part.filter((group) => groups.has(group)).map((group) => <Group key={group} t={t} group={group} rows={groups.get(group)!} />)}
                </div>
              ))}
              {more && (
                <button type="button" className="m-allow-more" onClick={() => list.current?.scrollBy({ top: list.current.clientHeight / 2, behavior: "smooth" })}>
                  <I.ArrowDown size={12} /> {t("appAsksMore")}
                </button>
              )}
            </div>
            <p className="m-dim m-allow-shares">{t("appAsksShares", { app: asked.app.name })}</p>
            {org && <p className="m-dim m-allow-shares">{t("orgInstallApproves")}</p>}
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" disabled={going} onClick={onCancel}>{t("cancel")}</button>
              <button type="button" className="m-green" disabled={going || (asked.asks_channel && !channel) || (org && !placesRead(places))} onClick={() => onAllow({ org, places: org ? chosen : [], channel })}>{t("appAllow")}</button>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}

/** The workspace it goes into, as the organization's list has it, for its picture. */
function here(places: Place[], asked: Asked): Place {
  return places.find((one) => one.id === asked.team_id) ?? { id: asked.team_id ?? "", name: asked.team };
}
