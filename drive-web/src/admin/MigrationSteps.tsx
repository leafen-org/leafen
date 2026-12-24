// A data import from one source, a page of steps: the files exported there, the
// personal and team folders that come and to whom, who the people there are
// here, the import's settings, and its start. Leafen doesn't connect to the
// source: its files are carried, as ZIPs uploaded on each line or by the
// administrator's agent (MigrationPage).
import { useEffect, useState, type ReactNode } from "react";
import { pasteAsValues, typedValues } from "@leafen/shared-web/typedValues";
import type { ImportSource } from "../files/imports";
import { formatDays, formatSize } from "../format";
import { t, type MessageKey } from "../i18n";
import { go } from "../router";
import { adminApi } from "./adminApi";
import { downloadCsv } from "./csv";
import { PairTable, RefusedLines, sourceNames } from "./Migrations";
import { LinesRefused, migrationsApi, pairsOf, type MigrationSettings, type RefusedLine } from "./migrationsApi";
import { addressOf, Crumbs } from "./parts";
import { failed, type ScreenProps } from "./useAdmin";
import { listed } from "../i18n/joined";

/** Where each source's files are exported from. */
const exportedAt: Record<ImportSource, string> = {
  googleDrive: "https://takeout.google.com/settings/takeout/custom/drive", dropbox: "https://www.dropbox.com/home",
  oneDrive: "https://onedrive.live.com/", sharePoint: "https://www.office.com/",
};

/** How the settings start: every additional account found is mapped, keeping its address. */
export const firstSettings: MigrationSettings = { unmapped: "keep" };

export function MigrationSteps({ notify, source }: ScreenProps & { source: ImportSource }) {
  const name = sourceNames[source];
  const [lines, setLines] = useState("");
  const [people, setPeople] = useState("");
  const [settings, setSettings] = useState<MigrationSettings>(firstSettings);
  const [editing, setEditing] = useState(false);
  // Changes in the open form, not saved: the import starts with the settings saved, so not while they wait.
  const [dirty, setDirty] = useState(false);
  const [refused, setRefused] = useState<RefusedLine[]>([]);
  const [busy, setBusy] = useState(false);
  const pairs = pairsOf(lines);
  const start = () => {
    setBusy(true);
    setRefused([]);
    const named = Object.fromEntries(pairsOf(people).filter((pair) => pair.target).map((pair) => [pair.source, pair.target]));
    migrationsApi.make("", source, pairs, named, settings).then((one) => go(addressOf(`data/migration/${one.id}`), true), (error: unknown) => {
      if (error instanceof LinesRefused) setRefused(error.lines);
      else failed(notify)(error);
    }).finally(() => setBusy(false));
  };
  const step = (title: MessageKey, body: MessageKey, more?: ReactNode) => (
    <section className="ac-box ac-card ac-step">
      <h3>{t(title, { source: name })}</h3>
      <p>{t(body, { source: name })}</p>
      {more}
    </section>
  );
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.data") }, { name: t("admin.nav.importExport") }, { path: "data/migration", name: t("migration.title") },
        { name: t("migration.page.title", { source: name }) }]} />
      <div className="ac-page ac-steps">
        <header>
          <h2>{t("migration.page.title", { source: name })}</h2>
          <p className="muted">{t("migration.page.about", { source: name })}</p>
        </header>
        {step("migration.step1.title", "migration.step1.body",
          <a className="ac-link" href={exportedAt[source]} target="_blank" rel="noreferrer noopener">{t("migration.step1.open", { source: name })}</a>)}
        {step("migration.step2.title", "migration.step2.body", <>
          <ul className="ac-step-list">
            <li>{t("migration.step2.people", { source: name })}</li>
            <li>{t("migration.step2.teams", { source: name })}</li>
          </ul>
          <p className="muted">{t("migration.step2.note", { count: 5000 })}</p>
          <PairTable label={t("migration.map")} body={t("migration.mapBody")} value={lines} onChange={setLines}
            example={[["Source", "Target"], ["kim@old.example", "kim@company.example"], [t("migration.sampleFolder"), t("migration.sampleDrive")]]}
            sample={() => downloadCsv("data-import-folders", [["Source", "Target"], ["kim@old.example", "kim@company.example"], [t("migration.sampleFolder"), t("migration.sampleDrive")]])} />
          <RefusedLines lines={refused} />
        </>)}
        {step("migration.step3.title", "migration.step3.body",
          <PairTable label={t("migration.peopleTable")} body={t("migration.peopleBody")} value={people} onChange={setPeople}
            example={[["Source", "Target"], ["lee@old.example", "lee@company.example"]]}
            sample={() => downloadCsv("data-import-people", [["Source", "Target"], ["lee@old.example", "lee@company.example"]])} />)}
        <section className="ac-box ac-card ac-step">
          <h3>{t("migration.step4.title")}</h3>
          {editing
            ? <SettingsForm value={settings} onSave={(next) => (setSettings(next), setEditing(false), setDirty(false))} onDirty={setDirty} />
            : <>
              <SettingsSummary value={settings} />
              <button className="ac-link" onClick={() => setEditing(true)}>{t("migration.edit")}</button>
            </>}
        </section>
        <section className="ac-box ac-card ac-step ac-step-start">
          <div className="grow">
            <h3>{t("migration.status.title")}</h3>
            <p>{t("migration.status.body")}</p>
          </div>
          <button className="pill-button primary" disabled={busy || !pairs.length || dirty} title={pairs.length ? undefined : t("migration.startNeeds")}
            onClick={start}>{t("migration.start")}</button>
        </section>
      </div>
    </>
  );
}

const sizeOf = (bytes: number) => formatSize(bytes);

/** The settings as they show before they are edited. */
export function SettingsSummary({ value }: { value: MigrationSettings }) {
  const unmapped = !value.unmapped ? t("migration.unmapped.summaryOff")
    : value.unmapped === "domain" ? t("migration.unmapped.summaryDomain", { domain: value.domain ?? "" }) : t("migration.unmapped.summaryOn");
  return (
    <div className="ac-step-summary">
      <span className="muted small">{t("migration.unmapped")}</span>
      <span>{unmapped}</span>
      <span className="muted small">{t("migration.files.title")}</span>
      <span>{!value.since ? t("migration.summary.allDates")
        : t(value.sinceBy === "modified" ? "migration.summary.sinceModified" : "migration.summary.sinceCreated", { day: formatDays(value.since) })}</span>
      <span>{value.skip?.length ? t("migration.summary.skip", { types: listed(value.skip) }) : t("migration.summary.allTypes")}</span>
      <span>{value.largest ? t("migration.summary.largest", { size: sizeOf(value.largest) }) : t("migration.summary.allSizes")}</span>
    </div>
  );
}

const MB = 1024 * 1024;

/** The form's fields as they stand. */
type Draft = {
  mapped: boolean; way: "keep" | "domain"; domain: string; dated: boolean; sinceBy: "created" | "modified"; since: string;
  skipping: boolean; skip: string; limited: boolean; size: string; unit: "MB" | "GB";
};

/** The fields as the saved settings fill them; the domain, where none is saved, the organization's primary one. */
function draftOf(value: MigrationSettings, primary: string): Draft {
  const gigabytes = Boolean(value.largest && value.largest % (1024 * MB) === 0);
  return {
    mapped: Boolean(value.unmapped), way: value.unmapped === "domain" ? "domain" : "keep", domain: value.domain ?? primary,
    dated: Boolean(value.since), sinceBy: value.sinceBy === "modified" ? "modified" : "created", since: value.since ?? "",
    skipping: Boolean(value.skip?.length), skip: (value.skip ?? []).join(", "),
    limited: Boolean(value.largest), size: value.largest ? String(value.largest / (gigabytes ? 1024 * MB : MB)) : "10", unit: gigabytes ? "GB" : "MB",
  };
}

/** The settings a draft says. */
function settingsOf(draft: Draft): MigrationSettings {
  return {
    ...(draft.mapped ? { unmapped: draft.way, ...(draft.way === "domain" ? { domain: draft.domain.trim() } : {}) } : {}),
    ...(draft.dated && draft.since ? { since: draft.since, sinceBy: draft.sinceBy } : {}),
    ...(draft.skipping ? { skip: typedValues(draft.skip).map((each) => each.replace(/^\./u, "")).filter(Boolean) } : {}),
    ...(draft.limited && Number(draft.size) > 0 ? { largest: Math.round(Number(draft.size) * (draft.unit === "GB" ? 1024 * MB : MB)) } : {}),
  };
}

/**
 * The settings' form: who an address nobody named is here — at one of the organization's own domains, picked from those
 * its people are at —, and which files come. "Reset" puts back the saved settings and the form stays; `onDirty` hears
 * whether it holds changes not saved. In a dialog of its own, `onClose` is its way out.
 */
export function SettingsForm({ value, onSave, onDirty, onClose }: {
  value: MigrationSettings; onSave: (next: MigrationSettings) => void; onDirty?: (dirty: boolean) => void; onClose?: () => void;
}) {
  const [domains, setDomains] = useState<string[] | null>(null);
  const [draft, setDraft] = useState(() => draftOf(value, ""));
  const set = <K extends keyof Draft>(key: K, field: Draft[K]) => setDraft((before) => ({ ...before, [key]: field }));
  useEffect(() => {
    let current = true;
    void adminApi.domains().then((found) => {
      if (!current) return;
      setDomains(found);
      setDraft((before) => (before.domain ? before : { ...before, domain: found[0] ?? "" }));
    }, () => current && setDomains([]));
    return () => {
      current = false;
    };
  }, []);
  const next = settingsOf(draft);
  const changed = JSON.stringify(next) !== JSON.stringify(value);
  useEffect(() => onDirty?.(changed), [changed, onDirty]);
  // One saved by an agent at a domain the people aren't at now is still among the choices.
  const choices = [...new Set([...(domains ?? []), ...(value.domain ? [value.domain] : [])])];
  const { mapped, way, domain, dated, sinceBy, since, skipping, skip, limited, size, unit } = draft;
  return (
    <div className="ac-step-form">
      <h4>{t("migration.unmapped")}</h4>
      <label className="ac-choice"><input type="checkbox" checked={mapped} onChange={(event) => set("mapped", event.target.checked)} />{t("migration.unmapped.on")}</label>
      <div className="ac-choice-under">
        <label className="ac-choice"><input type="radio" name="unmapped" disabled={!mapped} checked={way === "keep"} onChange={() => set("way", "keep")} />
          <span>{t("migration.unmapped.keep")}<span className="ac-choice-body">{t("migration.unmapped.keepBody")}</span></span></label>
        <label className="ac-choice"><input type="radio" name="unmapped" disabled={!mapped} checked={way === "domain"} onChange={() => set("way", "domain")} />
          <span>{t("migration.unmapped.domain")}<span className="ac-choice-body">{t("migration.unmapped.domainBody")}</span></span></label>
        {/* Typed only where the organization's domains couldn't be read. */}
        {domains?.length === 0 && !choices.length
          ? <input className="ac-step-field" disabled={!mapped || way !== "domain"} value={domain} placeholder="company.example" aria-label={t("migration.domain")}
            onChange={(event) => set("domain", event.target.value)} />
          : <select className="ac-step-field" disabled={!mapped || way !== "domain"} value={domain} aria-label={t("migration.domain")}
            onChange={(event) => set("domain", event.target.value)}>
            {choices.map((name) => <option key={name} value={name}>{name}</option>)}
          </select>}
      </div>
      <h4>{t("migration.files.title")}</h4>
      <label className="ac-choice"><input type="checkbox" checked={dated} onChange={(event) => set("dated", event.target.checked)} />
        <span>{t("migration.since")}<span className="ac-choice-body">{t("migration.sinceBody")}<br />{t("migration.sinceNote")}</span></span></label>
      <div className="ac-choice-under ac-step-row">
        <select disabled={!dated} value={sinceBy} aria-label={t("migration.since")} onChange={(event) => set("sinceBy", event.target.value as "created" | "modified")}>
          <option value="created">{t("migration.sinceBy.created")}</option>
          <option value="modified">{t("migration.sinceBy.modified")}</option>
        </select>
        <input type="date" disabled={!dated} value={since} aria-label={t("migration.sinceDay")} onChange={(event) => set("since", event.target.value)} />
      </div>
      <label className="ac-choice"><input type="checkbox" checked={skipping} onChange={(event) => set("skipping", event.target.checked)} />
        <span>{t("migration.skip")}<span className="ac-choice-body">{t("migration.skipBody")}</span></span></label>
      <div className="ac-choice-under">
        <input className="ac-step-field wide" disabled={!skipping} value={skip} placeholder={t("migration.skipHint")} aria-label={t("migration.skip")}
          onChange={(event) => set("skip", event.target.value)} onPaste={pasteAsValues} />
        <span className="muted small">{t("migration.skipExample")}</span>
      </div>
      <label className="ac-choice"><input type="checkbox" checked={limited} onChange={(event) => set("limited", event.target.checked)} />
        <span>{t("migration.largest")}<span className="ac-choice-body">{t("migration.largestBody")}</span></span></label>
      <div className="ac-choice-under ac-step-row">
        <input type="number" min="1" disabled={!limited} value={size} aria-label={t("migration.largest")} onChange={(event) => set("size", event.target.value)} />
        <select disabled={!limited} value={unit} aria-label={t("migration.largest")} onChange={(event) => set("unit", event.target.value as "MB" | "GB")}>
          <option value="MB">MB</option>
          <option value="GB">GB</option>
        </select>
      </div>
      <span className="ac-step-buttons">
        <button className="pill-button primary" disabled={!changed || (mapped && way === "domain" && !domain.trim())} onClick={() => onSave(next)}>{t("migration.saveChanges")}</button>
        <button className="text-button" disabled={!changed} onClick={() => setDraft(draftOf(value, domains?.[0] ?? ""))}>{t("migration.reset")}</button>
        {onClose && <button className="text-button" onClick={onClose}>{t("dialog.close")}</button>}
      </span>
    </div>
  );
}
