// When something was last edited, said one way wherever it is: by the nearest
// minute, an hour from three quarters of one on, then hours and days.
import type { Words } from "./words";

type Since = ["JustNow" | "MinutesAgo" | "HoursAgo" | "DaysAgo", number];
function since(at: number, now: number): Since {
  const minutes = Math.round(Math.max(0, now - at) / 60);
  if (minutes < 1) return ["JustNow", 0];
  if (minutes < 45) return ["MinutesAgo", minutes];
  const hours = Math.max(1, Math.round(minutes / 60));
  return hours < 24 ? ["HoursAgo", hours] : ["DaysAgo", Math.max(1, Math.round(minutes / 1440))];
}
const seconds = () => Date.now() / 1000;

/** How long ago a canvas or a list was last edited, as its head says it. */
export function editedAgo(t: Words, at: number, now = seconds()): string {
  const [unit, count] = since(at, now);
  return unit === "JustNow" ? t("editedJustNow") : t(`edited${unit}`, { count });
}

/** Who last edited one and how long ago, as one line of words. */
export function editedBy(t: Words, name: string, at: number): string {
  const [unit, count] = since(at, seconds());
  return unit === "JustNow" ? t("templateEditedJustNow", { name }) : t(`templateEdited${unit}`, { name, count });
}
