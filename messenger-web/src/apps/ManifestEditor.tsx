// Where a manifest is written: in JSON or YAML by its tabs, its lines numbered,
// and those with something wrong marked with what it is.
import { sayWhy } from "../act";
import { callMethod } from "../api";
import type { Words } from "../words";
import { lineOf, writtenIn, written, type WrittenIn } from "./manifestWords";
import type { Problem } from "./model";

/** The manifest's words in the other of the two: JSON as it is read here,
 * YAML as the server reads it; null where they can't be read. */
async function turned(words: string, as: WrittenIn): Promise<string | null> {
  if (as === "yaml") {
    try {
      return written(JSON.parse(words), as);
    } catch {
      return null;
    }
  }
  const answer = await callMethod("apps.manifest.validate", { manifest: words });
  if (answer.ok) return answer.manifest ? written(answer.manifest, as) : null;
  if (!(answer as { errors?: Problem[] }).errors) sayWhy(answer.error);
  return null;
}

/** The two it is written in, the one it is in chosen; one with errors stays in its own. */
export function ManifestKinds({ t, words, wrong, onTurn }: { t: Words; words: string; wrong: boolean; onTurn: (words: string, as: WrittenIn) => void }) {
  const now = writtenIn(words);
  return (
    <div className="m-tabs" role="tablist" aria-label={t("appManifestHead")}>
      {(["json", "yaml"] as const).map((one) => (
        <button key={one} type="button" role="tab" aria-selected={one === now} disabled={wrong && one !== now}
          onClick={() => one !== now && void turned(words, one).then((next) => next !== null && onTurn(next, one))}>{one.toUpperCase()}</button>
      ))}
    </div>
  );
}

export function ManifestEditor({ label, words, problems, tall, onChange }: { label: string; words: string; problems: Problem[]; tall?: boolean; onChange: (words: string) => void }) {
  const wrong = new Map<number, string[]>();
  for (const one of problems) wrong.set(lineOf(words, one), [...(wrong.get(lineOf(words, one)) ?? []), one.message]);
  return (
    <div className={tall ? "m-words-edit-field m-app-manifest m-app-manifest-tall" : "m-words-edit-field m-app-manifest"}>
      <ol aria-hidden="true">
        {words.split("\n").map((_, at) => <li key={at} data-wrong={wrong.has(at + 1) || undefined} title={wrong.get(at + 1)?.join("\n")}>{at + 1}</li>)}
      </ol>
      <textarea aria-label={label} aria-invalid={problems.length > 0 || undefined} spellCheck={false} wrap="off" value={words} onChange={(event) => onChange(event.target.value)} />
    </div>
  );
}
