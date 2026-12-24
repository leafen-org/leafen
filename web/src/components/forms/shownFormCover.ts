"use client";

import { filePreviewWidth, useWorkspaceFile } from "@/lib/fileUrls";

/**
 * A form's cover as it shows: none when the picture it names is gone, so the
 * form begins as one without a cover instead of under an empty band.
 */
export function useShownFormCover(cover: string) {
  const { failedStatus } = useWorkspaceFile(cover, ["data:image/"], { width: filePreviewWidth(window.innerWidth) });
  return failedStatus === 404 ? "" : cover;
}
