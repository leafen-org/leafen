"use client";

import { PersonAvatar } from "@/components/people/PersonAvatar";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import {
  IMPORTED_PEOPLE_PART,
  admitImportedPeopleResult,
  importedPeopleFailureMessage,
  importedPeopleSelectedMappings,
  importedPeopleSuggestedSelection,
  importedPersonLabel,
  type ImportedPeopleMappingBounds,
  type ImportedPeopleMappingService,
  type ImportedPeopleMember,
  type ImportedPeopleResult,
  type ImportedPersonEntry,
} from "@/lib/importedPeopleMappingView";
import type { LeftPersonPages, PeopleRuleOpening, PeopleRuleWaits } from "@/lib/peopleRuleWaits";
import { countText } from "@/lib/i18n";
import { pageHref } from "@/lib/navigation";

import chromeStyles from "./WorkspaceSettingsChrome.module.css";
import memberStyles from "./WorkspaceSettingsMembers.module.css";
import responsiveStyles from "./WorkspaceSettingsResponsive.module.css";
import waitStyles from "./ImportedPeopleWaits.module.css";
import { AppSelect } from "@/components/AppSelect";
import { ImportedPeopleWaits, PeopleRuleOpeningWords } from "@/components/ImportedPeopleWaits";
import { LeftPeoplePages } from "@/components/LeftPeoplePages";
import { LinePieces } from "@/components/LinePieces";
import { joinSentences, noted } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";

// A first look answered sooner than this shows nothing until it has answered.
const LOOKING_SHOWN_AFTER_MS = 400;

// The people come a window of pages at a time; the list reads windows on
// until it has everyone, or as many as it holds, and shows them together
// (2026-11-06: a large import's first windows named no one, and the list
// showed only "더 불러오기", which then replaced the window above its people).
// A window lists each person once; one a later window names again is the
// same line, their counts added up, and a name or an address the line lacks
// is the later one's (2026-11-13: a first mention without a name left the
// line showing the person's ID).
function mergeImportedPeople(into: Map<string, ImportedPersonEntry>, people: readonly ImportedPersonEntry[]) {
  const given = (value: string | null) => (value?.trim() ? value : null);
  for (const person of people) {
    const known = into.get(person.sourceId);
    into.set(person.sourceId, known ? {
      ...known,
      displayName: given(known.displayName) ?? person.displayName,
      email: given(known.email) ?? person.email,
      propertyValueCount: known.propertyValueCount + person.propertyValueCount,
      mentionCount: known.mentionCount + person.mentionCount,
      suggestedUserId: known.suggestedUserId ?? person.suggestedUserId,
      suggestedDisplayName: known.suggestedDisplayName ?? person.suggestedDisplayName,
      placePageId: known.placePageId || person.placePageId,
      placeTitle: known.placePageId ? known.placeTitle : person.placeTitle,
    } : person);
  }
}

/**
 * The imported people the workspace's pages name, a window at a time, each
 * mapped to one of the workspace's members — the owner and members the
 * setting lists, apps and guests left out. Over them stands what waits for
 * the owner before naming someone opens pages (ImportedPeopleWaits), and a
 * person about to be mapped says what that opens, in the same words. Beside
 * it stand what waits over rules put back on moved databases, and those who
 * left with pages open to them (LeftPeoplePages), which the same read brings.
 */
export function ImportedPeopleMapping({
  bounds,
  members,
  ownPagesOnly = false,
  onMembersWanted,
  service,
  workspaceId,
}: {
  bounds: ImportedPeopleMappingBounds;
  members: readonly ImportedPeopleMember[];
  /** Asks for every member, for the choices, once there is someone to map. */
  onMembersWanted?: () => void;
  /** A member maps only in the pages they may change, and is told so. */
  ownPagesOnly?: boolean;
  service: ImportedPeopleMappingService;
  workspaceId: string;
}) {
  const { t } = useTranslation(["importedPeopleMapping", "databaseView", "common"]);
  const [result, setResult] = useState<ImportedPeopleResult | null>(null);
  const [selection, setSelection] = useState<Record<string, string>>({});
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [busy, setBusy] = useState<"scan" | "apply" | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [lookingShown, setLookingShown] = useState(false);
  const [waits, setWaits] = useState<PeopleRuleOpening[]>([]);
  // The section stays to say what a choice did, the last of them too.
  const [choseWait, setChoseWait] = useState(false);
  const [left, setLeft] = useState<LeftPersonPages[]>([]);
  const [openings, setOpenings] = useState<PeopleRuleOpening[]>([]);
  const actionGeneration = useRef(0);
  const someoneToMap = Boolean(result?.people.length);
  useEffect(() => {
    if (someoneToMap) onMembersWanted?.();
  }, [onMembersWanted, someoneToMap]);

  useEffect(() => {
    actionGeneration.current += 1;
    setResult(null);
    setSelection({});
    setNextCursor("");
    setHasMore(false);
    setBusy(null);
    setNotice(null);
    setError(null);
    setLookingShown(false);
    setWaits([]);
    setChoseWait(false);
    setLeft([]);
    let current = true;
    if (!ownPagesOnly) void service.listWaits(workspaceId).then((next) => { if (current) takeWaits(next); }, () => undefined);
    // The section is for people a workspace imported: it looks first, and
    // shows only when there is someone to map. A look that takes a moment
    // shows it is looking, and the section goes again if it finds no one
    // (2026-11-13: on a NAS-class server nothing showed for 25–38 s).
    const looking = window.setTimeout(() => setLookingShown(true), LOOKING_SHOWN_AFTER_MS);
    void scan();
    return () => {
      current = false;
      actionGeneration.current += 1;
      window.clearTimeout(looking);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- scan reads the same service and workspace.
  }, [ownPagesOnly, service, workspaceId]);

  // What the choices would open, read as they are made; unread, the mapping still says what it did.
  const chosen = JSON.stringify(Object.entries(selection).filter(([, userId]) => userId).sort());
  useEffect(() => {
    setOpenings([]);
    const mappings = Object.fromEntries(JSON.parse(chosen) as [string, string][]);
    if (!Object.keys(mappings).length) return undefined;
    let current = true;
    void service.openingsOf(workspaceId, mappings).then((next) => { if (current) setOpenings(next); }, () => undefined);
    return () => { current = false; };
  }, [chosen, service, workspaceId]);

  async function readWindow(cursor: string, generation: number, from: readonly ImportedPersonEntry[] = []) {
    const people = new Map(from.map((person) => [person.sourceId, person]));
    let next = await service.listPeople(workspaceId, cursor);
    mergeImportedPeople(people, next.people);
    while (next.hasMore && actionGeneration.current === generation) {
      const after = await service.listPeople(workspaceId, next.nextCursor);
      const merged = new Map(people);
      mergeImportedPeople(merged, after.people);
      // A window that would overfill the list is read again by "더 불러오기".
      if (merged.size > bounds.maxPeople) break;
      people.clear();
      merged.forEach((person, id) => people.set(id, person));
      next = after;
    }
    return { ...next, people: [...people.values()] };
  }

  async function scan(cursor = "") {
    const generation = ++actionGeneration.current;
    setBusy("scan");
    setError(null);
    setNotice(null);
    try {
      // "더 불러오기" adds to the list while it holds more.
      const shown = cursor && result && result.people.length < bounds.maxPeople ? result.people : [];
      const next = await readWindow(cursor, generation, shown);
      if (actionGeneration.current !== generation) return;
      setResult(admitImportedPeopleResult(next, bounds));
      setSelection((current) => ({ ...(shown.length ? current : {}), ...importedPeopleSuggestedSelection(next, bounds) }));
      setNextCursor(next.nextCursor);
      setHasMore(next.hasMore);
    } catch (caught) {
      if (actionGeneration.current !== generation) return;
      setError(importedPeopleFailureMessage(
        caught,
        "scan",
      ));
    } finally {
      if (actionGeneration.current === generation) setBusy(null);
    }
  }

  async function apply() {
    const mappings = importedPeopleSelectedMappings(selection, bounds);
    if (!Object.keys(mappings).length) return;
    const generation = ++actionGeneration.current;
    setBusy("apply");
    setError(null);
    setNotice(null);
    try {
      const summary = await service.applyMappings(workspaceId, mappings);
      if (actionGeneration.current !== generation) return;
      const peopleText = t("importedPeopleMapping:appliedPeople", { count: summary.mappedPeople });
      // Someone no page names has what they made and said mapped, and no page changed.
      const applied = summary.changedPages + summary.changedBlocks === 0 ? t("importedPeopleMapping:appliedRecords", { peopleText }) : t("importedPeopleMapping:applied", {
        people: countText(summary.mappedPeople),
        pages: countText(summary.changedPages),
        blocks: countText(summary.changedBlocks),
        peopleText,
        pagesText: t("importedPeopleMapping:appliedPages", { count: summary.changedPages }),
        blocksText: t("importedPeopleMapping:appliedBlocks", { count: summary.changedBlocks }),
      });
      // Pages the admin can't open — another member's private ones — keep their imported people.
      setNotice(summary.skippedPages > 0
        ? joinSentences([applied, t("importedPeopleMapping:skipped", { pages: countText(summary.skippedPages) })])
        : applied);
      // The people just linked leave the list as it says so; the rest is
      // read again behind (2026-11-06: the notice said done while the button
      // kept "연결하는 중…" and the person stayed listed for seconds).
      setResult((current) => current && {
        ...current,
        people: current.people.filter((person) => !(person.sourceId in mappings)),
      });
      setSelection({});
      setBusy(null);
      // Matched by hand, someone may have nothing left to wait for.
      if (waits.length) void service.listWaits(workspaceId).then(takeWaits, () => undefined);
    } catch (caught) {
      if (actionGeneration.current !== generation) return;
      setError(importedPeopleFailureMessage(
        caught,
        "apply",
      ));
      setBusy(null);
      return;
    }
    try {
      const next = await readWindow("", generation);
      if (actionGeneration.current !== generation) return;
      setResult(admitImportedPeopleResult(next, bounds));
      setSelection({});
      setNextCursor(next.nextCursor);
      setHasMore(next.hasMore);
    } catch (caught) {
      if (actionGeneration.current !== generation) return;
      setError(importedPeopleFailureMessage(
        caught,
        "refresh",
      ));
    } finally {
      if (actionGeneration.current === generation) setBusy(null);
    }
  }

  function takeWaits(next: PeopleRuleWaits) {
    setWaits(next.waits);
    setLeft(next.left);
  }

  const people = result?.people ?? [];
  const selectable = Object.values(selection).some(Boolean);

  // The first look, still going: the section says so, with nothing to press yet.
  const lookingFirst = lookingShown && !result && !error && busy === "scan";
  const listed = people.length > 0 || hasMore;
  const putBack = waits.filter((wait) => wait.putBack), named = waits.filter((wait) => !wait.putBack);
  const waitsShown = named.length > 0 || choseWait;
  const importedShown = lookingFirst || error || notice || waitsShown || (result && listed);
  // It stays mounted by the same key, to say what a choice did.
  const rulesPutBack = ownPagesOnly ? null : <ImportedPeopleWaits key="put-back" putBack onChange={takeWaits}
    part={importedShown ? undefined : IMPORTED_PEOPLE_PART} service={service} waits={putBack} workspaceId={workspaceId} />;
  const leftPages = ownPagesOnly ? null : <LeftPeoplePages key="left" left={left} onChange={takeWaits}
    part={importedShown || putBack.length ? undefined : IMPORTED_PEOPLE_PART} service={service} workspaceId={workspaceId} />;
  if (!importedShown) return <>{rulesPutBack}{leftPages}</>;
  // The finished Notion import and its report open the settings here
  // (IMPORTED_PEOPLE_PART), where people kept by their Notion name are mapped.
  return <>
    <div className={responsiveStyles.subsection} data-testid="imported-people-mapping" data-settings-part={IMPORTED_PEOPLE_PART}
      aria-busy={lookingFirst || undefined}>
      <div className={chromeStyles.sectionHeader}>
        <div>
          <div className={responsiveStyles.subsectionTitle}>{t("importedPeopleMapping:title")}</div>
          {waitsShown && !listed ? null
            : <div className={chromeStyles.organizationMeta}>{t(ownPagesOnly ? "importedPeopleMapping:bodyMember" : "importedPeopleMapping:body")}</div>}
        </div>
        {lookingFirst || (waitsShown && !listed) ? null : <div className={chromeStyles.sectionActions}>
          <button
            type="button"
            className={chromeStyles.secondaryButton}
            disabled={busy !== null}
            onClick={() => void scan()}
          >
            {busy === "scan"
              ? t("importedPeopleMapping:scanning")
              : result
                ? t("importedPeopleMapping:rescan")
                : t("importedPeopleMapping:scan")}
          </button>
        </div>}
      </div>
      {lookingFirst ? (
        <div className={chromeStyles.notice} data-tone="neutral" role="status">
          {t("importedPeopleMapping:looking")}
        </div>
      ) : null}
      <ImportedPeopleWaits onChange={(next) => { takeWaits(next); setChoseWait(true); }} service={service} waits={named} workspaceId={workspaceId} />
      {error ? <div className={chromeStyles.notice}>{error}</div> : null}
      {notice ? (
        <div className={chromeStyles.notice} data-tone="neutral">
          {notice}
        </div>
      ) : null}
      {result && !listed && !waitsShown ? (
        <div className={chromeStyles.notice} data-tone="neutral">
          {t("importedPeopleMapping:empty")}
        </div>
      ) : null}
      {people.length > 0 ? (
        <div className={memberStyles.memberList} aria-busy={busy !== null}>
          {people.map((person) => {
            const label = importedPersonLabel(person);
            const used = person.propertyValueCount + person.mentionCount === 0 ? t("importedPeopleMapping:usageRecords") : t("importedPeopleMapping:usage", {
              values: countText(person.propertyValueCount),
              mentions: countText(person.mentionCount),
              valuesText: t("importedPeopleMapping:usageValues", { count: person.propertyValueCount }),
              mentionsText: t("importedPeopleMapping:usageMentions", { count: person.mentionCount }),
            });
            // A code alone doesn't say who they are: one page that names them does.
            const place = person.placePageId ? (
              <a href={pageHref(person.placePageId)} data-imported-person-place>
                {t("importedPeopleMapping:place", { title: person.placeTitle || t("common:labels.untitled") })}
              </a>
            ) : null;
            return (
              <div key={person.sourceId} className={memberStyles.memberRow}>
                <PersonAvatar className={memberStyles.memberAvatar} name={label} size={34} />
                <span className={memberStyles.memberText}>
                  <strong {...ownWords()}>{label}</strong>
                  <span>
                    <LinePieces pieces={[person.email, used, place]} />
                  </span>
                  {openings.filter((opening) => opening.sourceId === person.sourceId).map((opening) => (
                    <span key={opening.dataSourceId} className={waitStyles.words} data-imported-person-opens><PeopleRuleOpeningWords opening={opening} /></span>
                  ))}
                </span>
                <span className={memberStyles.memberControls}>
                  <AppSelect
                    className={memberStyles.memberSelect}
                    aria-label={t("importedPeopleMapping:mapAria", { label })}
                    value={selection[person.sourceId] ?? ""}
                    disabled={busy !== null}
                    onChange={(event) =>
                      setSelection((current) => ({
                        ...current,
                        [person.sourceId]: event.target.value,
                      }))
                    }
                  >
                    <option value="">{t("importedPeopleMapping:keepPlaceholder")}</option>
                    {members.map((member) => (
                      <option key={member.userId} value={member.userId}>
                        {person.suggestedUserId === member.userId
                          ? noted(member.displayName || member.email || member.userId, t("importedPeopleMapping:suggested"))
                          : member.displayName || member.email || member.userId}
                      </option>
                    ))}
                  </AppSelect>
                </span>
              </div>
            );
          })}
        </div>
      ) : null}
      {result && hasMore ? (
        <div className={chromeStyles.sectionActions}>
          <button
            type="button"
            className={chromeStyles.secondaryButton}
            disabled={busy !== null}
            onClick={() => void scan(nextCursor)}
          >
            {busy === "scan"
              ? t("importedPeopleMapping:scanning")
              : t("databaseView:loadMore")}
          </button>
        </div>
      ) : null}
      {people.length > 0 ? (
        <div className={chromeStyles.sectionActions}>
          <button
            type="button"
            className={chromeStyles.primaryButton}
            disabled={busy !== null || !selectable}
            onClick={() => void apply()}
          >
            {busy === "apply"
              ? t("importedPeopleMapping:applying")
              : t("importedPeopleMapping:apply")}
          </button>
        </div>
      ) : null}
    </div>
    {rulesPutBack}
    {leftPages}
  </>;
}
