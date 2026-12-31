import { useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { createRoot } from "react-dom/client";
import { useTranslation } from "react-i18next";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import type { PlatformPerson } from "./platformAskedApi";
import { findManagedChoices, passPlatformManaged, setPlatformManagers, soleManaged, takePlatformManagers, type PlatformManaged } from "./platformManagersApi";
import { PlatformManagersPicker } from "./PlatformAppHandDialog";
import { chosenText } from "./PlatformAppWho";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppManagers.module.css";

type Next = "pass" | "back" | "none";

/**
 * Asks who manages the apps that no one but a person manages, before their
 * account is turned off or deleted: an administrator's press on someone else's
 * (`person`), or the person's own. It names the apps; the next to manage them
 * is chosen, or the server's administrators do again, or no one yet, which
 * says what comes of it. Answers whether to go on; at once where there are
 * none.
 */
export async function askNextManagers(session: Session, person?: { id: string; name: string }): Promise<boolean> {
  const apps = await soleManaged(session, person?.id);
  if (!apps.length) return true;
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  return new Promise((resolve) => {
    const answer = (goOn: boolean | null) => {
      root.unmount();
      host.remove();
      resolve(goOn ?? false);
    };
    root.render(<NextManagers session={session} apps={apps} person={person} onAnswer={answer} />);
  });
}

function NextManagers({ session, apps, person, onAnswer }: {
  session: Session;
  apps: readonly PlatformManaged[];
  person?: { id: string; name: string };
  onAnswer(goOn: boolean | null): void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId(), group = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const firstRef = useRef<HTMLInputElement>(null);
  const [next, setNext] = useState<Next>("pass");
  const [chosen, setChosen] = useState<PlatformPerson[]>([]);
  const [choosing, setChoosing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // What was passed on stays so if a later one fails: pressed again, only the rest is.
  const [left, setLeft] = useState(apps);
  const first = apps[0]!.id, named = listed(left.map((app) => app.name));
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onAnswer(false); }, initialFocus: firstRef,
  });
  async function go() {
    if (next === "pass" && !chosen.length) {
      setError(t("apps.platform.managers.nextNone"));
      return;
    }
    setBusy(true);
    setError("");
    let rest = left;
    try {
      for (const app of next === "none" ? [] : left) {
        if (person && next === "pass") await setPlatformManagers(session, app.id, chosen.map((each) => each.userId));
        else if (person) await takePlatformManagers(session, app.id);
        else await passPlatformManaged(session, app.id, next === "pass" ? chosen[0]!.userId : "");
        rest = rest.filter((each) => each !== app);
      }
      onAnswer(true);
    } catch (failure) {
      setLeft(rest);
      setError(platformRefusalText(failure, t, t("apps.platform.managers.failed")));
      setBusy(false);
    }
  }
  const option = (value: Next, label: string, hint?: string, press?: () => void) => (
    <label className={own.next} data-next-managers-choice={value}>
      <input ref={value === "pass" ? firstRef : undefined} type="radio" name={group} checked={next === value} disabled={busy} onChange={() => { setNext(value); setError(""); }}
        // As in an install's review, a press of the pointer's opens the window they are chosen in; the keys that move among the choices don't.
        onClick={(event) => { if (press && event.detail > 0) press(); }} />
      <span>{label}{hint ? <span className={own.when}>{hint}</span> : null}</span>
    </label>
  );
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-next-managers>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={() => onAnswer(false)} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t(person ? "apps.platform.managers.nextTitle" : "apps.platform.managers.nextTitleOwn", { name: person?.name ?? "" })}</h2>
        <p className={styles.note} {...ownWords()} data-next-managers-apps>{named}</p>
        <fieldset className={own.choices}>
          <legend className={own.legend}>{t("apps.platform.managers.nextAsk")}</legend>
          {option("pass", t("apps.platform.managers.nextPass"), undefined, () => setChoosing(true))}
          {next === "pass" ? (
            <div className={own.pick}>
              {chosen.length ? <span data-next-managers-chosen>{chosenText(chosen, [], t)}{" "}</span> : null}
              <button type="button" className={styles.inlineLink} disabled={busy} data-next-managers-pick onClick={() => setChoosing(true)}>
                {t(chosen.length ? "apps.platform.whoChange" : "apps.platform.managers.nextPick")}</button>
            </div>
          ) : null}
          {option("back", t(person ? "apps.platform.managers.nextBack" : "apps.platform.managers.nextBackOwn"), t("apps.platform.managers.nextBackHint"))}
          {option("none", t("apps.platform.managers.nextLater"), t("apps.platform.managers.nextLaterHint"))}
        </fieldset>
        {error ? <div className={styles.error} role="alert">{error}</div> : null}
        <div className={styles.dialogActions}>
          <button type="button" className={styles.cancel} disabled={busy} onClick={() => onAnswer(false)}>{t("common:actions.cancel")}</button>
          <button type="button" className={styles.primary} disabled={busy} data-next-managers-go onClick={() => void go()}>{t("apps.platform.managers.nextGo")}</button>
        </div>
      </section>
      {choosing ? (
        <PlatformManagersPicker session={session} name={named} title={t("apps.platform.managers.handTitle", { name: named })} lead={t("apps.platform.managers.nextPickLead")}
          people={chosen} except={person?.id ?? session.user.id} single={!person} find={person ? undefined : (of, find) => findManagedChoices(of, first, find)}
          onClose={() => setChoosing(false)} onSave={(people) => { setChosen(people); setError(""); setChoosing(false); }} />
      ) : null}
    </div>,
    document.body,
  );
}
