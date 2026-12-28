import { FormEvent, useEffect, useRef, useState, type ReactNode } from "react";
import { useWaitingNote } from "@/lib/pendingChoice";
import { isUncertainWrite as isUncertainWriteError } from "@/lib/uncertainWrites";
import { isWriteUncertainText, userErrorText, writeUncertainMark } from "@/lib/settingsErrors";
import { useSettingsUnsaved } from "@/components/settings/settingsUnsaved";
import { AdministratorServerIdentity } from "./AdministratorServerIdentity";
import { AdministratorServerUsage } from "./AdministratorServerUsage";
import { BackupOffLine } from "./BackupOffLine";
import { AdministratorServerBuild } from "./AdministratorServerBuild";
import { AdministratorCommercialLicense } from "./AdministratorCommercialLicense";
import { SettingSwitch } from "./AdministratorSettingRows";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import type {
  AdministratorSettings,
  AdministratorSettingsInput,
} from "../../administratorWire.generated";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import { refreshRuntimeConfig } from "../../lib/runtimeConfigService";
import { useNoticeFor } from "@/lib/useNoticeFor";
import type { Session } from "../../types";
import { ManageApps, type ManageAppsPlace } from "@/components/manageApps/ManageApps";
import { AppPlatformMissingNotice } from "@/components/apps/AppPlatformMissing";
import { useAppPlatformKnown, useAppPlatformMissing } from "@/lib/appPlatformAvailability";
import { pushRoute } from "@/lib/router";
import { AdministratorAuditLog } from "./AdministratorAuditLog";
import { AdministratorRequestLog } from "./AdministratorRequestLog";
import { AdministratorNetworkProxy } from "./AdministratorNetworkProxy";
import { AdministratorOutwardConnections } from "./AdministratorOutwardConnections";
import { AdministratorPushRelay } from "./AdministratorPushRelay";
import { AdministratorDataManagement } from "./AdministratorDataManagement";
import { AdministratorPlaceSearchSettings } from "./AdministratorPlaceSearchSettings";
import { AdministratorMapSettings } from "./AdministratorMapSettings";
import { mapFieldErrorOf, type MapFieldError } from "./administratorMapFieldErrors";
import { AdministratorEmailSettings, type SmtpFieldError } from "./AdministratorEmailSettings";
import { AdministratorSignInSettings, type EarlierOIDC, type ProviderField } from "./AdministratorSignInSettings";
import { AdministratorUpdateSettings } from "./AdministratorUpdateSettings";
import { AdministratorTunnel } from "./AdministratorTunnel";
import { AdministratorAccountBelongings } from "./AdministratorAccountBelongings";
import { AdministratorUserManagement } from "./AdministratorUserManagement";
import { PersonSteps } from "./PersonSteps";
import { mapDraft, placeSearchDraft, relayKept, settingsDraft } from "./administratorSettingsDraft";
import styles from "./AdministratorSettingsPage.module.css";
import { LeafenApiError } from "@/apiTransport";
import { administratorErrorCodes } from "@/administratorWire.generated";
import { SettingsSectionTitle } from "@/components/settings/SettingsSectionTitle";
import { SettingsSaveBar } from "./SettingsSaveBar";
import { authErrorCodes } from "@/authWire.generated";
import { listed } from "@/lib/sentenceGap";

/** The server's apps ("앱 관리"), or the services alone on a build without the app platform, with why the App Store edition has none. */
function ServerApps({ session, place, onPlace }: { session: Session; place: ManageAppsPlace; onPlace?(place: ManageAppsPlace): void }) {
  const missing = useAppPlatformMissing();
  // Until the server has said, as it answers on nearly every build.
  const platform = useAppPlatformKnown() !== false;
  return (
    <section className={styles.section} data-administrator-apps-missing={missing || undefined}>
      <ManageApps session={session} place={place} platform={platform && missing === ""} open={pushRoute} onPlace={onPlace} />
      {missing ? <AppPlatformMissingNotice missing={missing} /> : null}
    </section>
  );
}

export type AdministratorSettingsSection = "general" | "users" | "managed" | "apps" | "audit" | "email" | "providers" | "tunnel" | "map" | "updates" | "data" | "standby" | "restore";

export function AdministratorSettingsContent({
  section,
  session,
  initialSettings,
  onSettingsChange,
  apps,
  onAppsPlace,
  heldMove,
  askedBelongings,
  askedAccount,
  onSelectSection,
  onOpenConnections,
  onOpenOrganizationAudit,
  managed,
}: {
  section: AdministratorSettingsSection;
  session: Session;
  initialSettings: AdministratorSettings;
  onSettingsChange: (settings: AdministratorSettings) => void;
  /** Where "앱 관리" opens: a tab of it, an installed app's details, a catalog's plugin to review. */
  apps?: ManageAppsPlace;
  /** Another place of it was opened, for the address to name. */
  onAppsPlace?: (place: ManageAppsPlace) => void;
  /** The move a notice opened the data section for ("" where it names none), said there when it no longer is stuck. */
  heldMove?: string;
  /** The address asks for the accounts to choose for, as their notice's does (AdministratorAccountBelongings.tsx). */
  askedBelongings?: boolean;
  /** The account the address asks the users' list for, as a service that took its person out leads here. */
  askedAccount?: string;
  /** Goes to another of the server's pages: backups, its standby, restoring. */
  onSelectSection?: (section: AdministratorSettingsSection) => void;
  /** Opens the server's SSO connections, where the page shows them. */
  onOpenConnections?: () => void;
  /** Opens the organization's audit log, for one who reads it; null while that is read (AdministratorAuditLog). */
  onOpenOrganizationAudit?: (() => void) | null;
  /** The managed accounts, the organization module's, which the server management page draws. */
  managed?: ReactNode;
}) {
  const { t: tc } = useTranslation("serverConsole");
  const [settings, setSettings] = useState(initialSettings);
  const [draft, setDraft] = useState<AdministratorSettingsInput>(() => settingsDraft(initialSettings));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // What an agent left to the person here and they finished: the section reads again.
  const [stepsDone, setStepsDone] = useState(0);
  // The mail field the server says is missing, shown under it.
  const [smtpFieldError, setSmtpFieldError] = useState<SmtpFieldError | null>(null);
  const [issuerError, setIssuerError] = useState("");
  const [providerFieldError, setProviderFieldError] = useState<{ field: ProviderField; message: string } | null>(null);
  // The map or place search field the server says is missing or wrong, shown under it.
  const [mapFieldError, setMapFieldError] = useState<MapFieldError | null>(null);
  // "Saved" belongs to the section it was saved in.
  const [notice, setNotice] = useNoticeFor<string>(section);
  // What isn't saved yet: the save bar says so, and leaving settings asks.
  const dirty = JSON.stringify(cleanSettingsDraft(draft)) !== JSON.stringify(cleanSettingsDraft(settingsDraft(settings)));
  useSettingsUnsaved(dirty, (section) => section.startsWith("server-"));
  // A save's refusal is about what was to be saved: once nothing is left
  // unsaved, it goes, on every server section (2026-11-06: "이메일 인증을
  // 요구하려면 먼저 SMTP를 켜세요" stayed after SMTP was turned back on, and
  // followed to 가입 및 로그인). One whose answer didn't come stays.
  useEffect(() => {
    if (!dirty) setError((current) => (isWriteUncertainText(current) ? current : ""));
  }, [dirty]);
  // A save the server hasn't answered in ten seconds says so in the bar.
  const waitingNote = useWaitingNote(busy);
  // The window's settings read again — a change whose answer didn't come may
  // have been taken after all — are what this shows, unless a change made
  // here isn't saved yet.
  const shownFrom = useRef(initialSettings);
  useEffect(() => {
    if (initialSettings === shownFrom.current) return;
    shownFrom.current = initialSettings;
    // A save whose answer didn't come and that the server holds is saved;
    // one it doesn't hold stays as the change not saved, now known as such.
    const held = JSON.stringify(cleanSettingsDraft(settingsDraft(initialSettings))) === JSON.stringify(cleanSettingsDraft(draft));
    if (dirty && !held) {
      setError((current) => (isWriteUncertainText(current) ? "" : current));
      return;
    }
    setError((current) => (isWriteUncertainText(current) ? "" : current));
    setSettings(initialSettings);
    setDraft(settingsDraft(initialSettings));
  }, [initialSettings]);

  async function refresh() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const loaded = await api.administratorSettings(session);
      // What was changed here and not saved stays over what is read again;
      // a field the other change took too shows its new value, and the
      // notice gives what was typed here (2026-11-06: reading again after
      // another administrator's save dropped the contact being typed).
      const { merged, clashes } = mergeDraft(settingsDraft(settings), draft, settingsDraft(loaded));
      setSettings(loaded);
      setDraft(merged);
      onSettingsChange(loaded);
      if (clashes.shown.length) setNotice(tc("shell.reloadClashes", { values: listed(clashes.shown.map((value) => tc("shell.reloadClashValue", { value }))) }));
      else if (clashes.hidden) setNotice(tc("shell.reloadClashesHidden"));
    } catch (caught) {
      setError(messageFor(
        caught,
        "administratorSettings.read",
      ));
    } finally {
      setBusy(false);
    }
  }

  // The return address answer leaves the draft as it is: none of it is in it.
  function applyProviderReturn(next: AdministratorSettings) {
    setSettings(next);
    onSettingsChange(next);
  }

  // The read log's switch and the phone app push relay's save as they are turned, with the rest as saved.
  async function saveAtOnce(change: Pick<AdministratorSettingsInput, "readLog" | "pushRelay">) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const saved = await api.saveAdministratorSettings(session, cleanSettingsDraft({ ...settingsDraft(settings), ...change }));
      setSettings(saved);
      setDraft(settingsDraft(saved));
      onSettingsChange(saved);
      setNotice(tc("shell.saved"));
    } catch (caught) {
      setError(messageFor(caught, "administratorSettings.save"));
    } finally {
      setBusy(false);
    }
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft) return;
    setBusy(true);
    setError("");
    setNotice("");
    // Each save's answer decides what the fields say under them: one that saved clears what an earlier refusal
    // left there, and a refusal names only the field it is about.
    const clearFieldErrors = () => { setSmtpFieldError(null); setProviderFieldError(null); setIssuerError(""); setMapFieldError(null); };
    try {
      const saved = await api.saveAdministratorSettings(session, cleanSettingsDraft(draft));
      clearFieldErrors();
      setSettings(saved);
      setDraft(settingsDraft(saved));
      onSettingsChange(saved);
      void refreshRuntimeConfig();
      setNotice(tc("shell.saved"));
    } catch (caught) {
      clearFieldErrors();
      const code = caught instanceof LeafenApiError ? caught.code : "";
      const mapField = mapFieldErrorOf(code, tc);
      if (mapField) setMapFieldError(mapField);
      else if (code === administratorErrorCodes.smtpHostRequired) setSmtpFieldError({ field: "host", message: tc("email.hostRequired") });
      else if (code === administratorErrorCodes.smtpSenderInvalid) setSmtpFieldError({ field: "senderAddress", message: tc("email.senderInvalid") });
      else if (code === administratorErrorCodes.smtpPasswordRequired) setSmtpFieldError({ field: "password", message: tc("email.passwordRequired") });
      else if (code === administratorErrorCodes.emailVerificationNeedsSmtp) setError(tc("email.verificationNeedsSmtp"));
      else if (providerFieldOfCode[code]) setProviderFieldError({ field: providerFieldOfCode[code], message: tc(`providers.${providerFieldOfCode[code]}Required`) });
      else if (code === administratorErrorCodes.oidcIssuerInvalid) setIssuerError(tc("providers.issuerRequired"));
      // An issuer that doesn't answer with usable OpenID settings isn't saved.
      else if (code === authErrorCodes.providerUnavailable || code === authErrorCodes.providerResponseInvalid) setIssuerError(tc("providers.issuerUnusable"));
      else setError(messageFor(
        caught,
        "administratorSettings.save",
      ));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className={styles.adminConsole} data-surface="server-admin">
      <PersonSteps session={session} section={section} onDone={() => { setStepsDone((done) => done + 1); void refresh(); }} />
      {section === "data" || section === "standby" || section === "restore" ? (
        <AdministratorDataManagement key={`${session.user.id}:${stepsDone}`} session={session} part={section} heldMove={heldMove} onSelectSection={onSelectSection} />
      ) : section === "users" ? (
        <>
          <AdministratorAccountBelongings key={`belongings-${session.user.id}`} session={session} asked={askedBelongings} />
          <AdministratorUserManagement key={`${session.user.id}:${stepsDone}:${askedAccount ?? ""}`} session={session} asked={askedAccount} />
        </>
      ) : section === "managed" ? (
        managed ?? null
      ) : section === "apps" ? (
        <ServerApps key={`${session.user.id}:${stepsDone}`} session={session} place={apps ?? {}} onPlace={onAppsPlace} />
      ) : section === "audit" ? (
        <>
          <AdministratorAuditLog key={session.user.id} session={session} onOpenOrganizationAudit={onOpenOrganizationAudit} />
          <AdministratorRequestLog key={`log-${session.user.id}`} session={session} />
          {/* The server's read log, kept for every read unless turned off here (Leafen's own). */}
          <section className={styles.section} aria-labelledby="administrator-read-log-title" data-administrator-read-log={settings.readLog.enabled}>
            <div className={styles.sectionHeader}>
              <div><SettingsSectionTitle id="administrator-read-log-title" className={styles.sectionTitle}>{tc("readLog.title")}</SettingsSectionTitle></div>
            </div>
            <div className={styles.settingRows}>
              <SettingSwitch title={tc("readLog.keep")} description={tc("readLog.meta")} on={settings.readLog.enabled} disabled={busy}
                onChange={(enabled) => void saveAtOnce({ readLog: { enabled } })} />
              {error ? <p className={styles.settingNote} role="alert" {...writeUncertainMark(error)}>{error}</p> : null}
            </div>
          </section>
        </>
      ) : section === "tunnel" ? (
        <>
          <AdministratorTunnel key={session.user.id} session={session} />
          <AdministratorNetworkProxy key={`proxy-${session.user.id}:${stepsDone}`} session={session} />
          <AdministratorOutwardConnections key={`outward-${session.user.id}:${stepsDone}`} session={session} />
          {relayKept(settings) ? <AdministratorPushRelay on={settings.pushRelay.enabled} busy={busy} error={error}
            onSave={(enabled) => saveAtOnce({ pushRelay: { enabled } })} /> : null}
        </>
      ) : (
      <form onSubmit={(event) => void save(event)}>
        {section === "email" ? (
          <AdministratorEmailSettings session={session} settings={settings} smtp={draft.smtp} busy={busy} fieldError={smtpFieldError} onChange={updateSMTP}
            saved={JSON.stringify(draft.smtp) === JSON.stringify(settingsDraft(settings).smtp)}
            about={JSON.stringify([settingsDraft(settings).smtp, draft.smtp])} />
        ) : section === "general" ? (<>
          <BackupOffLine session={session} place="settings" onTurnOn={onSelectSection ? () => onSelectSection("data") : undefined} />
          <AdministratorServerIdentity serverId={settings.serverId} name={draft.serverName ?? ""} alias={settings.serverAlias} busy={busy}
            onNameChange={(serverName) => setDraft((current) => ({ ...current, serverName }))} />
          <AdministratorServerUsage key={session.user.id} session={session} />
          <AdministratorCommercialLicense key={`license-${session.user.id}`} session={session} />
        </>) : section === "updates" ? (<>
          <AdministratorUpdateSettings
            status={settings.updates}
            outwardOff={settings.outwardConnectionsOff}
            value={draft.updates ?? { enabled: settings.updates.enabled }}
            sponsorStatus={settings.sponsorCredit}
            sponsorValue={draft.sponsorCredit ?? { enabled: settings.sponsorCredit.enabled }}
            busy={busy}
            onChange={(change) => setDraft((current) => ({
              ...current,
              updates: { ...(current.updates ?? { enabled: settings.updates.enabled }), ...change },
            }))}
            onSponsorChange={(change) => setDraft((current) => ({
              ...current,
              sponsorCredit: { ...(current.sponsorCredit ?? { enabled: settings.sponsorCredit.enabled }), ...change },
            }))}
          />
          <AdministratorServerBuild key={session.user.id} session={session} />
        </>) : section === "map" ? (
          <AdministratorMapSettings
            searchSettings={<AdministratorPlaceSearchSettings value={draft.placeSearch??placeSearchDraft(settings)}
              status={settings.placeSearch} busy={busy} fieldError={mapFieldError}
              onChange={change=>{setMapFieldError(null);setDraft(current=>
                ({...current,placeSearch:{...(current.placeSearch??placeSearchDraft(settings)),...change}}));}}/>}
            value={draft.map ?? mapDraft(settings)}
            environmentDisabled={settings.map.environmentDisabled}
            outwardOff={settings.outwardConnectionsOff}
            busy={busy}
            fieldError={mapFieldError}
            onChange={(change) => { setMapFieldError(null); setDraft((current) => ({
              ...current,
              map: { ...(current.map ?? mapDraft(settings)), ...change },
            })); }}
          />
        ) : (
          <AdministratorSignInSettings session={session} settings={settings} draft={draft} busy={busy}
            providerError={providerFieldError} issuerError={issuerError}
            onDraft={(change) => setDraft((current) => ({ ...current, ...change }))}
            onGoogle={updateGoogle} onOIDC={updateOIDC} onProviderReturn={applyProviderReturn}
            onOpenConnections={onOpenConnections} />
        )}
        {/* It comes up when there is something to say or save; a refusal can start over from what's saved. */}
        {dirty || error || notice ? (
          <SettingsSaveBar>
            <span aria-live="polite" data-settings-unsaved={dirty && !error ? "true" : undefined} {...writeUncertainMark(error)}>
              {error || (busy && waitingNote ? waitingNote : dirty ? tc("shell.unsaved") : notice)}</span>
            {error ? <button type="button" className={styles.secondaryButton} onClick={() => void refresh()} disabled={busy}>{tc("shell.reload")}</button> : null}
            {dirty ? <button type="submit" className={styles.primaryButton} disabled={busy || Number.isNaN(draft.smtp.port)}>{busy ? tc("shell.saving") : tc("shell.saveChanges")}</button> : null}
          </SettingsSaveBar>
        ) : null}
      </form>
      )}
      {/* The Git server's answers take effect at once, so it sits past the saved settings. */}
    </div>
  );

  function updateSMTP(change: Partial<AdministratorSettingsInput["smtp"]>) {
    if (smtpFieldError && (smtpFieldError.field in change || (smtpFieldError.field === "password" && "username" in change))) setSmtpFieldError(null);
    setDraft((current) => current ? { ...current, smtp: { ...current.smtp, ...change } } : current);
  }
  function updateGoogle(change: Partial<AdministratorSettingsInput["providers"]["google"]>) {
    setProviderFieldError(null);
    setDraft((current) => current ? { ...current, providers: { ...current.providers, google: { ...current.providers.google, ...change } } } : current);
  }
  function updateOIDC(change: Partial<EarlierOIDC>) {
    setProviderFieldError(null);
    if ("issuer" in change || "enabled" in change) setIssuerError("");
    setDraft((current) => current.providers.oidc
      ? { ...current, providers: { ...current.providers, oidc: { ...current.providers.oidc, ...change } } } : current);
  }
}

/** The sign-in provider field a refused save is about. */
const providerFieldOfCode: Record<string, ProviderField> = {
  [administratorErrorCodes.googleClientIdRequired]: "googleClientId",
  [administratorErrorCodes.googleSecretRequired]: "googleSecret",
  [administratorErrorCodes.oidcNameRequired]: "oidcName",
  [administratorErrorCodes.oidcClientIdRequired]: "oidcClientId",
  [administratorErrorCodes.oidcSecretRequired]: "oidcSecret",
  [administratorErrorCodes.oidcScopesInvalid]: "oidcScopes",
};

// A secret typed here is never repeated on the screen.
const SECRET_FIELD = /password|secret|apikey/iu;

/**
 * Field by field: what was changed here (mine, from base) over what the
 * server has now (theirs). Where both changed a field differently, theirs is
 * shown and what was typed here is given back to say.
 */
function mergeDraft<T>(base: T, mine: T, theirs: T): { merged: T; clashes: { shown: string[]; hidden: boolean } } {
  const clashes = { shown: [] as string[], hidden: false };
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  const plain = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);
  const merge = (at: string, b: unknown, m: unknown, th: unknown): unknown => {
    if (plain(b) && plain(m) && plain(th)) {
      const out: Record<string, unknown> = {};
      for (const key of new Set([...Object.keys(th), ...Object.keys(m)])) out[key] = merge(key, b[key], m[key], th[key]);
      return out;
    }
    if (same(m, b) || same(m, th)) return th;
    if (same(th, b)) return m;
    if (SECRET_FIELD.test(at)) clashes.hidden = true;
    else if (typeof m === "string" && m.trim()) clashes.shown.push(m.trim());
    else clashes.hidden = true;
    return th;
  };
  return { merged: merge("", base, mine, theirs) as T, clashes };
}

function cleanSettingsDraft(draft: AdministratorSettingsInput): AdministratorSettingsInput {
  const nullable = (value: string | null) => value?.trim() ? value : null;
  return {
    ...draft,
    smtp: { ...draft.smtp, password: nullable(draft.smtp.password) },
    providers: {
      google: { ...draft.providers.google, clientSecret: nullable(draft.providers.google.clientSecret) },
      ...(draft.providers.oidc ? { oidc: { ...draft.providers.oidc, clientSecret: nullable(draft.providers.oidc.clientSecret) } } : {}),
    },
  };
}

function messageFor(
  error: unknown,
  context: "administratorSettings.read" | "administratorSettings.save",
): string {
  // A save sent without the server's answer is said as the other settings
  // say it: not known whether saved, read again once the server answers.
  if (isUncertainWriteError(error)) return userErrorText(error, "");
  return productErrorMessage(error, context);
}
