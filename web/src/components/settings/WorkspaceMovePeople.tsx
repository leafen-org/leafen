import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { countText } from "@/lib/i18n";
import { joinSentences, labelled, listed, together } from "@/lib/sentenceGap";
import { AppSelect } from "@/components/AppSelect";
import { LinePieces } from "@/components/LinePieces";
import { StartQuestion } from "@/components/startScreen/StartQuestion";
import type { WorkspaceMoveAccount, WorkspaceMoveCheck, WorkspaceMoveKeptPages, WorkspaceMovePerson, WorkspaceMovePublic } from "@/workspaceMoveApi";
import { WorkspaceMoveWaits } from "./WorkspaceMoveWaits";
import { styles } from "./workspaceSettingsOverviewStyles";
import move from "./WorkspaceMoveSetting.module.css";

/** Each person here, by their ID, with the account there they are matched with. */
export type WorkspaceMovePairs = Record<string, string>;

/** The accounts a code's first check offers the people here. */
export function offeredPairs(check: WorkspaceMoveCheck): WorkspaceMovePairs {
  return Object.fromEntries(check.people.filter((person) => person.suggestion).map((person) => [person.id, person.suggestion as string]));
}

/**
 * The pairs after the new server was asked again, once someone has joined
 * there: what the person chose stays, the accounts that weren't offered
 * before are, and one that is gone there lets its person go.
 */
export function pairsAskedAgain(before: WorkspaceMoveCheck, now: WorkspaceMoveCheck, chosen: WorkspaceMovePairs): WorkspaceMovePairs {
  const accounts = new Set(now.accounts.map(({ id }) => id));
  const offeredBefore = offeredPairs(before);
  return Object.fromEntries(now.people.map((person) => {
    const kept = chosen[person.id] ?? "";
    if (kept && accounts.has(kept)) return [person.id, kept];
    return [person.id, person.suggestion && person.suggestion !== offeredBefore[person.id] ? person.suggestion : ""];
  }));
}

/** What the workspace's owner does before a move, in the order it is done in. */
export function WorkspaceMoveSteps({ release }: { release?: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <ol className={move.steps} data-workspace-move-steps>
      <li>{release ? t("move.steps.version", { release }) : t("move.steps.versionUnsaid")}</li>
      <li>{t("move.steps.create")}</li>
      <li>{t("move.steps.invite")}</li>
      <li>{t("move.steps.code")}</li>
    </ol>
  );
}

/** The people here, each with the account there they are matched with, and what goes with them. */
export function WorkspaceMovePeople({ check, pairs, disabled, onPair }: {
  check: WorkspaceMoveCheck;
  pairs: WorkspaceMovePairs;
  disabled: boolean;
  onPair(person: string, account: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const goes = check.stays?.filter((person) => pairs[person.id]) ?? [];
  return (
    <div className={styles.securityInstruction} data-workspace-move-pairs>
      <span>{t("move.pairsHelp", { address: check.to })}</span>
      {check.people.map((person) => {
        const label = personLabel(t, person);
        return (
          <label key={person.id} className={move.pair} data-workspace-move-person={person.id}>
            <span><LinePieces pieces={personPieces(t, person)} /></span>
            <MovePairSelect label={label} accounts={check.accounts} value={pairs[person.id] ?? ""} disabled={disabled}
              onChange={(account) => onPair(person.id, account)} />
          </label>
        );
      })}
      {check.waits?.length ? <>
        <span>{t("move.waitsFirst")}</span>
        <WorkspaceMoveWaits waits={check.waits} />
      </> : null}
      <span>{t("move.stays")}</span>
      {goes.length ? <span data-workspace-move-goes>{goesText(t, goes)}</span> : null}
      <span>{t("move.notCarried")}</span>
      {check.public ? <span data-workspace-move-public>{movePublicText(t, "goes", check.public)}</span> : null}
      <span data-workspace-move-inbox-stays>{t("move.inboxStays")}</span>
      <WorkspaceMoveUnmatched check={check} pairs={pairs} help />
    </div>
  );
}

// The people not matched are named up to this many, those whose private pages are at stake first.
const UNMATCHED_SHOWN = 5;

/**
 * The people not matched with an account there and what each leaves behind,
 * said right over the button that starts the move and again as it asks: it
 * stood as one grey line among others, and the pages were missed after the
 * move. `help` adds what to do about it.
 */
export function WorkspaceMoveUnmatched({ check, pairs, help = false }: { check: WorkspaceMoveCheck; pairs: WorkspaceMovePairs; help?: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const unmatched = check.people.filter((person) => !pairs[person.id]);
  if (!unmatched.length) return null;
  const pagesOf = (person: WorkspaceMovePerson) => person.self ? check.ownPages ?? 0 : check.stays?.find(({ id }) => id === person.id)?.pages ?? 0;
  const ordered = [...unmatched].sort((left, right) => Number(pagesOf(right) > 0) - Number(pagesOf(left) > 0));
  const more = ordered.length - UNMATCHED_SHOWN;
  return (
    <div className={move.unmatched} data-workspace-move-unmatched={unmatched.length}>
      <div className={move.unmatchedTitle}>{t("move.unmatched.title", { count: unmatched.length })}</div>
      <ul>
        {ordered.slice(0, UNMATCHED_SHOWN).map((person) => {
          const pages = pagesOf(person);
          const name = personLabel(t, person);
          return (
            <li key={person.id} data-workspace-move-stays={person.id}>
              {pages ? labelled(name, t(person.self ? "move.unmatched.ownPages" : "move.unmatched.pages", { count: pages, pages: countText(pages) })) : name}
            </li>
          );
        })}
        {more > 0 ? <li>{t("move.unmatched.more", { count: more, people: countText(more) })}</li> : null}
      </ul>
      {help ? <div>{t("move.unmatched.help")}</div> : null}
    </div>
  );
}

/** Asked once before the workspace stops taking changes here, naming who isn't matched. */
export function WorkspaceMoveConfirm({ workspace, check, pairs, busy, error, onStart, onClose }: {
  workspace: string;
  check: WorkspaceMoveCheck;
  pairs: WorkspaceMovePairs;
  busy: boolean;
  error: string;
  onStart(): void;
  onClose(): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (
    <StartQuestion title={t("move.confirm.title")} action={t("move.confirm.start")} busy={busy} error={error} onConfirm={onStart} onClose={onClose}
      data={{ "data-workspace-move-confirm": "" }}>
      <p>{t("move.confirm.words", { workspace, address: check.to })}</p>
      {check.public ? <p data-workspace-move-public>{movePublicText(t, "goes", check.public)}</p> : null}
      <WorkspaceMoveUnmatched check={check} pairs={pairs} />
    </StartQuestion>
  );
}

/**
 * What a workspace has open to the web and how much of it, which arrives
 * closed: before it moves, or once it has, of what isn't open there yet.
 */
export function movePublicText(t: TFunction, said: "goes" | "went", { links, sites, forms }: WorkspaceMovePublic) {
  const what = listed([
    links ? t("move.public.links", { count: links, links: countText(links) }) : "",
    sites ? t("move.public.sites", { count: sites, sites: countText(sites) }) : "",
    forms ? t("move.public.forms", { count: forms, forms: countText(forms) }) : "",
  ].filter(Boolean));
  return joinSentences([t(`move.public.${said}`, { what }), forms ? t(`move.public.${said}Forms`) : ""]);
}

/**
 * Whose private pages the owner doesn't open go with them to their accounts
 * there, and how many each, as the check read them (no titles).
 */
function goesText(t: TFunction, owners: WorkspaceMoveKeptPages[]) {
  const pages = owners.reduce((sum, person) => sum + person.pages, 0);
  const people = together(owners.map((person) => t("move.staysPerson", { name: person.name || person.email, count: countText(person.pages) })));
  return t("move.goPages", { count: pages, pages: countText(pages), people });
}

/** The most accounts a person's list draws at once; more are found by searching. */
const PAIR_LIST_LIMIT = 100;

/**
 * A person's account there, chosen from a list searched by name or email: a
 * server's accounts may be thousands, and each person's list draws only its
 * choice and the first matches (2026-11-08: a 5,051-account organization drew
 * every account in every person's list).
 */
function MovePairSelect({ label, accounts, value, disabled, onChange }: {
  label: string;
  accounts: WorkspaceMoveAccount[];
  value: string;
  disabled: boolean;
  onChange: (account: string) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [query, setQuery] = useState("");
  const shown = useMemo(() => {
    const words = query.trim().toLocaleLowerCase();
    const matches = words ? accounts.filter((account) => accountLabel(account).toLocaleLowerCase().includes(words)) : accounts;
    const first = matches.slice(0, PAIR_LIST_LIMIT);
    const chosen = value && !first.some((account) => account.id === value) ? accounts.find((account) => account.id === value) : undefined;
    return { list: chosen ? [chosen, ...first] : first, more: matches.length > PAIR_LIST_LIMIT };
  }, [accounts, query, value]);
  const search = t("move.searchAccounts");
  return (
    <AppSelect look="setting" aria-label={label} value={value} disabled={disabled}
      search={{ ariaLabel: search, placeholder: search, match: () => true, onQueryChange: setQuery }}
      onChange={(event) => onChange(event.target.value)}>
      <option value="">{t("move.notPaired")}</option>
      {shown.list.map((account) => <option key={account.id} value={account.id} data-pieces={accountPieces(account)}>{accountLabel(account)}</option>)}
      {shown.more ? <option value="more" disabled data-wraps>{t("move.moreAccounts")}</option> : null}
    </AppSelect>
  );
}

/** An account by name and address, whichever it has. */
function accountPieces({ name, email }: { name?: string; email?: string }) {
  return [name, email !== name ? email : ""].filter((piece): piece is string => Boolean(piece));
}
const accountLabel = (account: { name?: string; email?: string }) => accountPieces(account).join(" · ");

/** A person here as an account is named, whoever moves the workspace marked as themselves. */
function personPieces(t: TFunction, { name, email, self }: WorkspaceMovePerson) {
  if (!self) return accountPieces({ name, email });
  return name ? accountPieces({ name: t("move.you", { name }), email: email !== name ? email : "" }) : [t("move.you", { name: email })];
}
const personLabel = (t: TFunction, person: WorkspaceMovePerson) => personPieces(t, person).join(" · ");
