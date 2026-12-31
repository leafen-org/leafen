import { useForPlayer } from "../../../../shared-web/src/forPlayer";
import { shownFileName } from "../../../../shared-web/src/fileNames";
import {
  type SyntheticEvent,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { isManagedFileBlock, type GraphBlock } from "@/contentGraph";
import { VideoUnplayableIcon, WarningCircleIcon } from "@/icons/leafen";
import { emptyRowMark } from "./emptyRowMarks";
import { blockItemText } from "./blockItemLabels";
import { BlockCornerHandles, framePastColumn, frameShareStyle, PictureHandlePlace, type BlockBoxSize } from "./BlockCornerHandles";
import { ImageBlockTools } from "./ImageBlockTools";
import { ImageAltBadge, ImageAltTextWindow } from "./ImageAltText";
import { ImageLinkAnchor, ImageLinkLabel } from "./ImageLinkLabel";
import { useImageLoadFailure } from "@/lib/imageLoadFailure";
import { ImageLoadFailure } from "./ImageLoadFailure";
import { ShowsWhenConnected } from "../ShowsWhenConnected";
import { CoverCredit } from "../page/CoverCredit";
import { ManagedEmbedBlock } from "./ManagedEmbedBlock";
import { SiteFrame } from "./SiteFrame";
import { EmbedBlock } from "./LinkEmbedBlock";
import { AppEmbedBlock } from "./AppEmbedBlock";
import { HtmlEmbedEmpty, HtmlEmbedFrame } from "./HtmlEmbedBlock";
import { normalizedFileContentType } from "@/lib/fileSecurity";
import { onServerAnswersAgain } from "@/lib/serverAnswers";
import { serverWentAway } from "@/lib/serverReach";
import { sandboxedHtmlContentType } from "@/fileSecurityPolicy.generated";
import { fileActionsInMenu, ManagedFileBlock } from "./ManagedFileBlock";
import { LinkedFileBlock } from "./LinkedFileBlock";
import { useBlockDocumentApp } from "./useBlockDocumentApp";
import { emptyText, MediaUploadForm, missingFileRow, UploadingMedia } from "./MediaUploadForm";
import { blockUploadRunning, sameSource, useBlockUploadJob, useTakeFinishedBlockUpload, useTellComingFile } from "./mediaBlockUpload";
import { comingFile } from "./comingFile";
import { PdfBlock } from "./PdfBlock";
import { PdfEmbed } from "./PdfEmbed";
import { embedShowsPdf } from "./pdfEmbedRule";
import { mapPageAlone } from "./mapPageAlone";
import { fileBlockAlignment, uploadedFrameBox } from "./blockFileMenuModel";
import { imageAlignPlaces, uploadSpansColumn } from "./imagePlacement";
import { keptFullWidth, keptWidthPatch, useKeptFrameShare } from "./frameKeptWidth";
import { linkPlaysAsVideo, PROVIDER_FRAME_ALLOW, providerFrameSrc, streamingVideoEmbed, WEB_FRAME_ALLOW, WEB_FRAME_REFERRER, webFrameSandbox } from "./mediaEmbeds";
import { useStreamedVideoShape } from "./streamedVideoShape";
import { useVideoPoster } from "./videoPoster";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import { desktopBackgroundAvailable } from "@/lib/desktopBackground";
import { touchScreen } from "@/lib/screenKind";
import { useAppleVideoHold } from "./appleVideoHold";
import { embedLinkDrawnKind, keepingBlockType, linkReadDrawnBlock, videoLinkDrawnBlock, videoLinkDrawnKind } from "./videoLinkDrawnKind";
import { giveMediaLink, linkedPictureBox } from "./mediaLinkBlock";
import { linkedFileAddress, safeMediaUrl, unopenedFrameAddress, useColumnPreviewWidth, useMediaBlockUrl } from "./mediaBlockUrl";
import { typedFileContent } from "./fileLinkWindow";
import { requestEditorBlockCommand } from "./editorCommands";
import { useCaptionUnder } from "./mediaCaptionPlace";
import { useBlockFileActions } from "./useBlockFileActions";
import { BlockEmptyRow } from "./BlockEmptyPopover";
import { BlockImagePreview } from "./BlockImagePreview";
import { doublePressShowsPicture, pressShowsPicture } from "./pictureViewPress";
import { textLinkHref } from "./richtextUrlPolicy";
import { BookmarkBlock, LinkPreviewBlock } from "./BookmarkBlock";
import { blockHeld, HeldFrame, useHeldBlock } from "./HeldFrame";
import { GuidePlateLink } from "@/components/GuideHelp";
export { safeMediaUrl, useMediaBlockUrl } from "./mediaBlockUrl";

/** A picture may go past the column, as far as this share of it. */
const PICTURE_MOST = 1000;

/** A picture's pixel size as its block keeps it; 0 for a side not kept. */
function keptPixelSide(value: unknown) {
  return typeof value === "number" && Number.isInteger(value) && value > 0 && value <= 100000 ? value : 0;
}


/** A media block's external address as kept, trimmed; "" for none. */
function storedMediaAddress(block: GraphBlock) {
  return typeof block.content.url === "string" ? block.content.url.trim() : "";
}



export function ImageBlock({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  const figureRef = useRef<HTMLElement>(null);
  // Its width as its side handles left it, a share of its column as drawn now (useKeptFrameShare).
  const storedWidth = useKeptFrameShare(figureRef, block.content, "image", PICTURE_MOST);
  const frameRef = useRef<HTMLDivElement>(null);
  const [dragged, setDragged] = useState<BlockBoxSize | null>(null), draggedWidth = dragged?.width ?? null;
  // Never sized, an uploaded picture shows 32px narrower than it is, the column
  // at most (40 → 8, 300 → 268, 480 → 448), or across it once
  // wider (uploadSpansColumn). A preview comes at least twice the column wide, so its own width serves.
  const [naturalWidth, setNaturalWidth] = useState(0);
  // The photo comes at the size its share of the column shows it, not as the
  // original's megabytes (2026-10-17).
  const shown = Boolean(isManagedFileBlock(block) ? block.content.fileId : safeMediaUrl(block.content.url));
  // At full width the page caps its drawn width, so about twice the column's is asked for.
  const previewWidth = useColumnPreviewWidth(figureRef, keptFullWidth(block.content) ? 200 : storedWidth ?? 100, shown);
  const { managed, url, address, refused, away } = useMediaBlockUrl(block, previewWidth);
  const failure = useImageLoadFailure(url, refused, away);
  const imageWidth = draggedWidth ?? storedWidth ?? (uploadSpansColumn(block, managed, naturalWidth) ? 100 : undefined);
  // A linked picture never sized shows as it is, at the column's start; an
  // uploaded one 32px narrower in the middle (the same 172×178 picture
  // linked drawn 172 at the left, pasted 140 centered), and a linked one
  // made narrower goes to the middle too.
  // An imported picture is drawn as a linked one (a ZIP's 40px picture drawn
  // 40 at the left), and under a picture at its own size the caption takes
  // the block's width. With no alignment chosen its tools show the middle
  // (linked by "/이미지" and through the API alike); inside another
  // block it stands at that block's start (fileBlockAlignment).
  const ownSize = !managed || block.content.naturalSize === true;
  const chosenAlign = fileBlockAlignment(block.content.align, nested);
  // One an SVG link made keeps its own box (linkedPictureBox), where its alignment puts it, the
  // picture at its start no wider than the box less its sides, at its own size where narrower.
  const box = imageWidth ? undefined : linkedPictureBox(block);
  // Given an alignment while never sized, such a picture still stands at the
  // column's start, its tools showing the choice, which it takes once sized,
  // (a 172px link set to the right or the middle stays at 496..668; dragged
  // narrower, it goes to the right).
  const imageAlign = ownSize && !imageWidth && !box ? "left" : chosenAlign;
  const naturalShown = naturalWidth ? Math.max(1, ownSize ? naturalWidth : naturalWidth - 32) : 0;
  // Placed again when the picture's alignment or kept width changes: a
  // picture dragged narrower goes to the middle when let go, without its box
  // changing size then (the caption stays at the block's start).
  // One at its own size at the column's start, linked too, has its caption
  // across the block, its "ALT" still at its own corner; one uploaded and shown
  // 32px narrower, or sized, at its width (linked 200 and 300 and an API
  // upload 200 across 495.5..1199.5, a 200 uploaded in the page shown 168,
  // pictures sized 104 and 272 at theirs).
  useCaptionUnder(frameRef, `${url}\n${imageAlign}\n${storedWidth ?? ""}`, ownSize && !imageWidth && !box);
  // A picture whose file is still on its way keeps the waiting place, not
  // none: on a slow or stopped network it vanished from the page, and the
  // page moved when it came (2026-11-07). One already here takes its own
  // size before the first paint.
  const [loadedUrl, setLoadedUrl] = useState("");
  const [altOpen, setAltOpen] = useState(false);
  // A single press on the picture shows it full screen where the page can't be edited, and a phone's tap
  // where it can (pressShowsPicture; the caption opens nothing on a locked page). Elsewhere
  // where it can be edited, the press chooses the block and two quick ones show it.
  const [pictureShown, setPictureShown] = useState(false);
  const altBadgeRef = useRef<HTMLButtonElement>(null);
  const imageRef = useRef<HTMLImageElement | null>(null);
  useLayoutEffect(() => {
    if (url && imageRef.current?.complete && imageRef.current.naturalWidth > 0) setLoadedUrl(url);
  }, [url]);
  const waiting = (!url && !refused) || (Boolean(url) && url !== loadedUrl && !failure.failed);
  const missing = failure.failed || failure.away;
  // The picture's pixel size, kept on the block once it was drawn, holds its
  // place before its file comes, its shape kept (block_aspect_ratio): the
  // page under it doesn't move when it comes (its 16:9 waiting place grew to
  // the picture). A picture kept
  // before that, or put in another's place, keeps its size once drawn.
  const pixelWidth = keptPixelSide(block.content.pixelWidth), pixelHeight = keptPixelSide(block.content.pixelHeight);
  const pixelSized = pixelWidth > 0 && pixelHeight > 0;
  // Within its own size in the width another picture left (replacedPictureSize), what stands on it stands at its own end.
  const withinOwn = block.content.withinOwnSize === true && imageWidth !== undefined;
  const heldPlace = {
    ...(withinOwn && naturalWidth ? { "--picture-own": `${naturalWidth}px` } : {}),
    ...(waiting && pixelSized ? { aspectRatio: `${pixelWidth} / ${pixelHeight}`, ...(failure.away ? {} : { minHeight: 0 }), ...(withinOwn ? { maxHeight: pixelHeight } : {}),
      ...(imageWidth ? {} : { width: Math.max(1, ownSize ? pixelWidth : pixelWidth - 32) }) } : {}),
    ...(box ? { marginInlineStart: 2, marginInlineEnd: "auto" } : {}),
  };
  const keepPixelSize = (image: HTMLImageElement) => {
    const width = image.naturalWidth, height = image.naturalHeight;
    if (adapter.readOnly || !width || !height || adapter.signal.aborted || !adapter.isCurrent()) return;
    if (pixelSized && Math.abs(pixelWidth / pixelHeight - width / height) < 0.01) return;
    const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (!live || live.type !== "image" || (live.content.fileId ?? live.content.url) !== (block.content.fileId ?? block.content.url)) return;
    const size = { pixelWidth: width, pixelHeight: height };
    if (adapter.fillBlock) adapter.fillBlock(live, size);
    else adapter.updateBlock(live, size);
  };
  // An address kept that opens nothing (the block API keeps "mailto:…") fails
  // to load.
  if (!address && !managed && storedMediaAddress(block)) {
    return <figure ref={figureRef} className={styles.imageBlock} data-align={imageAlign}>
      <div ref={frameRef} className={styles.imageFrame} data-failed="true"><ImageLoadFailure url="about:blank" /></div></figure>;
  }
  if (!address && !managed) {
    if (adapter.readOnly) return <BlockEmptyRow name="image" icon={emptyRowMark("image")} label={missingFileRow(block) ?? emptyText("image").row} />;
    return <MediaUploadForm adapter={adapter} block={block} kind="image" accept="image/*" icon={emptyRowMark("image")} row={missingFileRow(block)}
      initialLink={address} onLink={(value) => giveMediaLink(adapter, block, value)} />;
  }

  // The alt text the block menu saves, or one an import brought as `alt`.
  const alt = String(block.content.altText ?? block.content.alt ?? "");
  const link = typeof block.content.imageLink === "string" ? textLinkHref(safeMediaUrl(block.content.imageLink)) : "";
  const places = imageAlignPlaces({ sized: imageWidth, ownSize, shown: naturalShown, column: figureRef.current?.clientWidth ?? 0 });
  const image = url && previewWidth ? <img ref={imageRef} src={url} alt={alt} onError={failure.fail} data-picture-view={link ? undefined : ""}
    onClick={link ? undefined : () => { if (pressShowsPicture(Boolean(adapter.readOnly))) setPictureShown(true); }}
    onDoubleClick={link || adapter.readOnly ? undefined : (event) => doublePressShowsPicture(event, block.id, () => setPictureShown(true))}
    onLoad={(event) => { setNaturalWidth(event.currentTarget.naturalWidth); setLoadedUrl(url); keepPixelSize(event.currentTarget); }}
    style={!imageWidth && naturalShown ? { width: naturalShown } : undefined} /> : null;
  return <figure ref={figureRef} className={styles.imageBlock} data-sized={imageWidth ? "true" : undefined} data-align={imageAlign} data-within-own={withinOwn || undefined}
    data-resizing={draggedWidth !== null ? "true" : undefined} data-image-fit={places.menu ? "true" : undefined}
    {...framePastColumn(imageWidth)} style={frameShareStyle(imageWidth) ?? (box ? { width: `min(${box - 12}px, 100%)` } : undefined)}><div ref={frameRef}
      className={styles.imageFrame} aria-busy={waiting && !failure.away || undefined}
      data-pending={waiting ? "true" : undefined} data-failed={failure.failed ? "true" : undefined} data-away={failure.away ? "true" : undefined} style={heldPlace}>
      {failure.away ? <ShowsWhenConnected /> : failure.failed
        ? <ImageLoadFailure url={address} refused={refused} session={adapter.session} />
        : image && link ? <ImageLinkAnchor href={link}>{image}</ImageLinkAnchor> : image}
      {image && link && !missing ? <ImageLinkLabel adapter={adapter} blockId={block.id} href={link} /> : null}
      {/* An uploaded picture's box hugs it at any alignment (a 400px upload
          washed 380 wide set left, in the
          middle or right); one at its own size never sized keeps the row. */}
      <PictureHandlePlace align={imageAlign} hug={!ownSize || !!imageWidth || !!box} />
      {image && alt && !missing && !adapter.readOnly ? <ImageAltBadge alt={alt} buttonRef={altBadgeRef} onOpen={() => setAltOpen(true)} /> : null}
      {altOpen && altBadgeRef.current && !adapter.readOnly ? <ImageAltTextWindow anchor={{ badge: altBadgeRef.current }} alt={alt}
        onClose={() => setAltOpen(false)} onSave={(text) => {
          const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
          if (live) adapter.updateBlock(live, { altText: text.trim() || undefined });
        }} /> : null}
      {image && !missing ? <CoverCredit cover={address} /> : null}
      {pictureShown && url ? <BlockImagePreview adapter={adapter} block={block} opener={() => figureRef.current} url={url}
        onClose={() => setPictureShown(false)} /> : null}
      {address && (!adapter.readOnly || adapter.session) ? <>
        {/* Its side pills size it, its block's px kept once the drag ends (BlockCornerHandles, keptBlockWidth); a picture
            that couldn't be loaded or a reader's has none, its tools alone. */}
        {missing || adapter.readOnly ? null : <BlockCornerHandles kind="image" figureRef={figureRef} boxRef={frameRef} grips="sides"
          fromRef={withinOwn ? imageRef : undefined}
          onSize={setDragged} onEnd={(size) => {
            setDragged(null);
            const patch = keptWidthPatch(size, block.content); if (patch) adapter.updateBlock(block, patch);
          }} />}
        {/* One at its own size keeps its alignment choice even as wide as its column (a 1600px link or
            block API upload); one uploaded in the page that wide has none, nor "맞춤" in its menu
            (imageAlignPlaces).
            They fold to "⋯" by its block's room, or by its own width where its upload drew it narrower (useMediaToolsFold). */}
        <ImageBlockTools adapter={adapter} block={block} align={chosenAlign} canAlign={places.tools} foldRoom={!ownSize && !imageWidth && !box ? "frame" : "block"} />
      </> : null}
    </div></figure>;
}

/**
 * The address a player plays. A file's signed address changes every few
 * minutes, and a new src starts a video over, stopped (a video
 * went back to 0:00 as it played). So a player keeps the address it has; only
 * when that one is refused, by then expired, does it take the newest and go on
 * from where it was.
 */
function usePlayerSource(identity: string, url: string) {
  const [held, setHeld] = useState({ identity, url });
  if (held.identity !== identity || (!held.url && url)) setHeld({ identity, url });
  const source = held.identity === identity && held.url ? held.url : url;
  const playing = useRef(false);
  const resume = useRef<{ time: number; playing: boolean } | null>(null);
  return {
    source,
    newer: Boolean(url) && url !== source,
    /** Goes on from the newest address, if there is one newer than the refused one. */
    recover(player: HTMLMediaElement) {
      if (!url || url === source) return false;
      resume.current = { time: player.currentTime, playing: playing.current };
      setHeld({ identity, url });
      return true;
    },
    events: {
      onPlay: () => { playing.current = true; },
      onPause: () => { playing.current = false; },
      onLoadedMetadata: (event: SyntheticEvent<HTMLMediaElement>) => {
        const was = resume.current;
        resume.current = null;
        if (!was) return;
        event.currentTarget.currentTime = was.time;
        if (was.playing) void event.currentTarget.play().catch(() => {});
      },
    },
  };
}

/**
 * An audio file that will not play says so under its player, naming its
 * kind ("이 오디오 형식(mp3)은…",
 * "(알 수 없음)" for "mailto:…"), then what to do: replace it, or open the
 * original where there is one to open.
 */
function audioFormatFailure(extension: string, original: boolean) {
  return blockItemText(original ? "media.audioFormatUnplayable" : "media.audioFormatUnplayableNoOriginal",
    { extension: extension || blockItemText("media.unknownFormat") });
}

export function MediaBlock({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  const { managed, url: latestUrl, away } = useMediaBlockUrl(block);
  // A video's kept address that opens nothing is framed as a page that will
  // not open ("mailto:…" in a 4:3 web page frame, 704 × 528), as an embed's
  // is (unopenedFrameAddress).
  const unopenedVideo = block.type === "video" && !managed && !latestUrl ? unopenedFrameAddress(storedMediaAddress(block)) : "";
  const shownUrl = useForPlayer(latestUrl || unopenedVideo);
  const playerSource = usePlayerSource(managed ? String(block.content.fileId ?? "") : shownUrl, shownUrl);
  const url = playerSource.source;
  const fileActions = useBlockFileActions(block, adapter.session);
  // "format" when the browser cannot play the kind of file, "away" while the server that has it is, "load" for any other failure.
  const [playbackError, setPlaybackError] = useState<false | "format" | "load" | "away">(false);
  const [started, setStarted] = useState(false);
  // Whether the video's own shape has come (MediaBlock's player, EditorMediaBlocks.module.css).
  const [shaped, setShaped] = useState(false);
  const playbackErrorId = useId();
  const video = block.type === "video";
  const playerFigureRef = useRef<HTMLElement>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const audioRef = useRef<HTMLAudioElement>(null);
  const [draggedWidth, setDraggedWidth] = useState<number | null>(null);
  const storedWidth = useKeptFrameShare(playerFigureRef, block.content, video ? "video" : "audio", video ? PICTURE_MOST : 100);
  // A pressed video keeps its picture clear until the pointer comes back to it.
  const [pressed, setPressed] = useState(false);
  // An iPhone or iPad draws the video's bar before it plays (useAppleVideoHold).
  const hold = useAppleVideoHold();
  useCaptionUnder(playerFigureRef, url);
  const streamedShape = useStreamedVideoShape(adapter, block, video && !managed && Boolean(url && streamingVideoEmbed(url)));
  const shownFile = managed ? String(block.content.fileId ?? "") : url;
  // An uploaded video shows a still from about its first second before it plays (videoPoster).
  const poster = useVideoPoster({ fileId: managed && video ? shownFile : "", url, session: adapter.session, editable: !adapter.readOnly });
  useEffect(() => { setPlaybackError(false); setStarted(false); setShaped(false); }, [shownFile]);
  // A refusal that came before the next address did: it goes on when that comes.
  useEffect(() => {
    const element = videoRef.current ?? audioRef.current;
    if (playbackError && playerSource.newer && element && playerSource.recover(element)) setPlaybackError(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [playbackError, playerSource.newer]);
  useEffect(() => playbackError === "away" ? onServerAnswersAgain(() => {
    setPlaybackError(false);
    (videoRef.current ?? audioRef.current)?.load();
  }) : undefined, [playbackError]);
  // Its place held while its address comes, so the page doesn't move under the reader.
  if (managed && !url) return <figure className={video ? styles.videoBlock : styles.audioBlock} contentEditable={false} data-file-source="managed" aria-busy={!away || undefined}>
    <div className={video ? styles.videoFrame : styles.audioFrame}>
      {video ? <div className={styles.videoPlayer} data-shape="unknown" /> : <div className={styles.audioPlaceholder} />}
      {away ? <ShowsWhenConnected opens={!video} /> : null}
    </div>
  </figure>;
  // An audio's address kept that opens nothing can't play, its player saying
  // so ("mailto:…": its kind unknown; an http one's named by its end:
  // "https://exa mple.com/a.mp3", mp3); there is no original to open.
  // The desktop app draws its own player (.audioPlayer).
  const appPlayer = desktopBackgroundAvailable() && !touchScreen();
  const unopenedAudio = !url && !managed ? storedMediaAddress(block) : "";
  if (unopenedAudio) {
    return <figure className={styles.audioBlock} contentEditable={false} data-file-source="external">
      <div className={styles.audioFrame} data-playback-error="true">
        <audio className={styles.audioPlayer} controls preload="none" data-app-player={appPlayer ? "" : undefined} />
        <div className={styles.mediaPlaybackError} role="alert">
          {audioFormatFailure(/^https?:/iu.test(unopenedAudio) ? mediaExtension(unopenedAudio, undefined) : "", false)}</div>
      </div>
    </figure>;
  }
  if (!url) {
    if (adapter.readOnly) return <BlockEmptyRow name={video ? "video" : "audio"} label={missingFileRow(block) ?? emptyText(video ? "video" : "audio").row}
      icon={emptyRowMark(video ? "video" : "audio")} />;
    return <MediaUploadForm adapter={adapter} block={block} kind={video ? "video" : "audio"} accept={video ? "video/*" : ""}
      icon={emptyRowMark(video ? "video" : "audio")} initialLink={url} row={missingFileRow(block)}
      onLink={(value) => giveMediaLink(adapter, block, value)} />;
  }
  // A video from a streaming site plays in that site's player; a link that is
  // no video file (linkPlaysAsVideo), nor a picture's, a sound's or a PDF's
  // (videoLinkDrawnKind), shows its page in a 4:3 frame (704×528).
  const streamed = video && !managed ? streamingVideoEmbed(url) : null;
  const webPage = video && !managed && !streamed && !linkPlaysAsVideo(url);
  // A video's first frame is read but no part of an audio file until it plays (preload "metadata" and
  // "none", the audio bar "0:00 / 0:00"); a video plays inline.
  const player = { src: url, controls: true, preload: video ? "metadata" : "none",
    "aria-describedby": playbackError ? playbackErrorId : undefined,
    ...playerSource.events,
    onCanPlay: () => setPlaybackError(false),
    onError: (event: SyntheticEvent<HTMLMediaElement>) => {
      if (playerSource.recover(event.currentTarget)) return;
      // A file that never came reads as one of a kind the browser can't play.
      const kind = event.currentTarget.error?.code === 4 ? "format" : "load";
      void serverWentAway().then((gone) => setPlaybackError(gone ? "away" : kind));
    } } as const;
  const align = fileBlockAlignment(block.content.align, nested);
  // A video spans the column until its sides are dragged in or out, past the column too.
  const width = video ? draggedWidth ?? (storedWidth && storedWidth !== 100 ? storedWidth : undefined) : storedWidth;
  return <figure ref={playerFigureRef} className={video ? styles.videoBlock : styles.audioBlock} contentEditable={false} data-align={align}
    data-file-source={managed ? "managed" : "external"} data-upload-box={video ? uploadedFrameBox(block, managed, width, align) : undefined}
    data-resizing={draggedWidth !== null ? "true" : undefined} {...framePastColumn(width)} style={frameShareStyle(width, video ? "video" : "audio")}>
    <div ref={frameRef} className={video ? styles.videoFrame : styles.audioFrame} data-playback-error={playbackError && playbackError !== "away" ? "true" : undefined}
      data-native-controls={video && !streamed && !webPage && WEBKIT_MEDIA_CONTROLS && !touchScreen() ? "top" : undefined}
      data-pressed={pressed ? "true" : undefined} onPointerLeave={() => setPressed(false)}
      onPointerDown={(event) => { hold.release(); if (event.target === videoRef.current) setPressed(true); }} onKeyDown={hold.release}>
      {streamed ? <SiteFrame className={styles.videoPlayer} src={providerFrameSrc(streamed)} title={blockItemText("media.embeddedVideo")}
        allow={PROVIDER_FRAME_ALLOW} allowFullScreen style={streamedShape ? { aspectRatio: streamedShape } : undefined} />
        : webPage ? <SiteFrame className={styles.videoPlayer} data-web-page src={url} title={blockItemText("media.embeddedVideo")} loading="lazy"
          referrerPolicy={WEB_FRAME_REFERRER} allow={WEB_FRAME_ALLOW} sandbox={webFrameSandbox(url)} />
        : video ? <video ref={videoRef} className={styles.videoPlayer} autoPlay={hold.autoPlay} {...player} playsInline poster={poster || undefined} data-shape={shaped ? undefined : "unknown"}
          onLoadedMetadata={(event) => { playerSource.events.onLoadedMetadata(event); setShaped(event.currentTarget.videoWidth > 0); }}
          onPlay={(event) => { if (hold.stopped(event)) return; playerSource.events.onPlay(); setStarted(true); }} onLoadStart={hold.onLoadStart} />
        : <audio ref={audioRef} className={styles.audioPlayer} {...player} data-app-player={appPlayer ? "" : undefined} />}
      {/* A ring over a video not yet played; none in Firefox, whose own controls draw their play mark there. */}
      {video && !streamed && !webPage && !started && !playbackError && !FIREFOX ? <button type="button" className={styles.videoPlay}
        aria-label={blockItemText("media.play")} onClick={() => void videoRef.current?.play()} /> : null}
      {/* A video that will not play says so on a plate in its frame; one in a format it can't play, with the guide's link under it. */}
      {video && playbackError === "away" ? <ShowsWhenConnected /> : null}
      {video && playbackError && playbackError !== "away" ? <div id={playbackErrorId} className={styles.videoUnplayable} role="alert">
        <span className={styles.videoUnplayableMark} aria-hidden="true"><VideoUnplayableIcon /><WarningCircleIcon /></span>
        <span>{playbackError === "format"
          ? blockItemText("media.videoFormatUnplayable", { extension: mediaExtension(url, block.content.name) || blockItemText("media.unknownFormat") })
          : blockItemText("media.videoLoadFailed")}{playbackError === "format" ? <GuidePlateLink place="video" /> : null}</span>
      </div> : null}
      {!video && playbackError ? <div id={playbackErrorId} className={styles.mediaPlaybackError} data-away={playbackError === "away" || undefined} role={playbackError === "away" ? "status" : "alert"}>
        {playbackError === "away" ? blockItemText("opensWhenConnected") : playbackError === "format" ? audioFormatFailure(mediaExtension(url, block.content.name), true)
          : blockItemText("media.audioPlaybackFailed")}</div> : null}
      {video ? <PictureHandlePlace align={align} /> : null}
      {/* Audio has no tools over its player, whose sound and menu they would cover, nor a reader's open button where its menu has the original (fileActionsInMenu). */}
      {/* A streaming site's player across the column has no fit to set, as a service's own embed; an uploaded video keeps it. */}
      {video && (!adapter.readOnly || adapter.session) ? <ImageBlockTools adapter={adapter} block={block} align={align} mode="video"
        canAlign={!streamed || (width !== undefined && width < 100)} /> : null}
      {/* Side pills on a video: its width alone, the picture keeping its shape. */}
      {video && !adapter.readOnly ? <BlockCornerHandles kind="video" figureRef={playerFigureRef} boxRef={frameRef} grips="sides"
        onSize={(size) => setDraggedWidth(size.width)} onEnd={(size) => {
          setDraggedWidth(null);
          const patch = keptWidthPatch(size, block.content); if (patch) adapter.updateBlock(block, patch);
        }} /> : null}
      {adapter.readOnly && !(video && adapter.session) && !fileActionsInMenu(adapter.readOnly, adapter.session) ? <div className={styles.mediaActions} data-reader-file-actions><button type="button"
        aria-label={blockItemText(video ? "media.openVideo" : "media.openAudio")} onClick={fileActions.open}>{blockItemText("common.open")}</button></div> : null}
      {fileActions.failure ? <span role="alert">{blockItemText(fileActions.failure)}</span> : null}
    </div>
  </figure>;
}

/**
 * WebKit (Safari, the Mac app) draws a video's sound at its top right, where
 * the block's tools sit: they go under it there (in the app).
 * A touch screen's stay at its top over it, 4px in (at 402: the "⋯" 6px
 * down, 6px in).
 */
const WEBKIT_MEDIA_CONTROLS = typeof navigator !== "undefined"
  && /AppleWebKit/u.test(navigator.userAgent) && !/Chrome|Chromium|Edg\//u.test(navigator.userAgent);

/**
 * Firefox draws its own play mark in the middle of a paused video's controls,
 * so no ring is drawn over one there (a touch screen has none anyway).
 */
const FIREFOX = typeof navigator !== "undefined" && /\bFirefox\//u.test(navigator.userAgent);

/**
 * A media file's kind, as its name ends, its letters as written: "webm" for
 * clip.webm, "AVI" for clip.AVI; a link's name is its address's end.
 */
function mediaExtension(url: string, fileName: unknown) {
  try {
    const name = typeof fileName === "string" && fileName ? fileName : new URL(url).pathname.split("/").pop() ?? "";
    const dot = name.lastIndexOf(".");
    return dot > 0 ? name.slice(dot + 1) : "";
  } catch {
    return "";
  }
}

function FileBlock({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const managed = isManagedFileBlock(block);
  const documentApp = useBlockDocumentApp(adapter, block);
  const external = !managed && block.content.source === "external";
  const url = external ? linkedFileAddress(block.content.url) : "";
  // An address kept that opens nothing, as the block API keeps "mailto:…" and
  // the file window any text, spaces alone too, is its name alone.
  const stored = external && typeof block.content.url === "string" ? block.content.url : "";
  if (managed) {
    return <ManagedFileBlock block={block} session={adapter.session} readOnly={adapter.readOnly} documentApp={documentApp}
      pageId={adapter.pageId} workspaceId={adapter.workspaceId}
      onReplace={() => requestEditorBlockCommand(block.id, "mediaReplace")} />;
  }
  if (url || stored) {
    const name = shownFileName(String(block.content.name || (url && new URL(url).pathname.split("/").filter(Boolean).at(-1)) || stored || "")) || blockItemText("file.label");
    return <LinkedFileBlock adapter={adapter} block={block} url={url} name={name} />;
  }
  if (adapter.readOnly) return <BlockEmptyRow name="file" icon={emptyRowMark("file")} label={missingFileRow(block) ?? emptyText("file").row} />;
  return <MediaUploadForm adapter={adapter} block={block} kind="file" accept="" icon={emptyRowMark("file")} row={missingFileRow(block)}
    initialLink={url} linkAsTyped onLink={(typed) => {
      adapter.replaceBlocks([{ ...block, content: typedFileContent(block, typed) }]);
      return "";
    }} />;
}

/** A media block as it draws, or, of one whose screen, picture or file came in turned off, what stands in its place (HeldFrame). */
export function MediaBlockContent({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  if (blockHeld(block)) return <HeldMediaBlock adapter={adapter} block={block} nested={nested} />;
  return <DrawnMediaBlock adapter={adapter} block={block} nested={nested} />;
}

function HeldMediaBlock({ adapter, block, nested }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested: boolean }) {
  const { state, thing, opened } = useHeldBlock(adapter, block);
  if (opened) return <DrawnMediaBlock adapter={opened.adapter} block={opened.block} nested={nested} />;
  return <HeldFrame adapter={adapter} block={block} thing={thing} state={state} />;
}

function DrawnMediaBlock({ adapter, block, nested }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested: boolean }) {
  const job = useBlockUploadJob(block.id, comingFile(block)?.id);
  useTakeFinishedBlockUpload(adapter, block, job);
  useTellComingFile(adapter, block, job);
  // A video or an embed whose link the server read draws as what the link is (linkReadDrawnBlock); a video block
  // linking to a picture, a sound or a PDF otherwise as that kind's block (videoLinkDrawnKind), an embed with no size
  // linking to a sound or a video file as that one (embedLinkDrawnKind). Either stays the kind it is.
  const drawn = useMemo(() => {
    const read = linkReadDrawnBlock(block);
    if (read) return { adapter: keepingBlockType(adapter, block, read.type === "embed" && block.type === "embed"), block: read };
    const kind = videoLinkDrawnKind(block) ?? embedLinkDrawnKind(block);
    return kind ? { adapter: keepingBlockType(adapter, block), block: videoLinkDrawnBlock(block, kind) } : null;
  }, [adapter, block]);
  if (job && blockUploadRunning(job) && sameSource(block, job)) {
    const kind = block.type === "image" || block.type === "video" || block.type === "audio" || block.type === "pdf" ? block.type : "file";
    return <UploadingMedia kind={kind} job={job} />;
  }
  if (drawn?.block.type === "image") return <ImageBlock adapter={drawn.adapter} block={drawn.block} nested={nested} />;
  if (drawn?.block.type === "pdf") return <PdfBlock adapter={drawn.adapter} block={drawn.block} nested={nested} />;
  if (drawn?.block.type === "embed") return embedShowsPdf(drawn.block) ? <PdfEmbed adapter={drawn.adapter} block={drawn.block} nested={nested} />
    : <EmbedBlock adapter={drawn.adapter} block={drawn.block} nested={nested} linkRead />;
  if (drawn) return <MediaBlock adapter={drawn.adapter} block={drawn.block} nested={nested} />;
  if (block.type === "image") return <ImageBlock adapter={adapter} block={block} nested={nested} />;
  if (block.type === "video" || block.type === "audio") return <MediaBlock adapter={adapter} block={block} nested={nested} />;
  if (block.type === "bookmark") return <BookmarkBlock adapter={adapter} block={block} />;
  if (block.type === "link_preview") return <LinkPreviewBlock block={block} />;
  if (block.type === "embed") {
    // An app's block.
    if (block.content.service === "app") return <AppEmbedBlock adapter={adapter} block={block} />;
    if (embedShowsPdf(block)) return <PdfEmbed adapter={adapter} block={block} nested={nested} />;
    // A map site's page no frame draws: its card, as a bookmark's.
    if (!block.content.service && mapPageAlone(block.content.url)) return <BookmarkBlock adapter={adapter} block={block} />;
    // An uploaded HTML file, or an empty "HTML" block.
    if (isManagedFileBlock(block)) {
      return normalizedFileContentType(String(block.content.contentType ?? "")) === sandboxedHtmlContentType
        ? <HtmlEmbedFrame adapter={adapter} block={block} nested={nested} />
        : <ManagedEmbedBlock adapter={adapter} block={block} nested={nested} />;
    }
    return block.content.service === "html"
      ? <HtmlEmbedEmpty adapter={adapter} block={block} />
      : <EmbedBlock adapter={adapter} block={block} nested={nested} />;
  }
  if (block.type === "pdf") return <PdfBlock adapter={adapter} block={block} nested={nested} />;
  return <FileBlock adapter={adapter} block={block} />;
}
