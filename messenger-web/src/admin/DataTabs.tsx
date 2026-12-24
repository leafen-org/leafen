// The two pages the workspace's data comes and goes by, a tab each; bringing
// it in is the owners' alone.
import type { AdminShared } from "./AdminPage";

export function DataTabs({ t, owner, onPart, at }: AdminShared & { at: "import" | "export" }) {
  if (!owner) return null;
  return (
    <div className="m-tabs" role="tablist">
      {(["import", "export"] as const).map((part) => (
        <button key={part} type="button" role="tab" aria-selected={at === part} onClick={() => at !== part && onPart(part)}>{t(part === "import" ? "adminImportTab" : "adminExportTab")}</button>
      ))}
    </div>
  );
}
