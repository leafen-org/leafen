import { type FormEvent, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { appPlatformErrorCodes, type AppCatalogBrowse } from "@/appPlatformWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { displayDateTime } from "@/lib/displayDate";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { addAppCatalog, type AppCatalogKind, refreshAppCatalog, removeAppCatalog, uploadAppCatalog } from "./administratorAppsApi";
import { AppRowMenu } from "./AppRowMenu";
import styles from "./AdministratorApps.module.css";
import browseStyles from "./AppBrowsePanel.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * The catalogs the server trusts, for its administrator, from the app
 * market's "신뢰하는 목록 관리": each with where it is read from, its key,
 * how many apps it offers and when it was read, read again or removed from
 * its row; a catalog added by its address and its maker's key, or, for a
 * server without the internet, from a signed file. `browse` is the list as
 * last read; what a change answers replaces it (`onBrowse`), of the kind of
 * apps the market lists (`kind`), as the list was.
 */
export function AppCatalogs({ session, kind, browse, onBrowse }: {
  session: Session;
  kind?: AppCatalogKind;
  browse: AppCatalogBrowse;
  onBrowse(next: AppCatalogBrowse): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function run(action: () => Promise<AppCatalogBrowse | void>, fallback: string) {
    setBusy(true);
    setError("");
    try {
      const next = await action();
      if (next) onBrowse(next);
    } catch (failure) {
      setError(settingsErrorMessage(failure, t(fallback)));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className={browseStyles.panel} aria-busy={busy} data-app-catalogs>
      <AppCatalogsPanel session={session} kind={kind} browse={browse} busy={busy} run={run} />
      {error ? <div className={styles.error} role="alert">{error}</div> : null}
    </div>
  );
}

function AppCatalogsPanel({ session, kind, browse, busy, run }: {
  session: Session;
  kind?: AppCatalogKind;
  browse: AppCatalogBrowse;
  busy: boolean;
  run: (action: () => Promise<AppCatalogBrowse | void>, fallback: string) => Promise<void>;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const [address, setAddress] = useState({ name: "", url: "", publicKey: "" });
  const [bundle, setBundle] = useState<{ name: string; publicKey: string; file: File | null }>({ name: "", publicKey: "", file: null });
  // The file is chosen with a button that names it, as the app file's is.
  const bundleFileRef = useRef<HTMLInputElement>(null);
  // A form to add a catalog opens from its button, one at a time (the
  // settings rows' rule: a form to make something comes when asked for).
  const [opened, setOpened] = useState<"" | "address" | "bundle">("");
  // A catalog that couldn't be read or doesn't hold up says why under its
  // own form, beside its button, rather than at the window's foot.
  const [formError, setFormError] = useState<{ form: "address" | "bundle"; message: string } | null>(null);
  const catalogFailure = (failure: unknown) => {
    const code = failure instanceof LeafenApiError ? failure.code : "";
    if (code === appPlatformErrorCodes.catalogAddressRefused) return t("apps.catalogs.addressRefused");
    if (code === appPlatformErrorCodes.catalogUnreachable) return t("apps.catalogs.unreachable");
    if (code === appPlatformErrorCodes.catalogInvalid) return t("apps.catalogs.invalid");
    return "";
  };
  // A catalog added, read again or removed changes what /apps offers, under
  // the settings window: its lists read again.
  const change = (action: () => Promise<AppCatalogBrowse | void>, fallback: string) => run(async () => {
    const next = await action();
    if (next) announceAppsChanged();
    return next;
  }, fallback);
  const adding = (form: "address" | "bundle", action: () => Promise<AppCatalogBrowse>) => async () => {
    setFormError(null);
    try {
      return await action();
    } catch (failure) {
      const message = catalogFailure(failure);
      if (!message) throw failure;
      setFormError({ form, message });
    }
  };

  function add(event: FormEvent) {
    event.preventDefault();
    void change(adding("address", async () => {
      const next = await addAppCatalog(session, address, kind);
      setAddress({ name: "", url: "", publicKey: "" });
      setOpened("");
      return next;
    }), "apps.catalogs.addFailed");
  }

  function upload(event: FormEvent) {
    event.preventDefault();
    if (!bundle.file) return;
    const file = bundle.file;
    void change(adding("bundle", async () => {
      const next = await uploadAppCatalog(session, { name: bundle.name, publicKey: bundle.publicKey, bundle: file }, kind);
      setBundle({ name: "", publicKey: "", file: null });
      setOpened("");
      return next;
    }), "apps.catalogs.addFailed");
  }

  return (
    <>
      <p className={styles.note}>{t("apps.catalogs.body")}</p>
      {browse.catalogs.length ? browse.catalogs.map((catalog) => (
        <div key={catalog.id} className={`${styles.jobRow} ${styles.guestLink}`} data-app-catalog={catalog.id}>
          <span className={styles.secretName}>
            <strong><span {...ownWords()}>{catalog.name}</span> <span className={browseStyles.browseKind}>{t(`apps.catalogs.kind.${catalog.kind}`)}</span></strong>
            <span>{[t(`apps.catalogs.source.${catalog.source}`), catalog.url, t("apps.catalogs.key", { fingerprint: catalog.keyFingerprint }),
              t("apps.catalogs.apps", { count: catalog.appCount }),
              catalog.fetchedAt ? t("apps.catalogs.read", { date: displayDateTime(catalog.fetchedAt) }) : ""]
              .filter(Boolean).join(" · ")}</span>
            {catalog.lastError ? <span className={styles.runError}>{catalog.lastError}</span> : null}
          </span>
          <AppRowMenu label={t("apps.rowMenu", { name: catalog.name })} disabled={busy} items={[
            ...(catalog.source === "url" ? [{ key: "refresh", label: t("apps.catalogs.refresh"), data: "data-app-catalog-refresh",
              onSelect: () => void change(() => refreshAppCatalog(session, catalog.id, kind).catch((failure: unknown) => {
                // One that couldn't be read again says why on its row, and the market names it, as their lists read again.
                announceAppsChanged();
                throw failure;
              }), "apps.catalogs.refreshFailed") }] : []),
            // The official catalog stays, as the built-in apps do: the server puts it back.
            ...(catalog.kind === "official" ? [] : [{ key: "remove", label: t("apps.catalogs.remove"), data: "data-app-catalog-remove",
              onSelect: () => void change(() => removeAppCatalog(session, catalog.id, kind), "apps.changeFailed") }]),
          ]} />
        </div>
      )) : <p className={styles.note}>{t("apps.catalogs.none")}</p>}
      {opened ? null : (
        <div className={browseStyles.catalogAdd}>
          <button type="button" className={styles.secondary} disabled={busy} data-app-catalog-add-open
            onClick={() => { setFormError(null); setOpened("address"); }}>{t("apps.catalogs.addTitle")}</button>
          <button type="button" className={styles.secondary} disabled={busy} data-app-catalog-upload-open
            onClick={() => { setFormError(null); setOpened("bundle"); }}>{t("apps.catalogs.uploadTitle")}</button>
        </div>
      )}
      {opened === "address" ? <form className={browseStyles.browseForm} onSubmit={add} data-app-catalog-add>
        <h3 className={styles.permissionsTitle}>{t("apps.catalogs.addTitle")}</h3>
        <input value={address.name} placeholder={t("apps.catalogs.name")} aria-label={t("apps.catalogs.name")} required
          onChange={(event) => setAddress({ ...address, name: event.target.value })} />
        <input value={address.url} type="url" placeholder="https://…/catalog.json" aria-label={t("apps.catalogs.url")} required
          onChange={(event) => setAddress({ ...address, url: event.target.value })} />
        <input value={address.publicKey} placeholder={t("apps.catalogs.publicKey")} aria-label={t("apps.catalogs.publicKey")} required
          onChange={(event) => setAddress({ ...address, publicKey: event.target.value })} />
        <span className={browseStyles.catalogFormActions}>
          <button type="button" className={styles.secondary} disabled={busy} onClick={() => setOpened("")}>{t("common:actions.cancel")}</button>
          <button type="submit" className={styles.primary} disabled={busy}>{t("apps.catalogs.add")}</button>
        </span>
        {formError?.form === "address" ? <p className={styles.error} role="alert" data-app-catalog-add-error>{formError.message}</p> : null}
      </form> : null}
      {opened === "bundle" ? <form className={browseStyles.browseForm} onSubmit={upload} data-app-catalog-upload>
        <h3 className={styles.permissionsTitle}>{t("apps.catalogs.uploadTitle")}</h3>
        {/* A closed network reads its catalog again this way: the server keeps one catalog per key. */}
        <p className={styles.note} data-app-catalog-upload-replaces>{t("apps.catalogs.uploadReplaces")}</p>
        <input value={bundle.name} placeholder={t("apps.catalogs.name")} aria-label={t("apps.catalogs.bundleName")} required
          onChange={(event) => setBundle({ ...bundle, name: event.target.value })} />
        <input value={bundle.publicKey} placeholder={t("apps.catalogs.publicKey")} aria-label={t("apps.catalogs.bundleKey")} required
          onChange={(event) => setBundle({ ...bundle, publicKey: event.target.value })} />
        <input ref={bundleFileRef} type="file" accept=".zip,application/zip" hidden data-app-catalog-bundle-file
          onChange={(event) => setBundle({ ...bundle, file: event.target.files?.[0] ?? null })} />
        <button type="button" className={styles.secondary} disabled={busy} data-app-catalog-bundle-choose
          onClick={() => bundleFileRef.current?.click()}>{bundle.file ? bundle.file.name : t("apps.catalogs.bundleFile")}</button>
        <span className={browseStyles.catalogFormActions}>
          <button type="button" className={styles.secondary} disabled={busy} onClick={() => setOpened("")}>{t("common:actions.cancel")}</button>
          <button type="submit" className={styles.primary} disabled={busy || !bundle.file}>{t("apps.catalogs.upload")}</button>
        </span>
        {formError?.form === "bundle" ? <p className={styles.error} role="alert" data-app-catalog-upload-error>{formError.message}</p> : null}
      </form> : null}
    </>
  );
}
