import { useId, useRef, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { SidebarActionMenu } from "@/components/sidebar/SidebarActionMenu";
import { DotsHorizontal, Pencil, X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { renamePersonalAccessToken, revokePersonalAccessToken, type PersonalAccessToken } from "@/lib/personalAccessTokens";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import own from "./DeveloperConnectionDialog.module.css";
import { askDeveloperDelete } from "./DeveloperQuestions";
import rows from "./DeveloperTokenTables.module.css";

/**
 * A working personal access token's "⋮" at its row's end, its menu of two
 * plain rows 8 under it: "이름 바꾸기", which names it anew in a card of its
 * own, and "철회", asked in the card that deletes a connection or an MCP
 * token — its red bin, its question, the filled red action taking the first
 * key, "취소" and its "×". A token no longer working has no menu.
 */
export function PersonalAccessTokenRowMenu({ session, workspaceId, token: item, onChanged, onFailed }: {
  session: Session; workspaceId: string; token: PersonalAccessToken;
  onChanged(token: PersonalAccessToken): void; onFailed(message: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [renaming, setRenaming] = useState(false);
  // A new name shows in the row at the press, the card gone; the server's
  // answer follows, and a refusal puts the old name back and says why.
  async function rename(next: string) {
    setRenaming(false);
    onChanged({ ...item, name: next });
    try {
      onChanged(await renamePersonalAccessToken(session, workspaceId, item.id, next));
    } catch (failure) {
      onChanged(item);
      onFailed(settingsErrorMessage(failure, t("personalAccessTokenRenameFailed")));
    }
  }
  async function revoke() {
    if (!await askDeveloperDelete({ message: t("personalAccessTokenRevokeQuestion"), detail: t("personalAccessTokenRevokeHint"),
      action: t("personalAccessTokenRevokeConfirm") })) return;
    try {
      onChanged(await revokePersonalAccessToken(session, workspaceId, item.id));
    } catch (failure) {
      onFailed(settingsErrorMessage(failure, t("personalAccessTokenRevokeFailed")));
    }
  }
  return <>
    <button ref={button} type="button" className={rows.more} aria-label={t("personalAccessTokenMenuNamed", { name: item.name })}
      aria-haspopup="menu" aria-expanded={open} data-personal-access-token-menu onClick={() => setOpen(true)}>
      <DotsHorizontal size="small" aria-hidden="true" />
    </button>
    {/* 180 wide, its end at the button's end (156 = 180 less the button's 24). */}
    {open ? <SidebarActionMenu button={button} label={t("personalAccessTokenMenuNamed", { name: item.name })} width={180} gap={8} shift={156}
      close={() => setOpen(false)} rows={[
        { key: "rename", label: t("personalAccessTokenRename"), run: () => { setOpen(false); setRenaming(true); } },
        { key: "revoke", label: t("personalAccessTokenRevoke"), run: () => { setOpen(false); void revoke(); } },
      ]} /> : null}
    {renaming ? <PersonalAccessTokenRenameDialog token={item} onClose={() => setRenaming(false)} onSave={(next) => void rename(next)} /> : null}
  </>;
}

/**
 * "이름 바꾸기": a centred card with a pencil over its title, the token's
 * name in its field — focused, the caret at its end — its "×", and "취소"
 * beside "저장", which waits for a new name. Saved, the list shows the new
 * name at once.
 */
function PersonalAccessTokenRenameDialog({ token: item, onClose, onSave }: {
  token: PersonalAccessToken; onClose(): void; onSave(name: string): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), fieldRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(item.name);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: fieldRef,
  });
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const next = name.trim();
    if (next && next !== item.name) onSave(next);
  }
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-personal-access-token-rename>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={`${dialogStyles.dialog} ${own.dialog} ${rows.renameDialog}`} role="dialog" aria-modal="true"
        aria-labelledby={titleId}>
        <div className={`${dialogStyles.dialogHead} ${own.head}`}>
          <span className={rows.renameMark} aria-hidden="true"><Pencil size="card" /></span>
          <button type="button" className={`${dialogStyles.dialogClose} ${own.close}`} aria-label={t("common:actions.close")}
            onClick={onClose}><X size="small" aria-hidden="true" /></button>
        </div>
        <h2 id={titleId} className={`${dialogStyles.dialogTitle} ${own.title} ${rows.renameTitle}`}>{t("personalAccessTokenRenameTitle")}</h2>
        <form className={`${dialogStyles.dialogBody} ${own.body} ${rows.renameBody}`} onSubmit={save}>
          <label className={dialogStyles.field}>
            <span className={`${dialogStyles.fieldLabel} ${own.label}`}>{t("personalAccessTokenNameLabel")}</span>
            <input ref={fieldRef} type="text" value={name} maxLength={200} className={own.input} placeholder={t("personalAccessTokenNamePlaceholder")}
              onFocus={(event) => { const end = event.currentTarget.value.length; event.currentTarget.setSelectionRange(end, end); }}
              onChange={(event) => setName(event.target.value)} data-personal-access-token-name />
          </label>
          <div className={dialogStyles.dialogActions}>
            <button type="button" className={dialogStyles.cancel} onClick={onClose}>{t("common:actions.cancel")}</button>
            <button type="submit" className={`${dialogStyles.primary} ${own.create}`} disabled={!name.trim() || name.trim() === item.name}>{t("common:actions.save")}</button>
          </div>
        </form>
      </section>
    </div>,
    document.body,
  );
}
