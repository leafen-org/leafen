import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { LinePieces } from "@/components/LinePieces";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import pick from "@/components/settings/WorkspaceGroupDetail.module.css";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import local from "@/components/settings/SettingsRows.module.css";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import type { CompanyGroupCandidate, CompanyGroupCandidates } from "@/enterpriseSAMLWire.generated";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { shownInSight } from "@/lib/shownInSight";
import { ownWords } from "@/lib/textDirection";

/** Finds the people a list can hold by the words typed. */
export type FindPeople = (words: string, signal: AbortSignal) => Promise<CompanyGroupCandidates>;

/**
 * Finding whom to put on a company group by name or email: those found under
 * the field, each with their email — or that they have none — and whether
 * they are a guest of the server, one on the list already saying so and not
 * to be picked again.
 */
export function CompanyGroupPeopleFinder({ find, onList, busy, onPick }: {
  find: FindPeople;
  onList: (person: CompanyGroupCandidate) => boolean;
  busy: boolean;
  onPick: (person: CompanyGroupCandidate) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { t: console } = useTranslation("serverConsole");
  const fieldRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const words = query.trim();
  const [found, setFound] = useState<{ words: string; answer: CompanyGroupCandidates } | null>(null);
  // A find that failed is said with a way to find again, never as nobody found.
  const [failed, setFailed] = useState("");
  const [again, setAgain] = useState(0);
  useEffect(() => {
    setFailed("");
    if (!words) {
      setFound(null);
      return undefined;
    }
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      find(words, controller.signal).then((answer) => setFound({ words, answer }), () => { if (!controller.signal.aborted) setFailed(words); });
    }, 150);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [find, words, again]);
  // Those found for the words before stay until the words just typed are answered.
  const people = words && failed !== words ? found?.answer.people ?? [] : [];
  const take = (person: CompanyGroupCandidate) => {
    onPick(person);
    setQuery("");
    // The next one is found where this one was: the row pressed goes with the list.
    fieldRef.current?.focus({ preventScroll: true });
  };
  return (
    <>
      <label className={local.dialogField}>
        {t("serverSSO.findField")}
        <input ref={fieldRef} type="search" value={query} autoComplete="off" disabled={busy} placeholder={console("apps.people.search")} data-company-group-find
          onChange={(event) => setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (!fieldEnter(event)) return;
            // Enter picks the first found, and never saves the list the field stands over.
            event.preventDefault();
            const first = found?.words === words ? people.find((person) => !onList(person)) : undefined;
            if (first) take(first);
          }} />
      </label>
      {failed && failed === words ? (
        <ListNotice role="alert" onRetry={() => setAgain((count) => count + 1)} data-company-group-find-failed>{t("groupAddFindFailed")}</ListNotice>
      ) : null}
      {people.length ? (
        <ul ref={shownInSight} className={pick.choices} aria-label={t("serverSSO.findField")} data-company-group-found>
          {people.map((person) => {
            const there = onList(person);
            const about = [person.email || t("serverSSO.noEmail"), person.guest ? t("roleGuest") : "", there ? t("serverSSO.onList") : ""];
            return (
              <li key={person.userId}>
                <button type="button" disabled={busy || there} data-company-group-candidate={person.userId} data-on-list={there || undefined} onClick={() => take(person)}>
                  <PersonAvatar userId={person.userId} name={person.name} size={20} />
                  <span {...ownWords()}>{person.name || person.email}</span>
                  <span className={pick.choiceEmail}><LinePieces pieces={about} /></span>
                </button>
              </li>
            );
          })}
        </ul>
      ) : words && found?.words === words && failed !== words ? <p className={dialogs.dialogNote} role="status">{console("apps.people.none")}</p> : null}
      {people.length && found?.answer.hasMore ? <p className={dialogs.dialogNote}>{t("serverSSO.findMore", { count: people.length })}</p> : null}
    </>
  );
}
