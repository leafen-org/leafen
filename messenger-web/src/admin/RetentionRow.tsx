// Slack's "데이터 보존" line: for public channels, private channels and
// direct messages each, messages never deleted (keeping what they said
// before they were changed or deleted, or not), or deleted after so many
// days or years, and who may set a conversation's own. A shorter keeping
// asks first.
import type { Words } from "../words";
import { Choices, SettingRow } from "./SettingRow";

export type Keeping = { days: number; edits: boolean };
export type Retention = Partial<Record<Kind, Keeping>>;
type Kind = "public" | "private" | "dms";
export type Override = "none" | "member" | "admin";
type Shown = Record<Kind, Keeping> & { override: Override };
const OVERRIDES: [Override, "setOverrideNone" | "setOverrideMember" | "setOverrideAdmin"][] = [
  ["none", "setOverrideNone"],
  ["member", "setOverrideMember"],
  ["admin", "setOverrideAdmin"],
];
const KINDS: [Kind, "setRetentionPublic" | "setRetentionPrivate" | "setRetentionDms"][] = [
  ["public", "setRetentionPublic"],
  ["private", "setRetentionPrivate"],
  ["dms", "setRetentionDms"],
];

export function RetentionRow(o: {
  t: Words;
  // The kinds' keeping now, and the rules' keep_messages a kind without its
  // own follows; null while read.
  retention: Retention | null;
  keepMessages: number | null;
  override: Override;
  save: (retention: Retention, override: Override) => Promise<boolean>;
  askFirst: (help: string) => Promise<boolean>;
}) {
  const { t } = o;
  const now: Shown | null = o.retention && o.keepMessages !== null
    ? { ...(Object.fromEntries(KINDS.map(([kind]) => [kind, o.retention?.[kind] ?? { days: o.keepMessages ?? 0, edits: false }])) as Record<Kind, Keeping>), override: o.override }
    : null;
  const save = async (next: Shown) => {
    const shorter = now && KINDS.some(([kind]) => next[kind].days > 0 && (now[kind].days === 0 || next[kind].days < now[kind].days));
    if (shorter && !(await o.askFirst(t("setRetentionAsk")))) return false;
    const { override, ...kinds } = next;
    return o.save(kinds, override);
  };
  return (
    <SettingRow t={t} title={t("setRetention")} help={t("setRetentionHelp")} value={now} save={save}>
      {(given, put) => (
        <>
          {KINDS.map(([kind, word]) => {
            const one = given[kind];
            const choice = one.days > 0 ? "custom" : one.edits ? "edits" : "plain";
            const years = one.days > 0 && one.days % 365 === 0;
            return (
              <div key={kind} className="m-setting-retention">
                <h4>{t(word)}</h4>
                <select aria-label={t(word)} value={choice}
                  onChange={(event) => put({ ...given, [kind]: event.target.value === "custom" ? { days: one.days || 365, edits: false } : { days: 0, edits: event.target.value === "edits" } })}>
                  <option value="edits">{t("setRetentionEdits")}</option>
                  <option value="plain">{t("setRetentionPlain")}</option>
                  <option value="custom">{t("setRetentionCustom")}</option>
                </select>
                {choice === "custom" && (
                  <label className="m-setting-line">
                    <span>{t("setRetentionAfter")}</span>
                    <input type="number" min={1} max={years ? 100 : 36500} value={years ? one.days / 365 : one.days} aria-label={t("setRetentionAfter")}
                      onChange={(event) => put({ ...given, [kind]: { days: Math.max(1, Number(event.target.value) || 1) * (years ? 365 : 1), edits: false } })} />
                    <select aria-label={t("setRetentionUnit")} value={years ? "years" : "days"}
                      onChange={(event) => put({ ...given, [kind]: { days: event.target.value === "years" ? Math.max(1, Math.round(one.days / 365)) * 365 : one.days, edits: false } })}>
                      <option value="days">{t("setRetentionDays")}</option>
                      <option value="years">{t("setRetentionYears")}</option>
                    </select>
                  </label>
                )}
              </div>
            );
          })}
          <h4>{t("setOverride")}</h4>
          <Choices name="retention-override" value={given.override} set={(override) => put({ ...given, override })}
            choices={OVERRIDES.map(([value, word]) => [value, t(word)])} />
        </>
      )}
    </SettingRow>
  );
}

/** Slack's "파일 내역" and "캔버스 및 리스트 내역" lines: all kept, kept so
 * many days only, all kept with the deleted ones, or so many days with the
 * deleted ones; a shorter keeping asks first. */
export function HistoryRow(o: {
  t: Words;
  kind: "files" | "canvases";
  value: { days: number; deleted: boolean } | null;
  save: (value: { days: number; deleted: boolean }) => Promise<boolean>;
  askFirst: (help: string) => Promise<boolean>;
}) {
  const { t } = o;
  const words = o.kind === "files"
    ? (["setFilesTitle", "setFilesHelp", "setFilesWarn", "setFilesKeep", "setFilesAll", "setFilesDays", "setFilesAllDeleted", "setFilesDaysDeleted"] as const)
    : (["setCanvasesTitle", "setCanvasesHelp", "setCanvasesWarn", "setCanvasesKeep", "setCanvasesAll", "setCanvasesDays", "setCanvasesAllDeleted", "setCanvasesDaysDeleted"] as const);
  const save = async (next: { days: number; deleted: boolean }) => {
    const now = o.value;
    if (now && next.days > 0 && (now.days === 0 || next.days < now.days) && !(await o.askFirst(t("setRetentionAsk")))) return false;
    return o.save(next);
  };
  return (
    <SettingRow t={t} title={t(words[0])} help={t(words[1])} value={o.value} save={save}>
      {(given, put) => {
        const choice = `${given.days > 0 ? "days" : "all"}${given.deleted ? "-deleted" : ""}`;
        return (
          <>
            <p className="m-setting-warn" role="note">{t(words[2])}</p>
            <h4>{t(words[3])}</h4>
            <select aria-label={t(words[3])} value={choice}
              onChange={(event) => put({ days: event.target.value.startsWith("days") ? given.days || 30 : 0, deleted: event.target.value.endsWith("deleted") })}>
              <option value="all">{t(words[4])}</option>
              <option value="days">{t(words[5])}</option>
              <option value="all-deleted">{t(words[6])}</option>
              <option value="days-deleted">{t(words[7])}</option>
            </select>
            {given.days > 0 && (
              <label className="m-setting-line">
                <span>{t("setHistoryPeriod")}</span>
                <input type="number" min={1} max={36500} value={given.days} aria-label={t("setHistoryPeriod")}
                  onChange={(event) => put({ ...given, days: Math.max(1, Number(event.target.value) || 1) })} />
                <span>{t("setRetentionDays")}</span>
              </label>
            )}
          </>
        );
      }}
    </SettingRow>
  );
}
