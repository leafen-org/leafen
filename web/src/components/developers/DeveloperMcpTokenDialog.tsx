import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useWorkspaceAIConnections } from "@/components/settings/useWorkspaceAIConnections";
import { AgentReachChoice } from "@/components/settings/AgentReachChoice";
import { KeyLifetimeRow } from "@/components/settings/KeyLifetimeRow";
import { type AgentReach, REACHES_ALL, reachPageIds, reachUndecided } from "@/lib/agentReach";
import { type AgentKeyLifetime, keyLifetimeOffered, useHeldKeyDays } from "@/lib/heldKeyDays";
import { connectionKey } from "@/lib/agentConnection";
import { changeMcpToken, rememberMcpTokenKey } from "@/lib/mcpTokens";
import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { Session, Workspace } from "@/types";
import dialogStyles from "@/components/settings/DeveloperSettings.module.css";
import own from "./DeveloperConnectionDialog.module.css";

/**
 * "+ 새 MCP 토큰" on its tab (a token an MCP client sends as a bearer, with
 * no sign-in): its name and
 * how long it lives, a year unless chosen, or with no expiry, as an agent's key may, and whether it
 * reaches every page or only ones chosen here, held to them from its first moment — then straight to the token's
 * page, which shows the key until it is
 * left and chooses its tools. It acts as the person who makes it, with every
 * tool on, as the settings' manual tokens do. It is laid out as the new
 * connection window is, and opens on its ×, no field taking the first key,
 * as a token's or a connection's window does.
 */
export function DeveloperMcpTokenDialog({ session, workspace, onClose, onMade }: {
  session: Session; workspace: Workspace; onClose(made: boolean): void; onMade(id: string): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const connections = useWorkspaceAIConnections({ session, workspace });
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [lifetime, setLifetime] = useState<AgentKeyLifetime>("1y");
  const [reach, setReach] = useState<AgentReach>(REACHES_ALL);
  const [picking, setPicking] = useState(false);
  // Within the days the workspace's organization holds keys to, the longest unless chosen.
  const heldDays = useHeldKeyDays(session, workspace.id);
  // The token it sends as its bearer, held for its page to show.
  const made = connectionKey(connections.createdConnectionUri);
  const madeId = connections.createdConnectionId;
  useEffect(() => {
    if (!made || !madeId) return;
    rememberMcpTokenKey(madeId, made);
    // Its description is kept with it before its page opens.
    const words = description.trim();
    void (words ? changeMcpToken(session, madeId, { description: words }).catch(() => undefined) : Promise.resolve())
      .then(() => onMade(madeId));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [made, madeId]);
  const busy = connections.busyActions.has("manual-token");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(Boolean(made)); }, initialFocus: closeRef,
  });
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-developer-mcp-token-dialog>
      <Backdrop className={dialogStyles.backdrop} disabled={busy}
        onClick={() => onClose(Boolean(made))} />
      <section ref={dialogRef} className={`${dialogStyles.dialog} ${own.dialog}`} role="dialog" aria-modal="true" aria-labelledby={titleId}
        aria-busy={busy || undefined}>
        {/* Its × at the top end, no "취소". */}
        <div className={`${dialogStyles.dialogHead} ${own.head}`}>
          <h2 id={titleId} className={`${dialogStyles.dialogTitle} ${own.title}`}>{t("developerTools.newMcpToken")}</h2>
          <button ref={closeRef} type="button" className={`${dialogStyles.dialogClose} ${own.close}`} aria-label={t("common:actions.close")}
            disabled={busy} onClick={() => onClose(Boolean(made))}><X size="small" aria-hidden="true" /></button>
        </div>
        <p className={`${dialogStyles.dialogLead} ${own.lead}`}>{t("developerTools.mcpTokenNote")}</p>
        <div className={`${dialogStyles.dialogBody} ${own.body}`}>
          <label className={dialogStyles.field}>
            <span className={`${dialogStyles.fieldLabel} ${own.label}`}>{t("developerTools.mcpTokenName")}</span>
            <input type="text" value={name} maxLength={255} placeholder={t("developerTools.mcpTokenNamePlaceholder")} className={own.input}
              onChange={(event) => setName(event.target.value)} />
            <span className={`${dialogStyles.fieldNote} ${own.note}`}>{t("developerTools.mcpTokenNameHint")}</span>
          </label>
          <label className={dialogStyles.field}>
            <span className={`${dialogStyles.fieldLabel} ${own.label}`}>{t("developerTools.mcpTokenDescription")}</span>
            <input type="text" value={description} maxLength={500} placeholder={t("developerTools.mcpTokenDescriptionPlaceholder")}
              className={own.input} data-developer-mcp-token-description onChange={(event) => setDescription(event.target.value)} />
            <span className={`${dialogStyles.fieldNote} ${own.note}`}>{t("developerTools.mcpTokenDescriptionHint")}</span>
          </label>
          <AgentReachChoice forKey session={session} workspaceId={workspace.id} reach={reach} onChange={setReach}
            picking={picking} onPicking={setPicking} />
          <div className={own.lifetime}><KeyLifetimeRow value={lifetime} onChange={setLifetime} heldDays={heldDays} endless /></div>
          {connections.error ? <div className={dialogStyles.error} role="alert">{connections.error}</div> : null}
          <div className={dialogStyles.dialogActions}>
            <button type="button" className={`${dialogStyles.primary} ${own.create}`} disabled={busy || !name.trim()} data-developer-mcp-token-create
              onClick={() => {
                if (reachUndecided(reach)) return setPicking(true);
                void connections.createManualConnection({ clientName: name.trim(), expiresIn: keyLifetimeOffered(lifetime, heldDays, true), pageIds: reachPageIds(reach) });
              }}>{t("developerTools.mcpTokenCreate")}</button>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}
