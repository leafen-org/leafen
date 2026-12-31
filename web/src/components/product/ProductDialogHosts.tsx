import { ReadLogDialogHost } from "@/components/ReadLogDialog";
import { AccountHistoryDialogHost } from "@/components/AccountHistoryDialog";
import { SendItemDialogHost } from "@/components/database/SendItemDialog";
import { ButtonQuestionHost } from "@/components/automation/ButtonQuestionHost";
import { AppFileOpeningHost } from "@/components/apps/appFileOpening";
import { DocumentPreviewHost } from "@/components/apps/DocumentPreview";
import { DocumentPresentationHost } from "@/components/apps/DocumentPresentation";
import { BroughtWindowHost } from "@/components/bringIn/BroughtWindowHost";
import { FinishedExportDialogHost } from "@/components/FinishedExportDialogHost";
import type { Session } from "@/types";

/** The dialogs opened from anywhere in the product, kept while the person moves between pages. */
export function ProductDialogHosts({ session, workspace }: { session: Session; workspace?: { id: string; name?: string } | null }) {
  return <>
    <ReadLogDialogHost />
    <AccountHistoryDialogHost />
    <SendItemDialogHost />
    <ButtonQuestionHost />
    <AppFileOpeningHost />
    <DocumentPreviewHost />
    <DocumentPresentationHost />
    <BroughtWindowHost session={session} />
    <FinishedExportDialogHost session={session} workspace={workspace} />
  </>;
}
