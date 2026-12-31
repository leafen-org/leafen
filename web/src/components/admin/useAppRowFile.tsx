import { useRef, type ReactNode } from "react";
import type { AppInstall } from "@/appPlatformWire.generated";
import { fileAccept } from "@/lib/fileAccept";

/**
 * "새 버전 파일로 올리기" on an installed plugin's row: the file window, whose
 * package is read for its review as one added from its file is. `choose`
 * opens it for a row, `again` for the same one after its file wasn't taken.
 */
export function useAppRowFile(onFile: (install: AppInstall, file: File) => void): { choose: (install: AppInstall) => void; again: () => void; input: ReactNode } {
  const fileRef = useRef<HTMLInputElement>(null);
  const row = useRef<AppInstall | null>(null);
  const again = () => fileRef.current?.click();
  return {
    choose: (install) => { row.current = install; again(); },
    again,
    input: (
      <input ref={fileRef} type="file" accept={fileAccept(".leafenapp,.zip,application/zip")} hidden data-app-row-file
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (file && row.current) onFile(row.current, file);
        }} />
    ),
  };
}
