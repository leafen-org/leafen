// How often a schedule starts a workflow, by its name in what is kept.
import type { Word } from "../words";

export const EVERY: [string, Word][] = [["once", "wfOnce"], ["daily", "wfDaily"], ["weekdays", "wfWeekdays"], ["weekly", "wfWeekly"], ["monthly", "wfMonthly"], ["yearly", "wfYearly"]];
