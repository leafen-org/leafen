import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import {
  enterpriseDownloadFile,
  type EnterpriseActionRunner,
  type EnterpriseSettingsService,
  type EnterpriseSettingsSnapshot,
} from "@/lib/enterpriseSettingsAdapter";
import { errorField } from "@/lib/errorField";
import { LocalizedError } from "@/lib/settingsErrors";

type EvidenceInput = Parameters<EnterpriseSettingsService["exportDiscovery"]>[1];

export type EvidenceExport = {
  /** How many files were made, one that nothing matched being none. */
  count: number;
  /** The blocks the last file hasn't the words of, and the action that made it. */
  unread: { from: string; blocks: number };
  /** Makes a file and saves it; whether it was made, or nothing matched, and not refused. */
  make(action: string, input: EvidenceInput): Promise<boolean>;
};

/** Making an evidence file: of a search, or of what a legal hold keeps. */
export function useEvidenceExport({ runAction, service, snapshot, setNotice }: {
  runAction: EnterpriseActionRunner;
  service: EnterpriseSettingsService;
  snapshot: EnterpriseSettingsSnapshot;
  setNotice(notice: string): void;
}): EvidenceExport {
  const { t } = useTranslation("workspaceSettingsDialog");
  const made = snapshot.discoveryExports.filter((record) => record.itemCount > 0).length;
  const [count, setCount] = useState(made);
  const [unread, setUnread] = useState({ from: "", blocks: 0 });
  useEffect(() => setCount(made), [made]);
  const make = async (action: string, input: EvidenceInput) => {
    const next = await runAction(action, (context) => service.exportDiscovery(context, { includeTrashed: true, format: "jsonl", ...input })
      .catch((error: unknown) => {
        // The role that lets them make one was taken away, as it was made too: not an edit they aren't let make.
        throw errorField(error, "code") === "LEAFEN_PERMISSION_DENIED" ? new LocalizedError(t("enterpriseDiscoveryRoleGone"), { cause: error }) : error;
      }));
    if (!next) return false;
    setUnread({ from: action, blocks: 0 });
    // A search nothing matched says so, instead of saving an empty file; one
    // that couldn't read some blocks has a file that names their pages.
    if (!next.file) {
      setNotice(t("enterpriseDiscoveryEmpty"));
      return true;
    }
    setCount((current) => current + (next.record.duplicate ? 0 : 1));
    if (await enterpriseDownloadFile(next.file, next.filename) === "saved") {
      setNotice(t("enterpriseDiscoveryExported", { count: next.items }));
      setUnread({ from: action, blocks: next.unreadBlocks });
    }
    return true;
  };
  return { count, unread, make };
}
