import { createContext } from "react";
import type { AutomationAction } from "@/lib/types";

/** The steps a value is set among, and how the editor names a database: what an earlier step's page reads by in a value. */
export const AutomationStepsContext = createContext<{ actions: readonly AutomationAction[]; databaseTitle(databaseId: string): string } | null>(null);
