import { Fragment, useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { displayDateTime, displayDateTimeRange } from "@/lib/displayDate";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { ReadFailed } from "../ReadFailed";
import { SettingSwitch } from "./AdministratorSettingRows";
import {
  endPlatformLogins, setPlatformLoginReturn, makePlatformHookSecret, readPlatformRelay, setPlatformAccount, setPlatformCredentials, setPlatformSecret,
  reaches, setPlatformCertificate, setPlatformSetting, startPlatformLogin,
  type PlatformApp, type PlatformConnections, type PlatformHook, type PlatformRelayCalls,
} from "./platformAppsApi";
import { PlatformAppAccount } from "./PlatformAppAccount";
import { PlatformAppAddresses } from "./PlatformAppAddresses";
import { PlatformAppCertificate } from "./PlatformAppCertificate";
import { PlatformAppDoors } from "./PlatformAppDoors";
import { PlatformAppHookAddresses } from "./PlatformAppHookAddresses";
import { PlatformAppEndpoints } from "./PlatformAppEndpoints";
import { PlatformAppLogins } from "./PlatformAppLogins";
import { outsideAddress, outsideHost } from "./outsideAddress";
import { overText } from "./PlatformAppAsks";
import { platformRefusalText } from "./platformRefusals";
import { appEventLabel } from "./appPermissionWords";
import { runFailure } from "./appRunWords";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";
import { AppHookRefused } from "./AppHookRefused";
import hookStyles from "./AppHookOrganizations.module.css";
import { joinSentences, listed } from "@/lib/sentenceGap";

/** The parts of an app (their doors) that take it outside, or answer from there. */
const wayOut = /^(?:network\.|credentials$|endpoints$)/u;

/**
 * An app on the app platform's outside addresses (docs/platform-apps.md
 * "leafen_relay"): where its worker reaches through Leafen, one reaching the
 * private network said as such; each secret those addresses carry, set or
 * empty and shown back only by its last four characters, as a page plugin's
 * are (AppSecretsDialog); and its calls outside, the latest first, kept 30
 * days. Leafen fills a secret into the app's requests; the app never sees it.
 * The changes in its places that run it are under its webhooks, each with
 * those it lost, as a webhook's failed calls; an app that only hears changes
 * reaches nothing outside, and its window shows them alone.
 */
export function PlatformAppNetworkDialog({ session, app, now, onClose, onChanged }: {
  session: Session;
  app: PlatformApp;
  /** The app as it stands since the window opened, its parts turned on in it. */
  now: PlatformApp;
  onClose(): void;
  onChanged(changed: Partial<PlatformApp>): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [network, setNetwork] = useState(app.network ?? []);
  const [settings, setSettings] = useState(app.settings ?? []);
  const [credentials, setCredentials] = useState(app.credentials);
  const [accounts, setAccounts] = useState(app.accounts ?? []);
  const [logins, setLogins] = useState(app.logins);
  const [hookAddresses, setHookAddresses] = useState(app.hookAddresses);
  // The address before let go of what was given for it: it is asked for again.
  const [dropped, setDropped] = useState<string[]>([]);
  const [values, setValues] = useState<Record<string, string>>({});
  const [addresses, setAddresses] = useState<Record<string, string>>(() => Object.fromEntries((app.settings ?? []).map((each) => [each.key, each.value])));
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const [record, setRecord] = useState<PlatformRelayCalls | null>(null);
  const [recordFailed, setRecordFailed] = useState("");
  const [turn, setTurn] = useState(0);
  const [reading, setReading] = useState(false);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: closeRef,
  });
  const outside = reaches(app);
  // The ways out that were off as the window opened come first: what is given below goes nowhere till they are on.
  const [shut] = useState(() => (app.doors ?? []).filter((door) => !door.open && wayOut.test(door.door)).map((door) => door.door));
  // An app passed on is given its secrets and accounts by whoever manages it (internal/platform/managers.go).
  const theirs = app.managers?.handed === true;
  useEffect(() => {
    if (!outside) return;
    const controller = new AbortController();
    setRecordFailed("");
    readPlatformRelay(session, app.id, undefined, controller.signal).then(setRecord, (failure: unknown) => {
      if (!controller.signal.aborted) setRecordFailed(platformRefusalText(failure, t, t("apps.platform.relayFailed")));
    });
    return () => controller.abort();
  }, [app.id, outside, session, t, turn]);

  // Each secret once, with the hosts whose addresses carry it.
  const secrets = new Map<string, { set: boolean; last4?: string; unread?: boolean; spare?: boolean; hosts: string[] }>();
  for (const relay of network) {
    for (const secret of relay.secrets ?? []) {
      const kept = secrets.get(secret.name) ?? { ...secret, hosts: [] };
      const host = relay.setting && relay.url.startsWith("{{") ? relay.setting : outsideHost(relay.url);
      if (!kept.hosts.includes(host)) kept.hosts.push(host);
      secrets.set(secret.name, kept);
    }
  }

  async function change(name: string, value: string) {
    setBusy(true);
    setFailed("");
    try {
      const after = await setPlatformSecret(session, app.id, name, value);
      setNetwork(after.network ?? []);
      if (after.logins) setLogins(after.logins);
      onChanged({ network: after.network ?? [], ...(after.logins ? { logins: after.logins } : {}) });
      setValues((current) => ({ ...current, [name]: "" }));
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.secretFailed")));
    } finally {
      setBusy(false);
    }
  }

  // An address the administrator sets, an account of the app's own, or whether people may give it theirs: what stands after it shows.
  async function setConnection(save: () => Promise<PlatformConnections>, line = "apps.platform.secretFailed", refused: (why: string) => void = setFailed) {
    setBusy(true);
    setFailed("");
    setDropped([]);
    try {
      const after = await save();
      setSettings(after.settings);
      setCredentials(after.credentials);
      // A server from before these answers neither: what is shown stands.
      if (after.accounts) setAccounts(after.accounts);
      if (after.network) setNetwork(after.network);
      if (after.logins) setLogins(after.logins);
      if (after.hookAddresses) setHookAddresses(after.hookAddresses);
      setDropped([...(after.dropped ? ["apps.platform.settingDropped"] : []), ...(after.certificateDropped ? ["apps.platform.certificate.dropped"] : [])]);
      setAddresses(Object.fromEntries(after.settings.map((each) => [each.key, each.value])));
      onChanged({
        settings: after.settings, credentials: after.credentials, ...(after.accounts ? { accounts: after.accounts } : {}),
        ...(after.network ? { network: after.network } : {}), ...(after.logins ? { logins: after.logins } : {}),
        ...(after.hookAddresses ? { hookAddresses: after.hookAddresses } : {}),
      });
      return true;
    } catch (failure) {
      refused(platformRefusalText(failure, t, t(line)));
      return false;
    } finally {
      setBusy(false);
    }
  }

  // The app's own login goes to the provider's page in this tab, and comes back to the app.
  async function connectApp(key: string) {
    setBusy(true);
    setFailed("");
    try {
      const { authorizeUrl } = await startPlatformLogin(session, app.slug, key);
      if (/^https:\/\//u.test(authorizeUrl)) window.location.assign(authorizeUrl);
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.loginFailed")));
      setBusy(false);
    }
  }

  // A webhook's secret, made anew: shown here this once, the old one refused from now on.
  const [made, setMade] = useState<{ key: string; secret: string; address: string } | null>(null);
  const [hooks, setHooks] = useState(app.hooks ?? []);
  async function makeHook(hook: PlatformHook) {
    if (hook.made && !(await confirmAction({ message: t("apps.hooks.remakeConfirm", { key: hook.key }), detail: t("apps.hooks.remakeConfirmDetail"),
      confirmLabel: t("apps.hooks.remake"), danger: true }))) return;
    setBusy(true);
    setFailed("");
    try {
      const { secret, address } = await makePlatformHookSecret(session, app.id, hook.key);
      setMade({ key: hook.key, secret, address });
      const next = hooks.map((each) => each.key === hook.key ? { ...each, made: true } : each);
      setHooks(next);
      onChanged({ hooks: next });
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.secretFailed")));
    } finally {
      setBusy(false);
    }
  }

  // The same for what says beside itself why it wasn't done: "" once it was.
  async function changed(save: () => Promise<PlatformConnections>, line: string) {
    let why = "";
    await setConnection(save, line, (said) => { why = said; });
    return why;
  }

  async function takeBack() {
    if (await confirmAction({ message: t("apps.credentials.revokeConfirm", { name: app.name }), detail: t("apps.credentials.revokeConfirmDetail"),
      confirmLabel: t("apps.credentials.revoke"), danger: true })) await setConnection(() => setPlatformCredentials(session, app.id, { takeBack: true }));
  }

  async function more(before: number) {
    setReading(true);
    setRecordFailed("");
    try {
      const next = await readPlatformRelay(session, app.id, before);
      setRecord((current) => current && { ...next, calls: [...current.calls, ...next.calls] });
    } catch (failure) {
      setRecordFailed(platformRefusalText(failure, t, t("apps.platform.relayFailed")));
    } finally {
      setReading(false);
    }
  }

  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-network>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t(outside ? "apps.platform.networkTitle" : "apps.jobs.title", { name: app.name })}</h2>
        {shut.length ? (
          <section className={own.shut} data-platform-app-shut>
            <h3 className={styles.permissionsTitle}>{t("apps.platform.doors")}</h3>
            <PlatformAppDoors session={session} app={now} only={shut} disabled={busy} onChanged={announceAppsChanged} />
          </section>
        ) : null}
        <ul className={styles.permissions}>
          {app.web ? <li data-platform-app-web>{t("apps.platform.reviewWeb")}</li> : null}
          {app.webHttp ? <li data-platform-app-web-http>{t("apps.platform.reviewWebHttp")}</li> : null}
          {app.outsidePages?.length ? (
            <li data-platform-app-outside-pages>
              {app.outsidePages[0] === "*" ? t("apps.platform.reviewOutsideAnywhere") : t("apps.platform.reviewOutsidePages", { names: listed(app.outsidePages.map(outsideAddress)) })}
            </li>
          ) : null}
          {network.map((relay) => (
            <li key={relay.url} data-platform-app-relay={relay.url}>
              <span {...ownWords()}>{relay.setting && relay.url.startsWith("{{") ? t("apps.platform.relayAtSetting", { name: relay.setting }) : outsideAddress(relay.url)}</span>
              {relay.privateNetwork ? ` · ${t("apps.platform.privateNetwork")}` : ""}
            </li>
          ))}
          {(app.sockets ?? []).map((socket) => (
            <li key={socket.url} data-platform-app-socket={socket.url}>
              <span {...ownWords()}>{socket.setting ? t("apps.platform.socketAtSetting", { name: socket.setting, kind: overText(socket.url.split(":")[0], t) }) : `${socket.url.split("://")[1]} · ${overText(socket.url.split(":")[0], t)}`}</span>
              {socket.privateNetwork ? ` · ${t("apps.platform.privateNetwork")}` : ""}
            </li>
          ))}
        </ul>
        {dropped.length ? <p className={styles.note} role="status" data-platform-app-dropped>{joinSentences(dropped.map((each) => t(each)))}</p> : null}
        {/* Sites' addresses, then sockets', each kind under its own line. */}
        {settings.filter((each) => each.type !== "addresses").sort((a, b) => Number(b.type === "url") - Number(a.type === "url")).map((setting, index, sorted) => {
          const value = addresses[setting.key] ?? "";
          return (
            <Fragment key={setting.key}>
            {index && (sorted[index - 1].type === "url") === (setting.type === "url") ? null
              : <p className={styles.note}>{t(setting.type === "url" ? "apps.platform.settingUrlNote" : "apps.settings.meta")}</p>}
            <form className={styles.secretRow} data-platform-app-setting={setting.key}
              onSubmit={(event) => { event.preventDefault(); void setConnection(() => setPlatformSetting(session, app.id, setting.key, value)); }}>
              <span className={styles.secretName}>
                <strong {...ownWords()}>{setting.name}</strong>
                <span>{setting.value ? t("apps.settings.set") : t(setting.idle ? "apps.platform.givenIdle" : "apps.settings.empty")}</span>
                {setting.help ? <span>{setting.help}</span> : null}
              </span>
              <input type="text" autoComplete="off" spellCheck={false} disabled={busy} value={value} aria-label={setting.name}
                placeholder={setting.type === "url" ? "https://git.example.com/" : t("apps.settings.placeholder", { port: setting.defaultPort })}
                onChange={(event) => setAddresses((current) => ({ ...current, [setting.key]: event.target.value }))} />
              <button type="submit" className={styles.primary} disabled={busy || !value.trim() || value.trim() === setting.value}>{t("apps.secrets.save")}</button>
              <button type="button" className={styles.secondary} disabled={busy || !setting.value}
                aria-hidden={!setting.value || undefined} tabIndex={setting.value ? undefined : -1} style={setting.value ? undefined : { visibility: "hidden" }}
                onClick={() => void setConnection(() => setPlatformSetting(session, app.id, setting.key, ""))}>{t("apps.secrets.clear")}</button>
            </form>
            {setting.certified ? (
              <PlatformAppCertificate setting={setting} busy={busy}
                onSave={(certificate) => changed(() => setPlatformCertificate(session, app.id, setting.key, certificate), "apps.platform.certificate.failed")} />
            ) : null}
            </Fragment>
          );
        })}
        {theirs && (accounts.length || secrets.size) ? <p className={styles.note} data-platform-app-secrets-theirs>{t("apps.platform.managers.secretsTheirs")}</p> : null}
        {accounts.length && !theirs ? <p className={styles.note}>{t("apps.platform.accountNote")}</p> : null}
        {(theirs ? [] : accounts).map((account) => (
          <PlatformAppAccount key={account.key} account={account} busy={busy}
            onSave={(values) => setConnection(() => setPlatformAccount(session, app.id, account.key, values))} />
        ))}
        {credentials ? (
          <div data-platform-app-credentials>
            <h3 className={styles.permissionsTitle}>{t("apps.credentials.title")}</h3>
            <SettingSwitch title={t("apps.credentials.enabled")} description={joinSentences([t("apps.credentials.meta"), listed(credentials.names)])} on={credentials.enabled}
              disabled={busy} onChange={(enabled) => void setConnection(() => setPlatformCredentials(session, app.id, { enabled }))}
              control={{ "data-platform-app-credentials-enabled": "" }} />
            {credentials.given ? (
              <p className={styles.note}>
                {t("apps.credentials.people", { count: credentials.given })}{" "}
                <button type="button" className={styles.secondary} disabled={busy} onClick={() => void takeBack()}>{t("apps.credentials.revoke")}</button>
              </p>
            ) : null}
          </div>
        ) : null}
        {app.logins ? (
          <PlatformAppLogins slug={app.slug} logins={logins ?? app.logins} busy={busy} onConnect={(key) => void connectApp(key)}
            onAgain={(key) => void setConnection(() => endPlatformLogins(session, app.id, key))}
            onReturn={(key, added) => void setConnection(() => setPlatformLoginReturn(session, app.id, key, added))} />
        ) : null}
        {secrets.size && !theirs ? <p className={styles.note}>{t("apps.secrets.meta")}</p> : null}
        {(theirs ? [] : [...secrets]).map(([name, secret]) => (
          <form key={name} className={styles.secretRow} data-platform-app-secret={name}
            onSubmit={(event) => { event.preventDefault(); if (values[name]) void change(name, values[name]); }}>
            <span className={styles.secretName}>
              <strong {...ownWords()}>{name}</strong>
              <span>{[secret.set ? t("apps.secrets.set", { last4: secret.last4 ?? "" }) : t(secret.spare ? "apps.platform.secretSpare" : "apps.secrets.empty"),
                t("apps.secrets.usedBy", { hosts: listed(secret.hosts) })].join(" · ")}</span>
              {secret.unread ? <span className={styles.unreadable}>{t("apps.secrets.needsEntry")}</span> : null}
            </span>
            <input type="password" autoComplete="off" spellCheck={false} disabled={busy} value={values[name] ?? ""}
              aria-label={t("apps.secrets.value", { name })} placeholder={t("apps.secrets.placeholder")}
              onChange={(event) => setValues((current) => ({ ...current, [name]: event.target.value }))} />
            <button type="submit" className={styles.primary} disabled={busy || !values[name]} data-platform-app-secret-save>{t("apps.secrets.save")}</button>
            {/* Kept in place when empty, so every row's field lines up. */}
            <button type="button" className={styles.secondary} disabled={busy || !secret.set} data-platform-app-secret-clear
              aria-hidden={!secret.set || undefined} tabIndex={secret.set ? undefined : -1}
              style={secret.set ? undefined : { visibility: "hidden" }}
              onClick={() => void change(name, "")}>{t("apps.secrets.clear")}</button>
          </form>
        ))}
        <PlatformAppEndpoints session={session} app={app} busy={busy} onBusy={setBusy} onFailed={setFailed} onChanged={onChanged} />
        {hooks.length ? <h3 className={styles.permissionsTitle}>{t("apps.hooks.title")}</h3> : null}
        {hooks.map((hook) => (
          <div key={hook.key} className={styles.hookRow} data-platform-app-hook={hook.key}>
            <span className={styles.secretName}>
              <strong {...ownWords()}>{hook.name || hook.key}</strong>
              <span>{[t(hook.verify === "token" ? "apps.hooks.verifyToken" : "apps.hooks.verifyHmac"),
                hook.made ? t("apps.platform.hookMade") : t("apps.hooks.empty"),
                ...(hook.waiting ? [t(app.paused ? "apps.hooks.waitingStopped" : "apps.hooks.waiting", { count: hook.waiting })] : []),
                ...(hook.last ? [t("apps.hooks.last", { date: displayDateTime(hook.last) })] : []),
              ].join(" · ")}</span>
              {hook.failed ? <span className={hookStyles.failed} data-platform-app-hook-failed>{t("apps.hooks.failed", { count: hook.failed, reason: runFailure(hook.lastError ?? "", t) })}</span> : null}
              <AppHookRefused count={hook.refused} last={hook.refusedLast} why={hook.refusedWhy} />
              <code className={styles.callback}>{hook.address}</code>
            </span>
            <button type="button" className={hook.made ? styles.secondary : styles.primary} disabled={busy} data-platform-app-hook-make
              onClick={() => void makeHook(hook)}>{t(hook.made ? "apps.hooks.remake" : "apps.hooks.make")}</button>
            {made?.key === hook.key ? (
              <div className={styles.hookOnce} data-platform-app-hook-once>
                <span>{t("apps.hooks.once")}</span>
                <label>{t("apps.hooks.secret")}<input readOnly value={made.secret} onFocus={(event) => event.currentTarget.select()} /></label>
                <label>{t("apps.hooks.address")}<input readOnly value={made.address} onFocus={(event) => event.currentTarget.select()} /></label>
              </div>
            ) : null}
          </div>
        ))}
        {app.events?.length ? <h3 className={styles.permissionsTitle}>{t("apps.jobs.events")}</h3> : null}
        {app.events?.map((event) => (
          <div key={event.key} className={styles.jobRow} data-platform-app-event={event.key}>
            <span className={styles.secretName}>
              <strong>{event.types.map((type) => appEventLabel(type, t)).join(" · ")}</strong>
              <span {...ownWords()}>{[event.key, event.table].filter(Boolean).join(" · ")}</span>
              {event.failed ? <span className={hookStyles.failed} data-platform-app-event-failed>{t("apps.hooks.failed", { count: event.failed, reason: runFailure(event.lastError ?? "", t) })}</span> : null}
            </span>
          </div>
        ))}
        {/* As long as they get, over nothing the administrator turns on or gives. */}
        {settings.filter((each) => each.type === "addresses").map((setting) => (
          <PlatformAppAddresses key={setting.key} session={session} appId={app.id} setting={setting} busy={busy} onChange={changed} />
        ))}
        {hookAddresses ? <PlatformAppHookAddresses session={session} appId={app.id} hooks={hookAddresses} busy={busy} onChange={changed} /> : null}
        {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
        {outside ? <h3 className={styles.permissionsTitle}>{t("apps.platform.relayTitle")}</h3> : null}
        {recordFailed && !record ? <ReadFailed message={recordFailed} onRetry={() => setTurn((value) => value + 1)} />
          : record && !record.calls.length ? <p className={styles.note}>{t("apps.platform.relayNone")}</p>
            : record ? (
              <div className={own.callsScroll}>
                <table className={own.calls} data-platform-app-relay-calls>
                  <thead>
                    <tr><th>{t("apps.platform.callAt")}</th><th>{t("apps.platform.callBy")}</th><th>{t("apps.platform.callWhat")}</th><th>{t("apps.platform.callAnswer")}</th></tr>
                  </thead>
                  <tbody>
                    {record.calls.map((call) => (
                      <tr key={call.id}>
                        <td>
                          {call.lastAt ? displayDateTimeRange(call.at, call.lastAt) : displayDateTime(call.at)}
                          {call.times && call.times > 1 ? <span className={own.callTimes}>{t("apps.platform.callTimes", { count: call.times })}</span> : null}
                        </td>
                        <td {...ownWords()}>{call.userName || "—"}</td>
                        <td {...ownWords()}>{`${call.method} ${call.host}${call.path}`}</td>
                        <td>{call.outcome === "ok" && call.status ? String(call.status) : t(`apps.platform.relayOutcome.${call.outcome}`, { defaultValue: call.outcome })}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {recordFailed ? <p className={styles.error} role="alert">{recordFailed}</p> : null}
                {record.next ? (
                  <button type="button" className={`${styles.secondary} ${styles.listMore}`} disabled={reading}
                    onClick={() => void more(record.next ?? 0)}>{t("apps.more")}</button>
                ) : <p className={styles.note}>{t("apps.platform.relayKept", { count: record.keepsDays })}</p>}
              </div>
            ) : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} disabled={busy} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
