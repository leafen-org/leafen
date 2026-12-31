import { type ReactNode, useEffect, useRef, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { ServiceIcon } from "@/icons/leafen";
import { useImageLoadFailure } from "@/lib/imageLoadFailure";
import { blockItemText } from "./blockItemLabels";
import { embedBoxFrameWidth, embedBoxWidth, fileBlockAlignment } from "./blockFileMenuModel";
import { BlockCornerHandles, framePastColumn, frameShareStyle, PictureHandlePlace, type BlockBoxSize } from "./BlockCornerHandles";
import { keptWidthPatch, useKeptFrameShare } from "./frameKeptWidth";
import { BookmarkBlock } from "./BookmarkBlock";
import { BlockEmptyLinkPane, BlockEmptyPopover, BlockEmptyUploadPane, BlockEmptyRow } from "./BlockEmptyPopover";
import { EMBED_DEFAULT_HEIGHT, embedDefaultHeight, embedServiceFrame, embedServiceOf, embedServiceTaking, ownBlockService, serviceWindowText } from "./embedServices";
import { EmbedReaderOriginal } from "./EmbedReaderOriginal";
import { EmbedUnknownLink } from "./EmbedUnknownLink";
import { embedBecomesBookmark } from "./embedMadeBookmark";
import { emptyRowMark } from "./emptyRowMarks";
import { EmbedLoadFailedCard, embedAddressRefused } from "./EmbedLoadFailedCard";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { ImageBlockTools } from "./ImageBlockTools";
import { mapPageAlone } from "./mapPageAlone";
import { SiteFrame } from "./SiteFrame";
import { blockWebAddress, givenWebLink, unopenedFrameAddress } from "./mediaBlockUrl";
import { useMediaBlockUpload } from "./mediaBlockUpload";
import { useMapShortLink } from "./useMapShortLink";
import { useCaptionUnder } from "./mediaCaptionPlace";
import { blockTypeForPastedAssetUrl, embedWindowBlockType, PROVIDER_FRAME_ALLOW, providerEmbedUrl, providerFrameSrc, streamingVideoEmbed,
  WEB_FRAME_ALLOW, WEB_FRAME_REFERRER, webFrameSandbox } from "./mediaEmbeds";
import { readLinkedPicture, useLinkBeingRead } from "./mediaLinkBlock";
import { LinkedPictureFrame, LinkedPictureOwnSize, ownSizeFrameClass, pictureAtOwnSize, useFramedKind } from "./LinkedPictureFrame";
import styles from "./editorStyles.generated.module.css";


/**
 * A link's embed: its page in a frame — no
 * line, the column wide and 320px high until resized by its sides, foot or
 * lower corners, its tools at the top right on hover. Given its address it
 * stays where its line was, nothing after it and no caret.
 * One the block API made, or a picture's address made, has a box of its
 * own instead (embedBoxWidth, readLinkedPicture); a picture's address with
 * no size draws the picture at its own size (pictureAtOwnSize).
 */
export function EmbedBlock({ adapter, block, nested = false, linkRead: readAtMaking = false }: { adapter: NativeEditorGraphAdapter;
  block: GraphBlock; nested?: boolean; /** Its link the server read as the block API or a move made it (linkReadDrawnBlock). */ linkRead?: boolean }) {
  const storedUrl = typeof block.content.url === "string" ? block.content.url : "";
  // A service's embed from "/ 메뉴" is named for its service ("Figma 임베드")
  // and draws its links in its frame.
  const service = embedServiceOf(block);
  // The link stays as given; it draws in its service's frame.
  const player = streamingVideoEmbed(storedUrl);
  // A service's embed draws only its service's links; another it holds — a link preview's window's, one the block
  // API gave — stays its row with "알 수 없는 URL" (a design tool's community file).
  const unknownLink = Boolean(service && storedUrl && !player && !embedServiceFrame(storedUrl, service.id));
  // A map's short link draws the page it leads to, and no frame while the server follows it.
  const mapsPage = useMapShortLink(adapter, block);
  const following = mapsPage === "";
  const given = mapsPage || storedUrl;
  // The height its frame opens at: a map's area goes by it, and sizing the frame leaves the map as it is.
  const [openedHeight] = useState(() => typeof block.content.height === "number" && block.content.height > 0 ? block.content.height : EMBED_DEFAULT_HEIGHT);
  // Its frame opens a web address, one without its scheme over https, never a
  // page of this app (blockWebAddress); words that are no address, which
  // the block API keeps, open as one and fail ("not a url" framed as
  // https://not%20a%20url/).
  const source = player ?? embedServiceFrame(given, service?.id) ?? providerEmbedUrl(given, openedHeight) ?? given;
  const url = unknownLink ? "" : blockWebAddress(source) || unopenedFrameAddress(storedUrl);
  // One whose scheme no frame here loads shows a card instead (embedAddressRefused).
  const refused = Boolean(url) && embedAddressRefused(source);
  // A plain link's frame shows its picture where the address is one, else its page (useFramedKind):
  // one with no file ending is tried as a picture only where its link was read as it was made — by the
  // server, or here, which leaves the box the read gave it (blockWidth) —, and waits while it is read here
  // (useLinkBeingRead).
  const linkRead = readAtMaking || typeof block.content.blockWidth === "number";
  const beingRead = useLinkBeingRead(block.id);
  const framedKind = useFramedKind(url && !refused && !player && !following && source === storedUrl ? url : "", linkRead);
  const framed = beingRead && !linkRead ? undefined : framedKind;
  const [draft, setDraft] = useState(storedUrl);
  // A file chosen in its upload tab, or given to a media block, is uploaded here.
  const { upload, error } = useMediaBlockUpload(adapter, block, "embed");
  const figureRef = useRef<HTMLElement>(null), boxRef = useRef<HTMLDivElement>(null);
  const [dragged, setDragged] = useState<BlockBoxSize | null>(null);
  const storedWidth = useKeptFrameShare(figureRef, block.content, "embed");
  const storedHeight = typeof block.content.height === "number" && block.content.height > 0 ? block.content.height : undefined;
  // Made without a size, an embed spans the column 320px high; some services
  // otherwise (embedDefaultHeight). A video's picture the server read is
  // framed in the picture's shape ("frameShape", linkReadDrawnBlock).
  const shape = typeof block.content.frameShape === "string" && !dragged && !storedHeight ? block.content.frameShape : undefined;
  // A picture's address kept with no size draws the picture at its own size,
  // no wider than its box (pictureAtOwnSize); a drag frames it at the size dragged.
  const ownSize = framed === "picture" && pictureAtOwnSize(url, Boolean(dragged || storedHeight || shape));
  const pictureFailure = useImageLoadFailure(ownSize ? url : "");
  const width = dragged?.width ?? storedWidth,
    height = shape || ownSize ? undefined : dragged?.height ?? storedHeight ?? embedDefaultHeight(service);
  // Made through the block API with no size, it is a box 400 wide, no wider than its column, empty
  // or not (400 × 336 and 400 × 65; a column 337 wide, 337), where
  // its alignment puts it (fileBlockAlignment: centred under the page, at the start in a toggle).
  const box = dragged ? undefined : embedBoxWidth(block);
  const align = fileBlockAlignment(block.content.align, nested);
  // Its handle and wash go by the empty row, 2px in from the place it keeps (BlockEmptyPopover's sides).
  const boxed = (row: ReactNode) => box ? <div style={{ width: embedBoxFrameWidth(box, 6),
    marginInlineStart: align === "left" ? 0 : "auto", marginInlineEnd: align === "right" ? 0 : "auto" }}>
    <div style={{ marginInline: 2 }}><PictureHandlePlace align={align} /></div>{row}</div> : row;

  // Its caption sits under its frame at its width, in its box.
  useCaptionUnder(figureRef, url);
  useEffect(() => {
    if (url) setDraft(storedUrl);
  }, [storedUrl, url]);

  function commitEmbed(value: string) {
    const normalized = givenWebLink(value);
    if (!normalized) return blockItemText("embed.invalidLink");
    // The service the link is, or the one it was made for where that takes its own links alone.
    const target = embedServiceTaking(service, normalized);
    if (embedBecomesBookmark(normalized, target?.id)) {
      adapter.replaceBlocks([{ ...block, type: "bookmark", content: { url: normalized } }]);
      return "";
    }
    // A Loom video becomes a video block, in its video's shape, and a
    // video file's, a picture's, a sound's or a PDF's link that block
    // (embedWindowBlockType: "…/a.ogg" a video, "…/a.mp3" a sound).
    if (target?.id === "loom" && embedServiceFrame(normalized, target.id)) {
      adapter.replaceBlocks([{ ...block, type: "video", content: { url: normalized } }]);
      return "";
    }
    const fileKind = target ? null : embedWindowBlockType(normalized);
    if (fileKind) {
      adapter.replaceBlocks([{ ...block, type: fileKind, content: { url: normalized } }]);
      return "";
    }
    adapter.updateBlock(block, service && target !== service ? { url: normalized, service: undefined } : { url: normalized });
    // An address with no file ending is read as the picture's window reads it: an SVG
    // becomes a picture, another picture keeps an embed of its own size (readLinkedPicture).
    if (!target && !blockTypeForPastedAssetUrl(normalized) && !providerEmbedUrl(normalized)) void readLinkedPicture(adapter, block.id, normalized);
    return "";
  }

  if (mapPageAlone(mapsPage)) return <BookmarkBlock adapter={adapter} block={block} />;
  if (!url) {
    if (adapter.readOnly) return boxed(service
      ? <BlockEmptyRow name="embed" icon={<ServiceIcon service={service.id} name={service.name} size="regular" />}
        label={blockItemText("embed.serviceTitle", { service: service.rowName ?? service.name })} />
      : <BlockEmptyRow name="embed" icon={emptyRowMark("embed")} label={blockItemText("blockEmpty.embed.row")} />);
    const link = ({ placeholder, submit, hint }: { placeholder: string; submit: string; hint?: string }) => (
      <BlockEmptyLinkPane placeholder={placeholder} submit={submit} hint={hint} initial={draft} onLink={commitEmbed} />
    );
    // A service's embed takes only its link; any other starts on a link and
    // may take a file instead: a picture, video, sound or PDF makes its own
    // block, any other file stays an embed of it (uploadBlockType).
    if (service) {
      return boxed(
        <BlockEmptyPopover blockId={block.id} name="embed" label={blockItemText("embed.serviceTitle", { service: service.rowName ?? service.name })}
          icon={<ServiceIcon service={service.id} name={service.name} size="regular" />} phoneTitle={blockItemText("common.embed")}
          variant={unknownLink ? "unknown" : undefined}
          aside={unknownLink ? <EmbedUnknownLink adapter={adapter} blockId={block.id} url={storedUrl} /> : undefined}>
          {() => link(serviceWindowText(service))}
        </BlockEmptyPopover>
      );
    }
    return boxed(
      <BlockEmptyPopover blockId={block.id} name="embed" label={blockItemText("blockEmpty.embed.row")}
        icon={emptyRowMark("embed")} phoneTitle={blockItemText("common.embed")}
        tabs={[{ id: "link", label: blockItemText("blockEmpty.link") }, { id: "upload", label: blockItemText("blockEmpty.upload") }]}
        rowHint={error ? <div className={styles.imageError} role="alert">{error}</div> : null}>
        {(tab) => tab === "link" ? link({ placeholder: blockItemText("blockEmpty.bookmark.placeholder"),
          submit: blockItemText("blockEmpty.embed.submit"), hint: blockItemText("blockEmpty.file.hint") }) : (
          <BlockEmptyUploadPane accept="" choose={blockItemText("blockEmpty.chooseFile")} progress={null}
            onFile={upload} />
        )}
      </BlockEmptyPopover>
    );
  }

  return (
    <figure ref={figureRef} className={styles.embedBlock} contentEditable={false} data-align={align}
      data-sized={width && width < 100 || box ? "true" : undefined} data-resizing={dragged ? "true" : undefined} {...framePastColumn(width)}
      style={width && width !== 100 ? frameShareStyle(width, "embed") : box ? { width: embedBoxFrameWidth(box) } : undefined}>
      <div ref={boxRef} className={`${styles.embedFrame} ${styles.webEmbedFrame}${ownSize ? ` ${ownSizeFrameClass}` : ""}`}
        data-embed-frame="true" data-embed-picture={ownSize ? "own" : undefined} style={{ height, aspectRatio: shape }}>
        <PictureHandlePlace align={align} />
        {/* A video provider's player plays only with its address known and its own storage, as in a video block. */}
        {following ? null
          : refused ? <EmbedLoadFailedCard />
          : player ? <SiteFrame src={providerFrameSrc(player)} title={String(block.content.title ?? url)} loading="lazy"
            allow={PROVIDER_FRAME_ALLOW} allowFullScreen data-embed-iframe="true" />
          : ownSize ? <LinkedPictureOwnSize url={url} session={adapter.session} failure={pictureFailure} />
          : framed === "picture" ? <LinkedPictureFrame url={url} label={String(block.content.title ?? url)} />
          : !framed ? null
          : <SiteFrame src={url} title={String(block.content.title ?? url)} loading="lazy"
            referrerPolicy={WEB_FRAME_REFERRER} allow={`${WEB_FRAME_ALLOW}; clipboard-write`}
            sandbox={webFrameSandbox(url)} data-embed-iframe="true" />}
        {!adapter.readOnly ? <>
          {/* A service's own block shows its fit only once narrower than the column; a plain embed's
              tools keep it across the column (a map and a board without, a drawing with). */}
          {/* A picture at its own size across the column offers no alignment, in a box it does; one that
              will not load has no handles. */}
          <ImageBlockTools adapter={adapter} block={block} mode="web" align={align}
            canAlign={!ownBlockService(block) && !(ownSize && !box) || (width !== undefined && width < 100) || Boolean(box)} />
          {pictureFailure.failed || pictureFailure.away ? null : <BlockCornerHandles kind="embed" figureRef={figureRef} boxRef={boxRef} grips="edges" onSize={setDragged} onEnd={(size) => {
            setDragged(null);
            const patch = keptWidthPatch(size, block.content);
            if (size && (patch || size.height !== storedHeight)) adapter.updateBlock(block, { ...patch, height: size.height });
          }} />}
        </> : <EmbedReaderOriginal href={blockWebAddress(storedUrl)} />}
      </div>
    </figure>
  );
}
