// What a manifest's editor says of it as it is written: what keeps it from being
// saved or made, with the line of the first, and what it warns of without
// refusing, each at its place.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import type { ManifestProblems } from "../appsWire.generated";
import * as I from "../icons";
import type { Words } from "../words";
import { lineOf } from "./manifestWords";
import type { Problem } from "./model";

/** Reads a manifest as it is written, a moment after the last key, and says
 * what is wrong and what it warns of: as the app's next (app_id), or as a new
 * one's in a workspace (team_id). */
export function useManifestLint(of: Record<string, string>, words: string, unchanged: boolean) {
  const [said, setSaid] = useState<{ errors: Problem[]; warnings: Problem[] }>({ errors: [], warnings: [] });
  useEffect(() => {
    if (unchanged) return setSaid({ errors: [], warnings: [] });
    const later = window.setTimeout(() => {
      // As the app's next: what it may no longer change is said too.
      void callMethod("apps.manifest.validate", { ...of, manifest: words }).then((answer) => {
        const read = answer as Partial<ManifestProblems>;
        // quiet: a manifest the server couldn't read now keeps what was said of it; saving says why.
        if (!answer.ok && !read.errors) return;
        setSaid({ errors: read.errors ?? [], warnings: read.warnings ?? [] });
      });
    }, 400);
    return () => window.clearTimeout(later);
  }, [JSON.stringify(of), words, unchanged]);
  return said;
}

/** The band over the editor while something in the manifest is to be fixed, with the line of the first. */
export function FixErrors({ t, words, errors, saving = true }: { t: Words; words: string; errors: Problem[]; saving?: boolean }) {
  if (errors.length === 0) return null;
  const line = lineOf(words, errors[0]);
  const said = line ? t(saving ? "appManifestFixLine" : "appManifestWrongLine", { line: String(line) }) : t(saving ? "appManifestFix" : "appManifestWrong");
  return <p className="m-app-lint-fix" role="alert"><I.Warning size={16} /> {said}</p>;
}

/** What is wrong in a manifest, each with where: its line, where the words it was found in are given. */
export function Problems({ problems, words }: { problems: Problem[]; words?: string }) {
  if (problems.length === 0) return null;
  return (
    <ul className="m-app-problems" role="alert">
      {problems.map((one, at) => {
        const line = words === undefined ? 0 : lineOf(words, one);
        return <li key={at}>{line > 0 ? <code>{line}</code> : one.pointer && one.pointer !== "/" && <code>{one.pointer}</code>} {one.message}</li>;
      })}
    </ul>
  );
}

/** What is wrong, then what it warns of, each with where. */
export function LintList({ errors, warnings, words }: { errors: Problem[]; warnings: Problem[]; words: string }) {
  return (
    <>
      <Problems problems={errors} words={words} />
      {warnings.length > 0 && (
        <ul className="m-app-lint-warnings" role="status">
          {warnings.map((one, at) => (
            <li key={at}><I.Warning size={14} /> {lineOf(words, one) > 0 && <code>{lineOf(words, one)}</code>} {one.message}</li>
          ))}
        </ul>
      )}
    </>
  );
}
