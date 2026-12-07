import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type { AccountLanguagePreference } from "@/authWire.generated";
import { LANGUAGE_OPTIONS } from "@/i18n/languages";
import {
  i18next, isSelectableLanguagePreference, loadLanguageWords, resolvedLanguageForPreference, signedOutLanguage, switchLanguage,
} from "@/i18n";
import { keepFirstRunLanguage } from "@/lib/firstRunLanguage";
import { coverDocumentChrome } from "@/lib/documentChrome";
import { isRightToLeftLanguage } from "@/lib/textDirection";
import { AppSelect } from "@/components/AppSelect";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import styles from "../AuthGate.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { pageMarkSource } from "@/lib/pageMark";
import { sayAuthLine, type AuthText } from "@/lib/authLine";

/**
 * The language step: "언어", what it is for, the languages with the one
 * recommended (this device's) first and chosen to start, "시스템 설정", and
 * "계속". It is the first screen of the app's first install and of a
 * server's first setup, before any account, and the step an account without
 * a language meets after signing in, unless one was chosen ahead
 * (AuthenticatedAccountGates). It reads in the language chosen on it — the
 * one it starts with too, from its first frame — at once, as soon as its
 * words are here — its red line too, held as what to say (lib/authLine.ts)
 * and said in that language as it is drawn.
 */
export function LanguageStep({ value, recommended, busy, error, onChange, onSubmit, testId }: {
  value: AccountLanguagePreference;
  /** Shown first: the device's language, or the one chosen before the account. */
  recommended: string;
  busy: boolean;
  error: AuthText;
  onChange(next: AccountLanguagePreference): void;
  onSubmit(): void;
  testId: string;
}) {
  const { t } = useTranslation(["authGate", "workspaceSettingsDialog"]);
  // It reads in the language it starts with chosen, as after a choice, not
  // only in the page's: a page started in another account's language this
  // browser kept (an earlier server's at the same address) drew it in that
  // language with this device's chosen (2026-12-07, a device code's sign-in).
  // Their words not here, they come before it draws; not coming, it takes
  // the page's language, so what it reads in and what it shows chosen agree.
  const [firstLanguage] = useState(() => resolvedLanguageForPreference(value));
  const [stepLanguage, setStepLanguage] = useState(() => (stepWordsHere(firstLanguage) ? firstLanguage : ""));
  const [drawn, setDrawn] = useState(stepLanguage !== "");
  useEffect(() => {
    if (drawn) return undefined;
    let live = true;
    void loadLanguageWords(firstLanguage).then(() => {
      if (live) setStepLanguage(firstLanguage);
    }, () => {
      const pageLanguage = i18next.resolvedLanguage ?? "";
      if (live && isSelectableLanguagePreference(pageLanguage)) onChange(pageLanguage as AccountLanguagePreference);
    }).finally(() => { if (live) setDrawn(true); });
    return () => { live = false; };
  // Once, as it opens: a choice on it loads its own words (choose).
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const stepT: TFunction = useMemo(() => (stepLanguage ? i18next.getFixedT(stepLanguage) : t), [stepLanguage, t]);
  // The step names the window and its tab after its title, as the first
  // run's other steps do (coverDocumentChrome), once it is drawn.
  const languageName = stepT("workspaceSettingsDialog:languageField");
  useLayoutEffect(() => (drawn ? coverDocumentChrome(languageName) : undefined), [drawn, languageName]);
  const options = useMemo(() => {
    const first = LANGUAGE_OPTIONS.find((option) => option.value === recommended);
    const rest = LANGUAGE_OPTIONS.filter((option) => option.value !== recommended);
    return first ? [first, ...rest] : rest;
  }, [recommended]);

  function choose(next: AccountLanguagePreference) {
    onChange(next);
    const resolved = resolvedLanguageForPreference(next);
    void loadLanguageWords(resolved).then(() => setStepLanguage(resolved));
  }

  if (!drawn) return <ProductLoadingScreen source="auth" />;
  return (
    // Its frame reads the way the language being chosen does, as its words
    // already do (2026-11-09: Arabic words sat in a left-to-right frame).
    <main className={styles.screen} data-testid={testId} lang={stepLanguage || undefined}
      dir={stepLanguage ? (isRightToLeftLanguage(stepLanguage) ? "rtl" : "ltr") : undefined}>
      <section className={styles.panel} aria-busy={busy}>
        <LeafenBrand />
        {/* The step takes the focus itself, so no control shows a focus ring it didn't earn; Enter goes on,
            spent here: the next screen's field or button, focused as it opens, doesn't take it too. */}
        <form ref={focusOnce} tabIndex={-1} className={`${styles.form} ${styles.quietFocus}`}
          onSubmit={(event) => { event.preventDefault(); onSubmit(); }}
          onKeyDown={(event) => {
            if (!fieldEnter(event) || event.target !== event.currentTarget) return;
            event.preventDefault();
            event.currentTarget.requestSubmit();
          }}>
          <div className={styles.notice}>
            <strong>{stepT("workspaceSettingsDialog:languageField")}</strong>
            <p>{stepT("workspaceSettingsDialog:languageDescription")}</p>
          </div>
          <AppSelect aria-label={stepT("workspaceSettingsDialog:languageField")} className={styles.choice} data-account-language value={value}
            onChange={(event) => choose(event.currentTarget.value as AccountLanguagePreference)} disabled={busy}>
            {options.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
            <option value="system">{stepT("workspaceSettingsDialog:languageSystem")}</option>
          </AppSelect>
          <button className={styles.primary} type="submit" disabled={busy}>{stepT("authGate:continue")}</button>
          {error ? <p className={styles.error} role="alert" aria-live="assertive">{sayAuthLine(error, stepT)}</p> : null}
        </form>
      </section>
    </main>
  );
}

/**
 * The first screen of the app's first install and of a server's first setup,
 * before any account: "계속" moves the
 * page to the language and keeps it for the screens before the account,
 * which takes it (lib/firstRunLanguage.ts). `onChosen` hears the language the
 * page read in before and the one it reads in now.
 */
export function FirstRunLanguageStep({ onChosen, onPick }: {
  onChosen(before: string, after: string): void;
  /** Hears each language picked in it before "계속". */
  onPick?(preference: AccountLanguagePreference): void;
}) {
  const [recommended] = useState(signedOutLanguage);
  const [value, setValue] = useState(() => recommended as AccountLanguagePreference);
  const [busy, setBusy] = useState(false);
  async function submit() {
    setBusy(true);
    const before = i18next.language;
    const after = resolvedLanguageForPreference(value);
    keepFirstRunLanguage(value);
    // Its words not here, the page goes on in the language it has.
    await switchLanguage(after).catch(() => undefined);
    onChosen(before, after);
  }
  return (
    <LanguageStep value={value} recommended={recommended} busy={busy} error="" testId="first-run-language"
      onChange={(next) => { setValue(next); onPick?.(next); }} onSubmit={() => void submit()} />
  );
}

// Whether the step's words in a language are here: a page started in another
// complete language holds no more of English than its empty namespaces
// (i18n/index.ts), so a word of each namespace it reads is looked for.
function stepWordsHere(language: string): boolean {
  return i18next.getResource(language, "workspaceSettingsDialog", "languageField") !== undefined
    && i18next.getResource(language, "authGate", "continue") !== undefined;
}

/** Outside the component so it runs as the form appears, not on every render, which would take the focus back. */
function focusOnce(form: HTMLFormElement | null) {
  form?.focus();
}

/** The full-window steps' head: the mark and "Leafen". */
export function LeafenBrand() {
  return (
    <div className={styles.brand}>
      <img className={styles.mark} src={pageMarkSource()} alt="" aria-hidden="true" />
      <div><h1>Leafen</h1></div>
    </div>
  );
}
