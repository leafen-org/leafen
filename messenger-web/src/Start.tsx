// The first screen of a server whose messenger has no workspace yet: its
// administrator names one (the "name your workspace" step) — its name suggested
// by their own email domain, whose people may join it by themselves if they
// leave that checked —, and the messenger makes it with its general and social
// channels and the channel they start in; then they add people (StartTeam.tsx).
// One's own name is not asked: it is the account's. Anyone else is told it is
// the administrator's to make; once it is there, they come in as it lets them,
// or by an invitation (Joinable.tsx). Each has the account's menu at its top
// right (StartAccount.tsx): the account's settings, the start screen, signing
// out.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import { JoinableWorkspaces, type Joinable } from "./Joinable";
import { StartAccount } from "./StartAccount";
import { AddTeammates } from "./StartTeam";
import type { Words } from "./words";

// A workspace's domain from its name: Latin letters and digits, hyphens
// between words.
function domainFrom(name: string): string {
  const latin = name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 21)
    .replace(/-+$/g, "");
  return latin || "workspace";
}

const LOOK_AGAIN = 30_000;

/** A server with no workspace yet, for someone who can't make one, or one
 * in none of its workspaces, who finds those they may join: looked at again
 * now and then, and as the tab comes back. */
export function Unmade({ t, onLook }: { t: Words; onLook: () => void }) {
  const [teams, setTeams] = useState<Joinable[] | null>(null);
  // quiet: unread, the card team.info gave stays, with its check again, and it is asked again in a while.
  const find = () => void callMethod("workspaces.list").then((answer) => setTeams(answer.ok ? ((answer.teams as Joinable[]) ?? []) : null));
  const look = useRef(onLook);
  look.current = () => (onLook(), find());
  useEffect(() => {
    // That there is none was just read: which they may join is left to ask.
    find();
    const again = setInterval(() => look.current(), LOOK_AGAIN);
    const back = () => document.visibilityState === "visible" && look.current();
    document.addEventListener("visibilitychange", back);
    return () => {
      clearInterval(again);
      document.removeEventListener("visibilitychange", back);
    };
  }, []);
  if (teams) return <><StartAccount t={t} /><JoinableWorkspaces t={t} teams={teams} /></>;
  return (
    <div className="m-start">
      <StartAccount t={t} />
      <div className="m-start-card">
        <h1>{t("noWorkspaceYet")}</h1>
        <p>{t("onlyAdmin")}</p>
        <button type="button" className="m-primary" onClick={() => look.current()}>{t("secWallAgain")}</button>
      </div>
    </div>
  );
}

// Words as a channel's name is written, in any script one may be in, with
// hyphens between them: a language says "social" in two words, and the
// server makes no workspace with a space in a channel's name.
const channelFrom = (words: string, most = 80) =>
  [...words.normalize("NFC").toLowerCase().replace(/[^\p{Ll}\p{Lo}\p{Lm}\p{M}\p{N}]+/gu, "-").replace(/^-+|-+$/g, "")]
    .slice(0, most).join("").replace(/-+$/g, "");

/** The names of a new workspace's channels, in the maker's language: the one everyone is in, named for the workspace, and the social one. */
export const channelsOf = (t: Words, name: string, domain: string) => ({
  general_name: channelFrom(t("generalSuffix", { domain: channelFrom(name, 60) || domain })), social_name: channelFrom(t("social")),
});

// The name suggested: one's own domain's first word, as a name is written.
function suggested(domain: string): string {
  const word = domain.split(".")[0] ?? "";
  return word.charAt(0).toUpperCase() + word.slice(1);
}

/** domain is the maker's own email domain, "" for none or a free one's. */
export function Start({ t, domain: own, onMade }: { t: Words; domain: string; onMade: () => void }) {
  const [name, setName] = useState(() => suggested(own));
  const [byDomain, setByDomain] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  // Once it is made, people are added to it next.
  const [made, setMade] = useState(false);

  async function make() {
    const trimmed = name.trim();
    if (!trimmed) return;
    setBusy(true);
    setRefusal("");
    const base = domainFrom(trimmed);
    for (let attempt = 0; attempt < 20; attempt += 1) {
      const domain = attempt === 0 ? base : `${base.slice(0, 18)}-${attempt + 1}`;
      const answer = await callMethod("admin.teams.create", {
        team_name: trimmed,
        team_domain: domain,
        ...channelsOf(t, trimmed, domain),
        new_name: channelFrom(t("newChannelName")),
        ...(own && byDomain && { signup_by_domain: "true" }),
      }).catch(() => ({ ok: false as const, error: "fetch_failed" }));
      if (answer.ok) {
        setMade(true);
        return;
      }
      if (answer.error === "domain_taken") continue;
      setRefusal(answer.error === "not_an_admin" ? t("onlyAdmin") : answer.error === "fetch_failed" ? t("apiDown") : whyWords(t, answer.error));
      break;
    }
    setBusy(false);
  }

  if (made) return <><StartAccount t={t} /><AddTeammates t={t} domain={own} onDone={onMade} /></>;

  return (
    <div className="m-start">
      <StartAccount t={t} />
      <form
        className="m-start-card"
        onSubmit={(event) => {
          event.preventDefault();
          void make();
        }}
      >
        <h1>{t("nameWorkspace")}</h1>
        <p>{t("workspaceNameHint")}</p>
        <input
          autoFocus
          maxLength={80}
          value={name}
          onChange={(event) => setName(event.target.value)}
          aria-label={t("nameWorkspace")}
        />
        {own && (
          <label className="m-start-check">
            <input type="checkbox" checked={byDomain} onChange={(event) => setByDomain(event.target.checked)} />
            <span>{t("startDomainJoin", { domain: own })}</span>
          </label>
        )}
        <button type="submit" className="m-primary" disabled={busy || !name.trim()}>
          {t("next")}
        </button>
        {refusal && <p className="m-start-error">{refusal}</p>}
      </form>
    </div>
  );
}
