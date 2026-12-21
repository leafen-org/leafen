// A person's profile, as Slack's: the pane in the thread's place (pressing
// a name) — the photo (one's own with "사진 업로드"), the name (one's own with
// "편집"), how it is said, the status, the local time, the buttons (one's own:
// 상태 설정 · 다음으로 보기 · ⋮; another's: 메시지 · ⋮), contact information
// and "내 소개" — and the card a name shows when hovered. "다음으로 보기"
// shows one's own as a coworker or someone of another organization sees it,
// until "미리보기 종료".
import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { ACCOUNT_PAGE_PATH } from "@leafen/shared-web/commonSignIn";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";

import { EmojiFace } from "./EmojiFace";
import { HidePerson, useHiddenPeople } from "./hidePeople";
import * as I from "./icons";
import { usePaneOver } from "./paneRoom";
import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import { profileLink } from "./PersonMenu";
import { NamePlay } from "./NameRecording";
import { OwnFields, sectionHas, useOwnFields } from "./OwnFields";
import { PresenceDot, PresenceMark, presenceWords, statusWords } from "./Presence";
import { useNameRules } from "./quick";
import { usePresence } from "./usePresence";
import { Avatar } from "./ui";
import { PeopleContext, statusOf, type User } from "./usePeople";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { Catch } from "./Under";
import { useGuest } from "./guest";

type Shown = { t: Words; language: string; me: string };

/** The time where a person is, as "현지 시간 오후 4:05". */
export function localTime(o: { language: string }, user: User): string {
  try {
    return new Intl.DateTimeFormat(o.language, { ...clockShape(), timeZone: user.tz || undefined }).format(new Date());
  } catch {
    return new Intl.DateTimeFormat(o.language, clockShape()).format(new Date());
  }
}

const nameOf = (user: User) => user.profile?.display_name || user.profile?.real_name || user.real_name || user.name || user.id;

// A line of the menu: its words, what it does, and whether it opens a page of its own.
// A line's third word: "out" leaves for another page, "danger" is said in red.
type Line = [string, () => void, ("out" | "danger")?] | "line";

function Menu({ items, onClose }: { items: Line[]; onClose: () => void }) {
  // Under its button, over it where the window has no room below.
  const own = useRef<HTMLDivElement>(null);
  const [up, setUp] = useState(false);
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    if (box && box.bottom > window.innerHeight - 8 && box.top - box.height - 40 > 8) setUp(true);
  }, []);
  return (
    <>
      <div className="m-menu-catch" role="presentation" onClick={onClose} />
      <div ref={own} className={`m-menu m-profile-more${up ? " m-profile-more-up" : ""}`} role="menu">
        {items.map((item, i) =>
          item === "line" ? (
            <div key={i} className="m-menu-line" role="separator" />
          ) : (
            <button key={item[0]} type="button" role="menuitem" className={item[2] === "danger" ? "m-danger-item" : undefined} onClick={() => (onClose(), item[1]())}>
              <span>{item[0]}</span>
              {item[2] === "out" && <I.OpenInNew size={16} />}
            </button>
          ),
        )}
      </div>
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
  onClose: () => void;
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
  const over = usePaneOver();
  const hidden = useHiddenPeople().includes(user.id);
  const status = statusOf(user);
  const presence = usePresence(user.id);
  const profile = user.profile ?? {};
  const icon = useContext(PeopleContext).icon;
  const guest = useGuest();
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
  const asMenuOf = (from: "button" | "band") => asMenu === from && <ViewAsMenu t={t} workspace={o.workspace} icon={icon} onPick={setViewAs} onClose={() => setAsMenu("")} />;
  return (
    <aside className="m-thread m-profile" aria-label={t("profile")}>
      <div className="m-thread-head">
        <div>
          {over && <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={o.onClose}><I.CaretLeft size={18} /></button>}
          <span className="m-shortcuts-title">{t("profile")}</span>
        </div>
        {!over && (
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={o.onClose}>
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
          <Avatar name={nameOf(user)} size={256} id={user.id} />
          {mine && <button type="button" className="m-profile-upload" onClick={o.onPhoto}>{t("uploadPhoto")}</button>}
          {viewAs === "external" && (
            <span className="m-profile-org">
              <span className="m-profile-org-icon">{icon ? <img src={icon} alt="" /> : initialsOf(o.workspace)}</span>
              {o.workspace}
            </span>
          )}
        </div>
        <div className="m-profile-name">
          <h2>{nameOf(user)}</h2>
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
          <p className="m-profile-line"><span className="m-profile-icon"><PresenceDot presence={presence} size={16} label="" /></span> {presenceWords(t, presence)}</p>
          {status && (
            <p className="m-profile-line">
              <span className="m-profile-icon m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}
              {mine && (
                <button type="button" className="m-icon-button m-status-clear" aria-label={t("clearStatus")} onClick={o.onClearStatus}><I.Close size={12} /></button>
              )}
            </p>
          )}
          {viewAs !== "external" && <p className="m-profile-line"><span className="m-profile-icon"><I.Clock size={20} /></span> {t("localTime", { time: localTime(o, user) })}</p>}
        </div>
        <div className="m-profile-buttons">
          {mine ? (
            <>
              <span className="m-profile-as-holder">
                <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
              </span>
              <span className="m-activity-filterholder m-profile-as-holder">
                <button type="button" className="m-outline" aria-expanded={asMenu === "button"} onClick={() => setAsMenu(asMenu ? "" : "button")}>
                  <span className="m-profile-as-words">{t("viewAs")}</span> <I.Caret size={14} />
                </button>
                {asMenuOf("button")}
              </span>
            </>
          ) : (
            <button type="button" className="m-outline" onClick={() => o.onMessage(user.id)}><I.Thread size={16} /> {t("messageWord")}</button>
          )}
          <span className="m-activity-filterholder">
            <button type="button" className="m-outline m-profile-dots" aria-label={t("moreActions")} onClick={() => setMore(!more)}><I.Kebab size={16} /></button>
            {more && (
              <Menu
                onClose={() => setMore(false)}
                items={[
                  [t("copyDisplayName", { name: `@${nameOf(user)}` }), () => o.onCopy(`@${nameOf(user)}`, t("copied"))],
                  "line",
                  // Someone else's, by a member (Slack's: not by guests).
                  ...(user.id !== o.me && !guest && !user.is_bot && !user.deleted
                    ? ([[t("shareContact"), () => broadcast({ type: "share_contact", user: user.id, name: nameOf(user), org: user.is_external ? theirOrg : o.workspace })], "line"] as Line[])
                    : []),
                  ...(mine
                    ? ([
                        [t("viewPreferences"), o.onPreferences],
                        [t("accountSettings"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"],
                        [t("protectWithPasskey"), () => openOwnPlace(ACCOUNT_PAGE_PATH), "out"],
                        "line",
                      ] as Line[])
                    : []),
                  [mine ? t("myFiles") : t("viewFiles"), () => o.onFiles(user.id)],
                  ...(mine ? ([[t(presence.active ? "setAwayPlain" : "setActivePlain"), () => o.onAway(presence.active)]] as [string, () => void][]) : []),
                  "line",
                  [t("copyMemberID"), () => o.onCopy(user.id, t("copied"))],
                  [t("copyProfileLink"), () => o.onCopy(link, t("linkCopied"))],
                  // As Slack's last line for someone else; undone in Preferences.
                  ...(user.id !== o.me && !user.is_bot && !user.deleted && !hidden
                    ? ([[t("hidePersonNamed", { name: nameOf(user) }), () => setHiding(true), "danger"]] as Line[])
                    : []),
                ]}
              />
            )}
          </span>
        </div>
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
              <a href={`mailto:${profile.email}`}>{profile.email}</a>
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
      {hiding && <HidePerson t={t} id={user.id} name={nameOf(user)} onClose={() => setHiding(false)} />}
    </aside>
  );
}

/** The card a name shows when hovered: photo, name, status, local time and its buttons. */
type CardProps = Shown & {
  user: User;
  anchor: DOMRect;
  onKeep: (keep: boolean) => void;
  onMessage: (id: string) => void;
  onOpen: (id: string) => void;
  onPhoto: () => void;
  onStatus: () => void;
};

export function ProfileCard(o: CardProps) {
  const { t, user } = o;
  const mine = user.id === o.me;
  const status = statusOf(user);
  // Above the name, as Slack's; below it where there is no room above.
  const place = o.anchor.top > 290 ? { bottom: window.innerHeight - o.anchor.top + 6 } : { top: o.anchor.bottom + 6 };
  return (
    <div className="m-profile-card" style={{ ...place, left: Math.max(8, Math.min(o.anchor.left, window.innerWidth - 308)) }} onMouseEnter={() => o.onKeep(true)} onMouseLeave={() => o.onKeep(false)}>
      {(user.is_primary_owner || user.is_owner) && <div className="m-profile-card-role">{t("workspaceOwner")}</div>}
      <button type="button" className="m-profile-card-who" onClick={() => o.onOpen(user.id)}>
        <Avatar name={nameOf(user)} size={72} id={user.id} />
        <span>
          <strong>{nameOf(user)}{mine && ` (${t("meWord")})`} <PresenceMark t={t} id={user.id} /></strong>
          {user.profile?.title && <small>{user.profile.title}</small>}
        </span>
      </button>
      {status && (
        <p className="m-profile-line"><span className="m-status-emoji"><EmojiFace name={status.emoji} /></span> {statusWords(t, status.text, status.canonical)}</p>
      )}
      <p className="m-profile-line"><I.Clock size={16} /> {t("localTime", { time: localTime(o, user) })}</p>
      <div className="m-profile-buttons">
        {mine ? (
          <>
            <button type="button" className="m-outline" onClick={o.onStatus}>{t(status ? "editStatus" : "setStatus")}</button>
            <button type="button" className="m-outline" onClick={o.onPhoto}>{t("uploadPhoto")}</button>
          </>
        ) : (
          <button type="button" className="m-outline" onClick={() => o.onMessage(user.id)}><I.Thread size={16} /> {t("messageWord")}</button>
        )}
      </div>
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
