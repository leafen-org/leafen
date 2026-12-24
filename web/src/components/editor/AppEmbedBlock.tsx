import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { appPlatformBounds, appPlatformErrorCodes } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { AppPlaceFrame } from "@/components/apps/AppPlaceFrame";
import { appPlaceName, AppUnavailableNotice, turnedOffInPages, usePagesAppAvailability } from "@/components/apps/AppUnavailable";
import { readUsableAppsNow, usableAppFor } from "@/components/apps/useUsableApps";
import { pagesBlockDrawer, usePagesApps } from "@/components/apps/platformPageApps";
import { PlatformSeatFrame } from "@/components/apps/PlatformSeatFrame";
import { useAppDataOfWorkspaces } from "@/components/apps/useAppDataOfWorkspaces";
import { useProductPages } from "@/components/product/productPagesContext";
import type { GraphBlock } from "@/contentGraph";
import { i18next } from "@/i18n";
import { DotsHorizontal } from "@/icons/leafen";
import { blockItemText } from "./blockItemLabels";
import { blockToolMenuAnchor, requestEditorBlockCommand } from "./editorCommands";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./AppEmbedBlock.module.css";
import { appBridgeRefusal } from "@/components/apps/appFrameBridge";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { keepPlaceHeight, keptPlaceHeight } from "@/lib/appPlaceHeights";
import { pagesPagePath } from "@/lib/pagesAddressSpace.mjs";

// An app's block in a page (docs/app-platform.md 2): an embed whose
// service is "app", drawn by the app in a frame of its own under Leafen's
// head naming the block, marked as a page plugin's (or, drawn by an app of
// the platform, an app's) with its name so none passes as Leafen or as another. The app reads the page and the block, keeps
// its settings in the block while the page may be edited, and sets its
// height. A published page, or someone who may not use the app, sees the
// block's name in its place. An app of the platform layer with the block's
// app id and key draws it in the platform's place for it (PlatformSeatFrame),
// the block kept as it is; one its organization turned off shows its name.

const MIN_HEIGHT = 48;
const MAX_HEIGHT = 2000;

export function AppEmbedBlock({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const appId = String(block.content.app ?? "");
  const blockKey = String(block.content.block ?? "");
  const savedName = String(block.content.name ?? "");
  const props = block.content.props && typeof block.content.props === "object" ? block.content.props as Record<string, unknown> : {};
  const propsJson = JSON.stringify(props);
  const session = adapter.session;
  const organizationId = useProductPages()?.organizationId;
  const pages = usePagesApps(session, organizationId, Boolean(session));
  useAppDataOfWorkspaces(session, pages, adapter.workspaceId);
  const { loaded } = pages;
  const drawer = pagesBlockDrawer(pages, appId, blockKey, organizationId);
  const platform = drawer && "platform" in drawer ? drawer : null;
  const usable = drawer && "plugin" in drawer ? drawer.plugin : undefined;
  const declared = drawer && "plugin" in drawer ? drawer.block : undefined;
  const language = i18next.language;
  const name = platform ? platform.block.name : declared ? appText(declared.name, language) : savedName || blockKey;
  const [height, setHeight] = useState(0);
  // Till the app has drawn and says its height, the one it had here last (lib/appPlaceHeights.ts), and the one its
  // package names only where it has none: what is under the block stays where it is.
  const frameRef = useRef<HTMLDivElement>(null);
  const [before, setBefore] = useState(0);
  const userId = session?.user.id ?? "";
  useLayoutEffect(() => setBefore(keptPlaceHeight(userId, block.id, frameRef.current?.clientWidth ?? 0)), [block.id, userId]);
  const resized = useCallback((next: number) => {
    setHeight(next);
    keepPlaceHeight(userId, block.id, frameRef.current?.clientWidth ?? 0, next);
  }, [block.id, userId]);
  const shownHeight = height || before || platform?.block.defaultHeight || declared?.defaultHeight || appPlatformBounds.blockDefaultHeight;
  const port = useRef<MessagePort | null>(null);

  // Settings changed elsewhere — by someone else, or undone — reach the app.
  useEffect(() => {
    port.current?.postMessage({ type: "props", props: JSON.parse(propsJson) as unknown });
  }, [propsJson]);

  const context = () => ({ pageId: adapter.pageId, blockId: block.id, block: blockKey, props: JSON.parse(propsJson) as unknown,
    editable: !adapter.readOnly });
  const extra = useMemo(() => async (method: string, params: Record<string, unknown>) => {
    if (method === "resize") {
      const asked = Math.round(Number(params.height));
      if (!Number.isFinite(asked)) throw appBridgeRefusal("invalidCall");
      resized(Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, asked)));
      return null;
    }
    if (method === "blockProps") {
      // Kept in the block, so only someone who may edit the page changes them.
      if (adapter.readOnly) throw appBridgeRefusal("readOnly");
      const next = params.props;
      if (!next || typeof next !== "object" || Array.isArray(next)) throw appBridgeRefusal("invalidCall");
      if (new TextEncoder().encode(JSON.stringify(next)).length > appPlatformBounds.blockPropsMaxBytes) throw appBridgeRefusal("tooLarge");
      // A stopped or removed app writes nothing more from a block left open:
      // the list is read again first, and the call is refused as the server
      // refuses a stopped app's, which turns every open place to the notice.
      if (session) {
        const now = await readUsableAppsNow(session).catch(() => null);
        if (now && !usableAppFor(now, appId, organizationId)?.blocks?.some(({ key }) => key === blockKey)) {
          announceAppsChanged();
          throw new Error(`${appPlatformErrorCodes.appStopped}: The app is stopped or no longer the person's to use here.`);
        }
      }
      const live = adapter.graph.blocks.find(({ id }) => id === block.id);
      if (!live) throw appBridgeRefusal("blockGone");
      adapter.updateBlock(live, { props: next });
      return null;
    }
    throw appBridgeRefusal("unknownCall");
  }, [adapter, appId, block.id, blockKey, organizationId, resized, session]);

  // Someone who may not use the app here is told why and what to do; a
  // published page shows no app (2026-10-16: both said one vague sentence).
  // A platform app the organization turned off in its pages says so; any
  // other the platform has says why as the platform knows it.
  const missing = Boolean(session) && loaded && !declared && !platform;
  const turnedOff = turnedOffInPages(pages, appId, language);
  const asked = usePagesAppAvailability(session, appId, organizationId ? `org:${organizationId}` : "", missing && !turnedOff);
  const availability = turnedOff ?? asked;
  // Its mark names the app while it can't run here too: "페이지 플러그인 · 〈이름〉", not the word alone.
  // A page plugin's block is marked as one; an app of the platform's — drawing it, or named so by why it
  // can't — as an app. Not known yet (a published page), it reads as the pages' own kind, a page plugin.
  const appName = platform ? platform.platform.name : appPlaceName(usable, missing ? availability : null, language);
  const ofPlatform = Boolean(platform) || (missing && Boolean(availability?.platform));
  const unavailable = !session ? blockItemText("appBlock.signedOut") : missing ? "unavailable" : "";
  return (
    <figure className={styles.root} contentEditable={false} data-app-block={appId} data-app-block-key={blockKey}>
      <div className={styles.head}>
        <span className={styles.name}>{name}</span>
        <span className={styles.mark} title={blockItemText(ofPlatform ? "appBlock.platformMarkHint" : "appBlock.markHint")}
          data-app-block-mark data-app-block-mark-kind={ofPlatform ? "app" : "plugin"}>
          {appName ? blockItemText(ofPlatform ? "appBlock.platformMarkNamed" : "appBlock.markNamed", { app: appName })
            : blockItemText(ofPlatform ? "appBlock.platformMark" : "appBlock.mark")}
        </span>
        <button type="button" className={styles.more} aria-label={blockItemText("appBlock.more")} data-app-block-more
          onClick={(event) => {
            requestEditorBlockCommand(block.id, "menu", blockToolMenuAnchor(event, 0), event.currentTarget);
          }}>
          <DotsHorizontal size="regular" aria-hidden="true" />
        </button>
      </div>
      <div ref={frameRef} className={styles.frame}>
        {session && platform ? (
          <PlatformSeatFrame app={platform.platform} seat={`block/${blockKey}`} title={name} style={{ height: shownHeight }} lineHeld={before > 0}
            opening={blockItemText("appBlock.loading")} context={{ pageId: adapter.pageId, blockId: block.id, block: blockKey, props, editable: !adapter.readOnly, workspaceId: adapter.workspaceId }}
            onResize={resized} onBlockProps={(next) => {
              const live = adapter.graph.blocks.find(({ id }) => id === block.id);
              if (!live) throw new Error("block_gone");
              adapter.updateBlock(live, { props: next });
            }} />
        ) : session && usable && declared ? (
          <AppPlaceFrame session={session} usable={usable} place="block" opens={{ surface: "block", block: blockKey }} title={name}
            style={{ height: shownHeight }} context={context} extra={extra} port={port} />
        ) : (
          <div className={styles.frameState} role="status" data-app-block-state={unavailable ? "unavailable" : "loading"}
            style={!unavailable && before > 0 ? { height: before, minHeight: 0, padding: 0 } : undefined}>
            {missing ? <AppUnavailableNotice availability={availability} session={session} compact onRetry={announceAppsChanged} />
              : !session ? (
                <span>
                  {blockItemText("appBlock.signedOut")}{" "}
                  <a href={pagesPagePath(encodeURIComponent(adapter.pageId))} data-app-block-open-in-leafen>{blockItemText("appBlock.openInLeafen")}</a>
                </span>
              ) : blockItemText("appBlock.loading")}
          </div>
        )}
      </div>
    </figure>
  );
}
