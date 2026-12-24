// An app as whoever looks after it sees it.
import { callMethod } from "../api";
import type { AppManifest, AppObject, AppWebhookLine, ManifestProblem, ManifestProblems } from "../appsWire.generated";
import type { AppLine } from "../kit/useOffers";

export type Manifest = AppManifest;
export type Hook = AppWebhookLine;
export type OwnApp = AppLine & Required<Pick<AppObject, "manifest" | "credentials" | "collaborators">>;
export type Problem = ManifestProblem;

/** Makes an app of a manifest (JSON or YAML): its ID, or what was wrong. */
export async function makeApp(manifest: string, more: Record<string, string> = {}): Promise<{ id: string } | { why: string; problems: Problem[] }> {
  const answer = await callMethod("apps.manifest.create", { manifest, ...more });
  if (answer.ok) return { id: answer.app_id };
  return { why: answer.error, problems: (answer as Partial<ManifestProblems>).errors ?? [] };
}
