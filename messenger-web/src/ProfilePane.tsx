// A person's profile: the pane in the thread's place (pressing a name) — the
// photo (one's own with "사진 업로드"), the full name (one's own with "편집"),
// how it is said, the status, the local time, the buttons (one's own: 상태 설정
// · 다음으로 보기 · ⋮; another's: PersonButtons.tsx and ⋮), contact
// information, "내 소개" and the conversations with them — and the card a name
// shows when hovered. Both head with who someone is, their full name, however
// they are called where it was pressed; and say of an account deactivated, or
// not made yet, that it is. "다음으로 보기" shows one's own as a coworker or
// someone of another organization sees it, until "미리보기 종료".
import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { EmojiFace } from "./EmojiFace";
import { HidePerson, useHiddenPeople } from "./hidePeople";
import { AppCard } from "./AppCard";
import * as I from "./icons";
import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import { PersonButtons } from "./PersonButtons";
import { profileLink } from "./address";
import { calledName, fullName, inUse } from "./personName";
import { NamePlay } from "./NameRecording";
import { OwnFields, sectionHas, useOwnFields } from "./OwnFields";
import { PresenceDot, PresenceMark, presenceWords, statusWords } from "./Presence";
import { useNameRules } from "./quick";
import { usePresence } from "./usePresence";
import type { RawChannel } from "./raw";
import { RecentTalks, talkWith } from "./RecentTalks";
import { Avatar } from "./ui";
import { usePaneHead } from "./sidePane";
import { PeopleContext, statusOf, type User } from "./usePeople";
import type { Words } from "./words";
import { MenuParts } from "./MenuParts";
import { clockShape } from "./myPrefs";
import { Catch } from "./Under";
import { useGuest } from "./guest";
import { noted } from "./namesSaid";
import { useVips } from "./vips";

type Shown = { t: Words; language: string; me: string };

/** The time where a person is, as "현지 시간 오후 4:05". */
export function localTime(o: { language: string }, user: User): string {
  try {
    return new Intl.DateTimeFormat(o.language, { ...clockShape(), timeZone: user.tz || undefined }).format(new Date());
  } catch {
    return new Intl.DateTimeFormat(o.language, clockShape()).format(new Date());
  }
}

// The menu under its button, over it where the pane has no room below.
function Menu({ t, rows, onClose }: { t: Words; rows: Parameters<typeof MenuParts>[0]["rows"]; onClose: () => void }) {
  const own = useRef<HTMLDivElement>(null);
  const [up, setUp] = useState(false);
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    // The pane it is in ends over the band at the window's foot, where there is one.
    const end = own.current?.closest(".m-thread")?.getBoundingClientRect().bottom ?? window.innerHeight;
    if (box && box.bottom > end - 8 && box.top - box.height - 40 > 8) setUp(true);
  }, []);
  return (
    <>
      <div className="m-menu-catch" role="presentation" onClick={onClose} />
      <div ref={own} className={`m-menu m-profile-more${up ? " m-profile-more-up" : ""}`} role="menu"><MenuParts t={t} menu="person" rows={rows} /></div>
    </>
  );
}

type ViewAs = "" | "coworker" | "external";

/** "다음으로 보기": whom one's own profile is shown as seen by. */
function ViewAsMenu({ t, workspace, icon, onPick, onClose }: { t: Words; workspace: string; icon?: string; onPick: (as: ViewAs) => void; onClose: () => void }) {
  return (
    <>
      <Catch onClose={onClose} />
      <div className="m-menu m-profile-view-as" role="menu">
        <button type="button" role="menuitem" onClick={() => (onClose(), onPick("coworker"))}>
          <span className="m-profile-org-icon">{icon ? <img src={icon} alt="" /> : initialsOf(workspace)}</span>
          <span>{t("viewAsCoworker", { workspace })}</span>
        </button>
        <button type="button" role="menuitem" onClick={() => (onClose(), onPick("external"))}>
          <I.People size={18} />
          <span>{t("viewAsExternal")}</span>
        </button>
      </div>
    </>
  );
}

const initialsOf = (name: string) => name.split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0]).join("").toUpperCase();

export function ProfilePane(o: Shown & {
  user: User;
  workspace: string;
  channels: RawChannel[];
  onClose: () => void;
  onOpen: (channel: string) => void;
  onEdit: (what: "profile" | "contact" | "about") => void;
  onPhoto: () => void;
  onMessage: (id: string) => void;
  onStatus: () => void;
  onClearStatus: () => void;
  onAway: (away: boolean) => void;
  onPreferences: () => void;
  onFiles: (id: string) => void;
  onCopy: (text: string, said: string) => void;
}) {
  const { t, user } = o;
  // Whom one's own is shown as seen by; "" for one's own view.
  const [viewAs, setViewAs] = useState<ViewAs>("");
  const [asMenu, setAsMenu] = useState<"" | "button" | "band">("");
  const mine = user.id === o.me && !viewAs;
  const [more, setMore] = useState(false);
  const theirOrg = useTheirOrganization(user);
  // Someone being hidden, asked about first (hidePeople.tsx).
  const [hiding, setHiding] = useState(false);
  const head = usePaneHead(o.onClose);
  const hidden = useHiddenPeople().includes(user.id);
  const status = statusOf(user);
  const presence = usePresence(user.id);
  const profile = user.profile ?? {};
  const icon = useContext(PeopleContext).icon;
  const guest = useGuest();
  const vip = useVips().ids.includes(user.id);
  // Pronouns and others' email addresses show as the workspace lets them.
  const rules = useNameRules();
  const pronouns = rules.pronouns ? profile.pronouns : "";
  // The parts the workspace turned off (admin › 프로필).
  const off = rules.profileHidden.split(",");
  const said = off.includes("name_pronunciation") ? "" : profile.name_pronunciation;
  const own = useOwnFields(user.id);
  // A section of the workspace's fields, as it shows: its name, its fields,
  // and on one's own the way to fill them in.
  const fieldSection = (section: "people" | "org" | "other") => !off.includes(section) && sectionHas(own.fields, own.values, section, mine) && (
    <section key={section} className="m-profile-section">
      <div className="m-profile-section-head">
        <h3>{t(section === "people" ? "profilePeople" : section === "org" ? "profileOrg" : "profileOther")}</h3>
        {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("about")}>{t("edit")}</button>}
      </div>
      <OwnFields t={t} language={o.language} user={user.id} section={section} mine={mine} onAdd={() => o.onEdit("about")} />
    </section>
  );
  const link = profileLink(user.id);
  // A line of its ⋮: one that opens a page of its own (out), one said in red (danger).
  const line = (words: string, run: () => void, how?: "out" | "danger") => (
    <button type="button" role="menuitem" className={how === "danger" ? "m-danger-item" : undefined} onClick={() => (setMore(false), run())}>
      <span>{words}</span>
      {how === "out" && <I.OpenInNew size={16} />}
    </button>
  );
  const asMenuOf = (from: "button" | "band") => asMenu === from && <ViewAsMenu t={t} workspace={o.workspace} icon={icon} onPick={setViewAs} onClose={() => setAsMenu("")} />;
  const dots = (
    <span className="m-activity-filterholder">
      <button type="button" className="m-outline m-profile-dots" aria-label={t("moreActions")} onClick={() => setMore(!more)}><I.Kebab size={20} /></button>
      {more && (
        <Menu t={t} onClose={() => setMore(false)} rows={{
          // Someone else's with an account in use, by a member and not a guest.
          share: user.id !== o.me && !guest && inUse(user)
            && line(t("shareContact"), () => broadcast({ type: "share_contact", user: user.id, name: calledName(user), org: user.is_external ? theirOrg : o.workspace })),
          "copy-shown-name": !user.deleted && line(t("copyDisplayName", { name: `@${calledName(user)}` }), () => o.onCopy(`@${calledName(user)}`, t("copied"))),
          "copy-link": line(t("copyProfileLink"), () => o.onCopy(link, t("linkCopied"))),
          "copy-id": line(t("copyMemberID"), () => o.onCopy(user.id, t("copied"))),
          files: line(mine ? t("myFiles") : t("viewFiles"), () => o.onFiles(user.id)),
          away: mine && line(t(presence.active ? "setAwayPlain" : "setActivePlain"), () => o.onAway(presence.active)),
          preferences: mine && line(t("viewPreferences"), o.onPreferences),
          account: mine && line(t("accountSettings"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"),
          passkey: mine && line(t("protectWithPasskey"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"),
          // Undone in Preferences.
          hide: user.id !== o.me && inUse(user) && !hidden
            && line(t("hidePersonNamed", { name: calledName(user) }), () => setHiding(true), "danger"),
        }} />
      )}
    </span>
  );
  return (
    <aside className="m-thread m-profile" aria-label={t("profile")}>
      <div className="m-thread-head">
        <div>
          {head.back && <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={head.back}><I.CaretLeft size={18} /></button>}
          <span className="m-shortcuts-title">{t("profile")}</span>
        </div>
        {head.close && (
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={head.close}>
            <I.Close size={18} />
          </button>
        )}
      </div>
      {viewAs && (
        <div className="m-profile-preview">
          <span className="m-activity-filterholder">
            <button type="button" className="m-profile-as" aria-expanded={asMenu === "band"} onClick={() => setAsMenu(asMenu ? "" : "band")}>
              {t(viewAs === "coworker" ? "viewingAsCoworker" : "viewingAsExternal")} <I.Caret size={14} />
            </button>
            {asMenuOf("band")}
          </span>
          <button type="button" className="m-green m-profile-exit" onClick={() => setViewAs("")}>{t("exitPreview")}</button>
        </div>
      )}
      <div className="m-profile-body">
        <div className="m-profile-photo">
          <Avatar name={calledName(user)} size={256} id={user.id} />
          {mine && <button type="button" className="m-profile-upload" onClick={o.onPhoto}>{t("uploadPhoto")}</button>}
          {viewAs === "external" && (
            <span className="m-profile-org">
              <span className="m-profile-org-icon">{icon ? <img src={icon} alt="" /> : initialsOf(o.workspace)}</span>
              {o.workspace}
            </span>
          )}
          {user.deleted && <span className="m-profile-state m-profile-gone"><I.Archive size={12} /> {t("deactivatedAccount")}</span>}
          {user.is_invited_user && (
            <span className="m-profile-state">
              <I.Envelope size={20} /> <span>{t("invitedMember")}</span>
              <span className="m-profile-state-why" role="img" aria-label={t("invitedMemberWhy")} title={t("invitedMemberWhy")}><I.Help size={20} /></span>
            </span>
          )}
        </div>
        <div className="m-profile-name">
          <h2>
            {fullName(user)}
            {vip && <span className="m-profile-vip-mark" role="img" aria-label="VIP"><I.Vip size={18} filled /></span>}
          </h2>
          {profile.name_recording && !off.includes("name_recording") && <NamePlay t={t} url={profile.name_recording.url} />}
          {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("profile")}>{t("edit")}</button>}
        </div>
        {profile.title && <p className="m-profile-title">{profile.title}</p>}
        {(pronouns || said) && <p className="m-profile-quiet m-profile-said">{[pronouns, said].filter(Boolean).join(" · ")}</p>}
        <OwnFields t={t} language={o.language} user={user.id} section="header" />
        {mine && !profile.name_pronunciation && !profile.name_recording && !(off.includes("name_pronunciation") && off.includes("name_recording")) && (
          <button type="button" className="m-link-button m-profile-add" onClick={() => o.onEdit("profile")}><I.Plus size={15} />{t("addPronunciation")}</button>
        )}
        <div className="m-profile-facts">
          {!user.deleted && <p className="m-profile-line"><span className="m-profile-icon"><PresenceDot presence={presence} size={16} label="" /></span> {presenceWords(t, presence)}</p>}
          {status && !user.deleted && (
            <p className="m-profile-line">
              <span className="m-profile-icon m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}
              {mine && (
                <button type="button" className="m-icon-button m-status-clear" aria-label={t("clearStatus")} onClick={o.onClearStatus}><I.Close size={12} /></button>
              )}
            </p>
          )}
          {viewAs !== "external" && !user.deleted && <p className="m-profile-line"><span className="m-profile-icon"><I.Clock size={20} /></span> {t("localTime", { time: localTime(o, user) })}</p>}
        </div>
        {mine ? (
          <div className="m-profile-buttons">
            <span className="m-profile-as-holder">
              <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
            </span>
            <span className="m-activity-filterholder m-profile-as-holder">
              <button type="button" className="m-outline" aria-expanded={asMenu === "button"} onClick={() => setAsMenu(asMenu ? "" : "button")}>
                <span className="m-profile-as-words">{t("viewAs")}</span> <I.Caret size={14} />
              </button>
              {asMenuOf("button")}
            </span>
            {dots}
          </div>
        ) : (
          <PersonButtons t={t} user={user} me={o.me} talk={talkWith(o.channels, user.id)} icon={20} onMessage={() => o.onMessage(user.id)} onCopy={o.onCopy}>{dots}</PersonButtons>
        )}
      </div>
      <section className="m-profile-section">
        <div className="m-profile-section-head">
          <h3>{t("contactInfo")}</h3>
          {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("contact")}>{t("edit")}</button>}
        </div>
        {profile.email && !off.includes("email") && (user.id === o.me || rules.emails !== "none") && (
          <div className="m-profile-contact">
            <span className="m-file-mark m-link-mark"><I.At size={16} /></span>
            <span>
              <small>{t("emailAddress")}</small>
              {user.deleted ? <span>{profile.email}</span> : <a href={`mailto:${profile.email}`}>{profile.email}</a>}
            </span>
          </div>
        )}
        {profile.phone && (
          <div className="m-profile-contact">
            <span className="m-file-mark m-link-mark"><I.Headphones size={16} /></span>
            <span>
              <small>{t("phoneNumber")}</small>
              <a href={`tel:${profile.phone}`}>{profile.phone}</a>
            </span>
          </div>
        )}
        <OwnFields t={t} language={o.language} user={user.id} section="contact" />
      </section>
      {viewAs !== "external" && (["people", "org"] as const).map((one) => fieldSection(one))}
      {viewAs === "external" ? (
        <section className="m-profile-section">
          <div className="m-profile-section-head"><h3>{t("permConnect")}</h3></div>
          <p className="m-profile-line">{t("notifyNothing")}</p>
        </section>
      ) : (
        !off.includes("about") && (mine || profile.start_date || sectionHas(own.fields, own.values, "about", false)) && (
          <section className="m-profile-section">
            <div className="m-profile-section-head">
              <h3>{t("aboutMe")}</h3>
              {mine && <button type="button" className="m-link-button" onClick={() => o.onEdit("about")}>{t("edit")}</button>}
            </div>
            {off.includes("start_date") ? null : profile.start_date ? (
              <p className="m-profile-line">
                <small>{t("startDate")}</small> {new Intl.DateTimeFormat(o.language, { dateStyle: "long" }).format(new Date(`${profile.start_date}T00:00`))}
              </p>
            ) : (
              mine && <button type="button" className="m-link-button m-profile-add" onClick={() => o.onEdit("about")}><I.Plus size={15} />{t("addStartDate")}</button>
            )}
            <OwnFields t={t} language={o.language} user={user.id} mine={mine} onAdd={() => o.onEdit("about")} />
          </section>
        )
      )}
      {viewAs !== "external" && fieldSection("other")}
      {user.id !== o.me && <RecentTalks t={t} id={user.id} me={o.me} channels={o.channels} onOpen={o.onOpen} />}
      {hiding && <HidePerson t={t} id={user.id} name={calledName(user)} onClose={() => setHiding(false)} />}
    </aside>
  );
}

/** The card a name shows when hovered: photo, full name, status, local time and its buttons. */
type CardProps = Shown & {
  user: User;
  channels: RawChannel[];
  anchor: DOMRect;
  onKeep: (keep: boolean) => void;
  onMessage: (id: string) => void;
  onOpen: (id: string) => void;
  onPhoto: () => void;
  onStatus: () => void;
  onCopy: (text: string, said: string) => void;
  onCalled: () => void;
};

// Its width (person.css).
const CARD = 342;

export function ProfileCard(o: CardProps) {
  const { t, user } = o;
  const mine = user.id === o.me;
  const status = statusOf(user);
  // Above the name; below it where there is no room above.
  const up = o.anchor.top > 290 ? { bottom: window.innerHeight - o.anchor.top + 6 } : { top: o.anchor.bottom + 6 };
  const place = { ...up, insetInlineStart: Math.max(8, Math.min(sidesOf(o.anchor).start, window.innerWidth - CARD - 8)) };
  if (user.is_bot && user.profile?.api_app_id && !user.deleted) return (
    <div className="m-profile-card" style={place} onMouseEnter={() => o.onKeep(true)} onMouseLeave={() => o.onKeep(false)}>
      <AppCard t={t} user={user} onMessage={() => o.onMessage(user.id)} onClose={o.onCalled} />
    </div>
  );
  return (
    <div className={`m-profile-card${user.deleted ? " m-profile-card-gone" : ""}`} style={place}
      onMouseEnter={() => o.onKeep(true)} onMouseLeave={() => o.onKeep(false)}>
      {user.deleted ? <div className="m-profile-card-role"><I.Archive size={12} /> {t("deactivatedAccount")}</div>
        : (user.is_primary_owner || user.is_owner) && <div className="m-profile-card-role">{t("workspaceOwner")}</div>}
      <button type="button" className="m-profile-card-who" onClick={() => o.onOpen(user.id)}>
        <Avatar name={calledName(user)} size={72} id={user.id} />
        <span>
          <strong>{mine ? noted(fullName(user), t("meWord")) : fullName(user)} {!user.deleted && <PresenceMark t={t} id={user.id} />}</strong>
          {user.profile?.title && <small>{user.profile.title}</small>}
        </span>
      </button>
      {status && !user.deleted && (
        <p className="m-profile-line"><span className="m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}</p>
      )}
      {!user.deleted && <p className="m-profile-line"><I.Clock size={20} /> {t("localTime", { time: localTime(o, user) })}</p>}
      {mine ? (
        <div className="m-profile-buttons">
          <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
          <button type="button" className="m-outline" onClick={o.onPhoto}>{t("uploadPhoto")}</button>
        </div>
      ) : (
        <PersonButtons t={t} user={user} me={o.me} talk={talkWith(o.channels, user.id)} icon={16}
          onMessage={() => o.onMessage(user.id)} onCopy={o.onCopy} onCalled={o.onCalled} />
      )}
    </div>
  );
}

/** The name of the organization someone of another is of, as team.info
 * names it by their team; "" for one's own, or none known. */
function useTheirOrganization(user: User): string {
  const [name, setName] = useState("");
  const team = user.is_external ? user.team_id ?? "" : "";
  useEffect(() => {
    setName("");
    if (!team) return;
    let shown = true;
    void callMethod("team.info", { team }).then((answer) => {
      const found = answer.ok ? (answer.team as { name?: string } | undefined)?.name : "";
      if (shown) setName(found ?? "");
    });
    return () => {
      shown = false;
    };
  }, [team]);
  return name;
}
