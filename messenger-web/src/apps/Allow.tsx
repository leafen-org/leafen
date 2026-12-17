// What an app asks for as someone installs it from its own site, as Slack's
// page: on the left the app, who made it, where it is used and the channel
// its webhook posts to; on the right what it can view and what it can do,
// each scope in its own words in its group (scopeGroups.ts), and Allow or
// Cancel — then back to it.
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { isWord, type Words } from "../words";
import { AppMark } from "./AppPage";
import { AskForApp } from "./AskForApp";
import { ACTIONS, BOT_GROUPS, VIEWS, YOU_GROUPS, type ScopeGroup } from "./scopeGroups";

type Asked = {
  app: { id: string; name: string; description?: string; image?: string };
  bot_scopes: string[];
  user_scopes: string[];
  team: string;
  asks_channel?: boolean;
  bot_name?: string;
  unfurl_domains?: string[] | null;
};

const ICONS: Record<ScopeGroup, typeof I.Person> = { uc: I.Person, cc: I.Bubbles, wc: I.Apps, ua: I.Person, ca: I.Bubbles, wa: I.Apps, aa: I.Gear };

/** The sentences of what an app asks, by group: a person's first, then its
 * bot's, as Slack lists them; one asking anything of a person is told who
 * they are too (identify), as Slack adds. A scope with no words of its own
 * shows by its name. */
function grouped(t: Words, asked: Asked): Map<ScopeGroup, string[]> {
  const fill = { app: asked.app.name, bot: asked.bot_name || asked.app.name, domains: (asked.unfurl_domains ?? []).join(", ") };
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
        <Icon size={16} /><span>{t(`scopeGroup_${group}`)}</span><I.CaretRight size={12} />
      </button>
      {open && (
        <ul>
          {rows.map((row) => <li key={row}><input type="checkbox" checked disabled aria-label={row} /><span>{row}</span></li>)}
        </ul>
      )}
    </div>
  );
}

export function Allow({ t, search, channels, onClose }: { t: Words; search: string; channels: Choice[]; onClose: () => void }) {
  const [asked, setAsked] = useState<Asked | null>(null);
  const [why, setWhy] = useState("");
  const [channel, setChannel] = useState("");
  const [going, setGoing] = useState(false);
  const args = Object.fromEntries(new URLSearchParams(search));
  useEffect(() => {
    void callMethod("oauth.v2.ask", args).then((answer) => (answer.ok ? setAsked(answer as unknown as Asked) : setWhy(answer.error)));
  }, [search]);
  const say = async (denied: boolean) => {
    setGoing(true);
    const answer = await callMethod("oauth.v2.allow", { ...args, ...(channel ? { channel } : {}), ...(denied ? { denied: "true" } : {}) });
    if (answer.ok) window.location.assign(String(answer.redirect));
    else (setWhy(answer.error), setGoing(false));
  };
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
  const icon = document.querySelector<HTMLLinkElement>('link[rel~="icon"]')?.href;
  return (
    <div className="m-allow-page" role="dialog" aria-label={asked ? t("appAsks", { app: asked.app.name }) : t("appInstall")}>
      <header className="m-allow-top">{icon && <img src={icon} alt="" width={28} height={28} />}<strong>Leafen</strong></header>
      <div className="m-allow-body">
        <section className="m-allow-app">
          {asked ? (
            <>
              <AppMark app={asked.app} size={56} />
              <h1>{t("appAsks", { app: asked.app.name })}</h1>
              <p className="m-dim">{t("appAsksMadeHere", { workspace: asked.team })}</p>
              <h3>{t("appAsksWhere", { app: asked.app.name })}</h3>
              <div className="m-allow-place">{asked.team}</div>
              {asked.asks_channel && (
                <>
                  <h3>{t("appAsksChannel")}</h3>
                  <PeoplePicker t={t} label={t("appAsksChannel")} placeholder={t("appAsksChannelFind")} choices={channels} picked={channel ? [channel] : []}
                    onPick={(ids) => setChannel(ids.at(-1) ?? "")} />
                  <p className="m-dim">{t("appAsksChannelWhy", { app: asked.app.name })}</p>
                </>
              )}
            </>
          ) : (
            !why && <p role="status">{t("kitLoading")}</p>
          )}
          {why && <p className="m-kit-wrong" role="alert"><I.Close size={14} /> {whyWords(t, why)}</p>}
          {asked && why === "app_approval_required" && <AskForApp t={t} id={asked.app.id} />}
          {!asked && <div className="m-modal-buttons"><button type="button" className="m-plain" onClick={onClose}>{t("close")}</button></div>}
        </section>
        {asked && groups && (
          <section className="m-allow-asks">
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
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" disabled={going} onClick={() => void say(true)}>{t("cancel")}</button>
              <button type="button" className="m-green" disabled={going || (asked.asks_channel && !channel)} onClick={() => void say(false)}>{t("appAllow")}</button>
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
