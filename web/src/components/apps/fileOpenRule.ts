import { useTranslation } from "react-i18next";
import { appText } from "@/components/admin/administratorAppsApi";
import { useProductPages } from "@/components/product/productPagesContext";
import { documentKindOf, embedDocumentKind } from "@/lib/documentKinds";
import type { Session } from "@/types";
import { fileOpenersFor, type AppOpenedFile } from "./AppFileOpener";
import { openAppFile } from "./appFileOpening";
import { openDocumentPreview, type DocumentPreviewFile } from "./DocumentPreview";
import { useFileOpenerApps } from "./serviceFileOpeners";

// What pressing a stored file opens, one rule wherever a file is pressed — a
// page's file block, a files property's chips and list (a table's cell, a
// page's property row, a board's, gallery's or list's card, a side peek, a
// phone's sheet) and a comment's files: the document app for its format when
// the person has one and the app may open the file where it is — an app
// installed for it first, then a service's editor (the office's for Word,
// Excel, PowerPoint and Hangul files, serviceFileOpeners.ts) —, else
// Leafen's own preview when it draws the format (a Word, Excel, PowerPoint
// or PDF file, and the kin its engines read), else the place's own way — a
// picture's viewer, a tab that shows what the browser can, or a download.
// A files property opens them as a block does, so a document is read where it is pressed
// rather than landing in a downloads folder.

/** What Leafen's own preview draws a file as; none where it draws nothing (a CSV file opens as before). */
export function filePreviewKind(name: string, contentType: string): DocumentPreviewFile["kind"] | null {
  if (documentKindOf(name, contentType) === "pdf") return "pdf";
  const drawn = embedDocumentKind(name, contentType);
  return drawn && drawn !== "csv" ? drawn : null;
}

/** A document app that opens a file, by its name, and opening the file in it. */
export type FileDocumentApp = { name: string; open: () => void };

/**
 * The document app for a stored file's format, when the person has one and
 * the file has a place an app may open and save it in (appFile: a block's or
 * a files property's file); one app per format opens it, to edit or, without
 * edit access or on a phone, to read.
 */
export function useFileDocumentApp(session: Session | null | undefined, file: { name: string; contentType: string; fileId?: string },
  appFile: (() => AppOpenedFile) | undefined): FileDocumentApp | undefined {
  const reachable = Boolean(session && file.fileId && appFile);
  const usable = useFileOpenerApps(session, reachable);
  const organizationId = useProductPages()?.organizationId;
  const { i18n } = useTranslation();
  if (!reachable || !session || !appFile) return undefined;
  const found = fileOpenersFor(usable.apps, file.name, file.contentType, organizationId)[0];
  if (!found) return undefined;
  return {
    name: appText(found.opener.name, i18n.language) || appText(found.app.name, i18n.language),
    open: () => openAppFile({ session, ...found, file: appFile() }),
  };
}

/** What a press on a file opens by the rule: its app, Leafen's preview, or nothing here (null) — the place's own way. */
export type FileOpening = { way: "app"; appName: string; open: () => void } | { way: "preview"; open: () => void } | null;

/**
 * The rule's order: the document app, else Leafen's preview for a stored
 * file it draws, read signed in as the file block's is (`preview` says how it
 * reads and saves the file and where its block is), else null.
 */
export function fileOpening(app: FileDocumentApp | undefined, file: { name: string; contentType: string; fileId?: string },
  preview: Omit<DocumentPreviewFile, "name" | "kind"> | null): FileOpening {
  if (app) return { way: "app", appName: app.name, open: app.open };
  const kind = file.fileId && preview ? filePreviewKind(file.name, file.contentType) : null;
  return kind && preview ? { way: "preview", open: () => openDocumentPreview({ ...preview, name: file.name, kind }) } : null;
}

/** The rule for a stored file whose place knows all it takes. */
export function useFileOpening({ session, file, appFile, preview }: {
  session: Session | null | undefined;
  file: { name: string; contentType: string; fileId?: string };
  appFile?: () => AppOpenedFile;
  /** How the preview reads and saves the file; null where it isn't offered (signed out). */
  preview: Omit<DocumentPreviewFile, "name" | "kind"> | null;
}): FileOpening {
  return fileOpening(useFileDocumentApp(session, file, appFile), file, preview);
}
