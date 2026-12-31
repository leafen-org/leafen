import { Suspense, useCallback, useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { personLabel, personName } from "@/lib/peopleDirectory";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import type { Thing } from "../../../../shared-web/src/takeLinkAsks";
import styles from "./TakeLinkPart.module.css";

const TakeLink = lazyScreen(() => import("../../../../shared-web/src/takeLink").then((module) => ({ default: module.TakeLink })), { standIn: () => null });

const SubmitWindow = lazyScreen(() => import("./SubmitWindow").then((module) => ({ default: module.SubmitWindow })));

/** The part of a share window, a settings section or an app's details here that lets other Leafens take what it is of (shared-web takeLink.tsx), in the pages' colours. */
export function TakeLinkPart({ things, place }: { things: Thing[]; place: "share" | "settings" }) {
  const people = usePeopleDirectoryRevision();
  const [submitting, setSubmitting] = useState("");
  // Saying whom an account is asks the directory for one it doesn't know, and they are named as it comes to.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const nameOf = useCallback((account: string) => (personLabel(account) ? personName(account) : ""), [people]);
  return (
    <div className={styles.part} data-place={place}>
      <Suspense fallback={null}><TakeLink key={things.map(({ kind, id }) => `${kind} ${id}`).join()} things={things} nameOf={nameOf} onSubmit={setSubmitting} /></Suspense>
      {submitting ? <Suspense fallback={null}><SubmitWindow linkId={submitting} onClose={() => setSubmitting("")} /></Suspense> : null}
    </div>
  );
}
