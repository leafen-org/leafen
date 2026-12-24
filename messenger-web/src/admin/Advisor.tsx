// The security advisor: what of the workspace's security is worth another
// look, each a card with what the server read just now — what to look at
// first, then what is in order —, opened for why it matters and the way to its
// setting. A card put away waits in the other tab, for a year at most. A
// setting of the server's own is changed on its management page, by its
// administrator; anyone else reads that it is.
import { useState } from "react";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { useServerAdministrator } from "@leafen/shared-web/serverAdministrator";

import "./advisor.css";

import { act, callMethod, list } from "./adminCalls";
import { Confirm } from "../Confirm";
import { GuideLink } from "../guide";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminPart, type AdminShared } from "./AdminPage";

type Advice = { id: string; state: string; good: boolean; at?: number; date_archived?: number };

// Each card's title, why it matters, what each of its states says, and where
// its setting is: a part of these pages, or a page of the server's.
const CARDS: Record<string, { title: Word; about: Word; says: Record<string, Word>; part?: AdminPart; server?: string }> = {
  sso: { title: "advSso", about: "advSsoAbout", says: { off: "advSsoOff", avoidable: "advSsoAvoidable", held: "advSsoHeld" }, server: "/server/sso" },
  two_factor: { title: "secTwoFactor", about: "advTwoFactorAbout", says: { not_required: "advTwoFactorOff", required: "advTwoFactorOn" }, part: "security" },
  desktop_sessions: { title: "secDesktopSessions", about: "advDesktopAbout", says: { endless: "advDesktopEndless", limited: "advSessionsLimited" }, server: "/server/sso" },
  mobile_sessions: { title: "secMobileSessions", about: "advMobileAbout", says: { endless: "advMobileEndless", limited: "advSessionsLimited" }, server: "/server/sso" },
  scim: { title: "advScim", about: "advScimAbout", says: { off: "advScimOff", silent: "advScimSilent", called: "advScimCalled" }, server: "/server/sso" },
  audit_api: { title: "advAudit", about: "advAuditAbout", says: { silent: "advAuditSilent", stopped: "advAuditRead", called: "advAuditRead" } },
};

export default function Advisor(props: AdminShared) {
  const { t } = props;
  const [away, setAway] = useState(false);
  const [asked, setAsked] = useState("");
  // The cards open; at first the first of them.
  const [open, setOpen] = useState<string[] | null>(null);
  const read = useRead<Advice>("admin-advisor", async () => {
    const answer = await callMethod("admin.advisor.list");
    return answer.ok ? { items: (list<Advice>(answer, "cards") ?? []).filter((one) => CARDS[one.id]?.says[one.state]), next: "" } : { why: answer.error };
  });
  const archived = read.items.filter((one) => one.date_archived);
  const active = read.items.filter((one) => !one.date_archived);
  const groups: [Word | "", Advice[]][] = away ? [["", archived]] : [["advAttention", active.filter((one) => !one.good)], ["advGood", active.filter((one) => one.good)]];
  const first = groups.flatMap(([, cards]) => cards)[0]?.id;
  const opened = open ?? (first && !away ? [first] : []);
  const keep = async (id: string, method: "admin.advisor.archive" | "admin.advisor.restore") => {
    setAsked("");
    if (!(await act(method, { card: id }))) return;
    read.reload();
    broadcast({ type: "advice_changed" });
  };
  const tab = (id: boolean, words: string) => (
    <button type="button" role="tab" aria-selected={away === id} onClick={() => (setAway(id), setOpen(null))}>{words}</button>
  );
  return (
    <>
      <AdminHead title={t("advTitle")} help={t("advHelp")} />
      <div className="m-tabs" role="tablist">
        {tab(false, t("advActive"))}
        {tab(true, t("advArchived", { count: archived.length }))}
      </div>
      {groups.map(([label, cards]) => cards.length > 0 && (
        <section key={label} className="m-advice-group" aria-label={label ? t(label) : t("advArchivedOnly")}>
          {label && <h2>{t(label)}</h2>}
          {cards.map((one) => (
            <Card key={one.id} {...props} one={one} open={opened.includes(one.id)}
              onOpen={() => setOpen(opened.includes(one.id) ? opened.filter((id) => id !== one.id) : [...opened, one.id])}
              onKeep={() => (one.date_archived ? void keep(one.id, "admin.advisor.restore") : setAsked(one.id))} />
          ))}
        </section>
      ))}
      {read.known && !read.why && !groups.some(([, cards]) => cards.length) && <p className="m-empty" role="status">{t(away ? "advNoneArchived" : "advAllArchived")}</p>}
      <ReadEnd t={t} read={read} />
      {asked && (
        <Confirm t={t} title={t("advArchiveAsk")} help={t("advArchiveHelp")} yes={t("advArchive")}
          onClose={() => setAsked("")} onYes={() => void keep(asked, "admin.advisor.archive")} />
      )}
    </>
  );
}

function Card(props: AdminShared & { one: Advice; open: boolean; onOpen: () => void; onKeep: () => void }) {
  const { t, one } = props;
  const card = CARDS[one.id]!;
  const serverAdmin = useServerAdministrator();
  const date = one.at ? new Date(one.at * 1000).toLocaleDateString(props.language, { dateStyle: "long" }) : "";
  const look = one.good ? "advSee" : "advReview";
  return (
    <article className="m-advice" data-good={one.good || undefined} data-away={one.date_archived ? "" : undefined}>
      <span className="m-advice-mark">{one.date_archived ? <I.Archive size={16} /> : one.good ? <I.CheckCircle size={16} /> : <I.Warning size={16} />}</span>
      <h3>{t(card.title)}</h3>
      <div className="m-advice-said">
        <strong>{t(card.says[one.state]!, { date })}</strong>
        {props.open && (
          <>
            <p>{t(card.about)}</p>
            {card.server && !serverAdmin && <p className="m-dim">{t("advServerOnly")}</p>}
            <div className="m-advice-buttons">
              <GuideLink to="security-advisor"><span className="m-outline">{t("learnMore")} <I.OpenInNew size={14} /></span></GuideLink>
              {card.part && <button type="button" className="m-green" onClick={() => props.onPart(card.part!)}>{t(look)}</button>}
              {card.server && serverAdmin && <a className="m-green" {...ownPlaceLink(card.server)}>{t(look)}</a>}
            </div>
          </>
        )}
      </div>
      <button type="button" className="m-icon-button" aria-label={t(one.date_archived ? "advRestore" : "advArchive")} title={t(one.date_archived ? "advRestore" : "advArchive")} onClick={props.onKeep}>
        {one.date_archived ? <I.Undo size={18} /> : <I.Archive size={18} />}
      </button>
      <button type="button" className="m-outline m-advice-open" aria-expanded={props.open} aria-label={t(card.title)} onClick={props.onOpen}>
        {props.open ? <I.CaretUp size={16} /> : <I.Caret size={16} />}
      </button>
    </article>
  );
}
