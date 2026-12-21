// The settings, a page of their own as the original's: General — storage,
// start page, workspaces, appearance, density, opening PDFs, hover cards,
// sounds, sharing suggestions, and the language, which is the account's —;
// Privacy — what was searched for, the people blocked, and all of one's files
// to take along —; Notifications; and Manage apps — the apps installed on the
// server that the person connected to the drive.
import { useEffect, useState, type ReactNode } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { api, saveFrom, type Settings as SettingsShape, type SettingsChange } from "../api";
import { refusalOf } from "../refusals";
import { formatSize } from "../format";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { OfflineSetting } from "../offline/OfflineSetting";
import { go } from "../router";
import { AccountMenu } from "../shell/AccountMenu";
import { useDrive } from "../state";
import { BlockedPeople } from "../files/BlockedPeople";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { ManageApps } from "./ManageApps";
import { useTabTitle } from "../shell/tabTitle";

function Choice<K extends keyof SettingsShape>({ name, setting, options }: { name: string; setting: K; options: [SettingsShape[K], MessageKey][] }) {
  const { settings, saveSettings } = useDrive();
  return (
    <div className="choices" role="radiogroup" aria-label={name}>
      {options.map(([value, label]) => (
        <label key={String(value)} className="choice">
          <input type="radio" name={String(setting)} checked={settings[setting] === value} onChange={() => void saveSettings({ [setting]: value } as SettingsChange)} />
          {t(label)}
        </label>
      ))}
    </div>
  );
}

type ToggleSetting = "showWorkspaces" | "hoverCards" | "sounds" | "sharingSuggestions" | "notifyBrowser" | "notifyEmail" | "notifyDigest" | "hangulFiles" | "viewHistory";

function Toggle({ setting, label, said, barred = false }: {
  setting: ToggleSetting; label: MessageKey; /** Its words drawn otherwise, as one with a term explained. */ said?: ReactNode; /** What the organization has turned off. */ barred?: boolean;
}) {
  const { settings, saveSettings } = useDrive();
  return (
    <label className="choice">
      <input type="checkbox" checked={Boolean(settings[setting])} disabled={barred} onChange={(event) => void saveSettings({ [setting]: event.target.checked })} />
      {said ? <span>{said}</span> : t(label)}
      {barred && <span className="muted"> {t("settings.barred")}</span>}
    </label>
  );
}

/** Words with one term in them that tells more on pointing at it, as the original's "list restarting". */
function Explained({ text, term, tip }: { text: string; term: string; tip: string }) {
  const at = text.indexOf(term);
  if (at < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, at)}
      <button type="button" className="text-button settings-term" data-tip={`${term}\n${tip}`} data-tip-titled onClick={(event) => event.preventDefault()}>
        {term}
      </button>
      {text.slice(at + term.length)}
    </>
  );
}

function Section({ title, children }: { title: MessageKey; children: ReactNode }) {
  return (
    <section className="settings-section" aria-label={t(title)}>
      <h2>{t(title)}</h2>
      {children}
    </section>
  );
}

const tabs = { general: "settings.general", privacy: "settings.privacy", notifications: "settings.notifications", apps: "settings.apps" } as const satisfies Record<string, MessageKey>;
type Tab = keyof typeof tabs;

/** The tab the address names (?tab=notifications, which the mails' foot leads to), so the browser's back and a link keep it. */
const tabNow = (): Tab => {
  const tab = new URLSearchParams(window.location.search).get("tab") ?? "";
  return tab in tabs ? (tab as Tab) : "general";
};

export function Settings({ session }: { session: Session }) {
  const tab = tabNow();
  useTabTitle(t("settings.title"));
  const back = () => (window.history.length > 1 ? window.history.back() : go("/drive/home"));
  return (
    <div className="settings-page">
      <header className="settings-head">
        <button className="icon-button settings-back" aria-label={t("settings.back")} onClick={back}>
          <Icon name="back" size={22} />
        </button>
        <h1>{t("settings.title")}</h1>
        <span className="grow" />
        <AccountMenu session={session} />
      </header>
      <nav className="settings-tabs" aria-label={t("settings.title")}>
        {(Object.keys(tabs) as Tab[]).map((name) => (
          <button key={name} className={`settings-tab${tab === name ? " on" : ""}`} aria-current={tab === name ? "page" : undefined} onClick={() => go(name === "general" ? "/drive/settings" : `/drive/settings?tab=${name}`, true)}>
            {t(tabs[name])}
          </button>
        ))}
      </nav>
      <main className="settings-main">
        <div className="settings-body">{tab === "general" ? <General /> : tab === "privacy" ? <Privacy /> : tab === "apps" ? <ManageApps /> : <Notifications />}</div>
      </main>
    </div>
  );
}

function General() {
  const { about, settings } = useDrive();
  return (
    <>
      <Section title="settings.storage">
        <div className="settings-storage">
          <Icon name="cloud" size={28} />
          <span>
            <span className="settings-storage-name">{t("storage.total")}</span>
            <span className="settings-storage-used">{formatSize(about.storageQuota.usage)}</span>
          </span>
        </div>
        <button className="text-button settings-manage" onClick={() => go("/drive/storage")}>
          {t("settings.manageStorage")}
        </button>
      </Section>
      <Section title="settings.startPage">
        <Choice name={t("settings.startPage")} setting="startPage" options={[["home", "settings.startHome"], ["my-drive", "settings.startMyDrive"]]} />
      </Section>
      <Section title="settings.workspaces">
        <Toggle setting="showWorkspaces" label="settings.showWorkspaces" />
      </Section>
      <Section title="settings.appearance">
        <Choice name={t("settings.appearance")} setting="appearance" options={[["light", "settings.light"], ["dark", "settings.dark"], ["system", "settings.system"]]} />
      </Section>
      <Section title="settings.density">
        <Choice name={t("settings.density")} setting="density" options={[["comfortable", "settings.comfortable"], ["cozy", "settings.cozy"], ["compact", "settings.compact"]]} />
      </Section>
      <Section title="settings.openPdfs">
        <Choice name={t("settings.openPdfs")} setting="openPdfs" options={[["new-tab", "settings.pdfNewTab"], ["preview", "settings.pdfPreview"]]} />
      </Section>
      <Section title="offline.title">
        <OfflineSetting />
      </Section>
      <Section title="settings.hoverCards">
        <Toggle setting="hoverCards" label="settings.hoverCardsBody" />
      </Section>
      <Section title="settings.sounds">
        <Toggle setting="sounds" label="settings.soundsBody" said={<Explained text={t("settings.soundsBody")} term={t("settings.soundsRestart")} tip={t("settings.soundsRestartTip")} />} />
      </Section>
      <Section title="settings.sharing">
        <Toggle setting="sharingSuggestions" label="settings.sharingBody" barred={!settings.organization.sharingSuggestions} />
      </Section>
      <Section title="settings.hangul">
        <Toggle setting="hangulFiles" label="settings.hangulBody" />
      </Section>
      <Section title="settings.language">
        <a href="/account" className="outline-button settings-button">
          {t("settings.changeLanguage")}
        </a>
      </Section>
    </>
  );
}

/** What the drive keeps of what the person did, and those kept away from them. */
function Privacy() {
  const { about, settings, fail } = useDrive();
  const [searches, setSearches] = useState<string[]>([]);
  const [open, setOpen] = useState(false);
  useEffect(() => void api.searches().then((answer) => setSearches(answer.searches), fail), [fail]);
  const forget = (text?: string) => void api.forgetSearch(text).then(() => setSearches(text === undefined ? [] : searches.filter((one) => one !== text)), fail);
  return (
    <>
      <Section title="settings.searches">
        <button className="outline-button settings-button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {t("settings.searchesManage")}
        </button>
        <p className="settings-said">{t("settings.searchesBody")}</p>
        {open && (searches.length ? (
          <>
            <ul className="settings-searches">
              {searches.map((text) => (
                <li key={text}>
                  <Icon name="clock" size={18} />
                  <span className="grow file-name">{text}</span>
                  <button className="icon-button small" aria-label={t("search.forget", { text })} onClick={() => forget(text)}>
                    <Icon name="close" size={16} />
                  </button>
                </li>
              ))}
            </ul>
            <button className="text-button" onClick={() => forget()}>
              {t("settings.searchesForget")}
            </button>
          </>
        ) : (
          <p className="settings-said">{t("settings.searchesNone")}</p>
        ))}
      </Section>
      <Section title="dashboard.title">
        <Toggle setting="viewHistory" label="dashboard.everywhere" barred={!settings.organization.viewHistory} />
      </Section>
      <Section title="block.people">
        <p className="settings-said">{t("block.peopleBody")}</p>
        <BlockedPeople />
      </Section>
      {/* Gone where the organization keeps its people from it, as the original's Takeout. */}
      {about.leafenCanTakeOut !== false && (
        <Section title="settings.export">
          <ExportDrive />
        </Section>
      )}
    </>
  );
}

function Notifications() {
  return (
    <>
      <Section title="settings.browser">
        <Toggle setting="notifyBrowser" label="settings.browserBody" />
      </Section>
      <Section title="settings.email">
        <Toggle setting="notifyEmail" label="settings.emailBody" />
        <p className="settings-said settings-under">{t("settings.emailNote")}</p>
        <Toggle setting="notifyDigest" label="settings.digestBody" />
      </Section>
    </>
  );
}

/**
 * The person's whole drive as one zip, as Google Takeout exports Drive: the
 * server gives an address that downloads it for ten minutes, which the
 * browser opens, so the archive goes straight to disk.
 */
function ExportDrive() {
  const { fail } = useDrive();
  const [busy, setBusy] = useState(false);
  const start = () => {
    setBusy(true);
    fetchSignedIn("/drive/takeout/v1/archive", { method: "POST" })
      .then(async (response) => {
        if (!response.ok) throw await refusalOf(response);
        const { downloadUrl } = (await response.json()) as { downloadUrl: string };
        saveFrom(downloadUrl);
      })
      .catch(fail)
      .finally(() => setBusy(false));
  };
  return (
    <>
      <button className="outline-button settings-button" disabled={busy} onClick={start}>
        {t("settings.exportRun")}
      </button>
      <p className="settings-said">{t("settings.exportBody")}</p>
    </>
  );
}
