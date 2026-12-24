import { i18next } from "@/i18n";
import { savesPdfFile } from "@/lib/desktopMenuCommands";
import { leafenArchiveFileName, safeLeafenFileStem } from "@/lib/leafenExportDownload";
import {
  saveStreamedResponse,
  type StreamedResponseFileType,
} from "@/lib/nativeArchive";
import { pageMarkdownFileName } from "@/lib/pageMarkdownExportModel";
import {
  PRINT_SCALE_BOUNDS,
  printExportDocument,
  readPrintableExport,
  type PrintPaperFormat,
} from "@/lib/printExportDocument";
import { workspaceExportService } from "@/lib/workspaceExportService";
import type { Page, Session } from "@/types";
import type { PageExportChoice } from "./PageExportDialog";
import { PAGE_EXPORT_SAVE_FAILED } from "./pageExportFailure";
import {
  workspaceExportFormats,
  workspaceExportScopeKinds,
  type WorkspaceExportFormat,
  type WorkspaceExportJob,
  type WorkspaceExportScope,
} from "@/workspaceExportWire.generated";

type NativePageExportContext = {
  session: Session;
  signal?: AbortSignal;
};

type NativePageExportTarget = Pick<Page, "id" | "title" | "workspaceId">;

/**
 * The name an export's file takes from what it holds: its title, or with
 * none "제목 없음", whatever it is, as an export names an untitled page
 * or database and as the export's own files are named
 * (workspace_export_document_paths.go).
 */
function exportFileTitle(target: NativePageExportTarget) {
  return target.title.trim() ? target.title : String(i18next.t("common:labels.untitled"));
}

type NativePageExportService = {
  start(
    session: Session,
    input: {
      workspaceId: string;
      format: WorkspaceExportFormat;
      scope: WorkspaceExportScope;
      options: Record<string, boolean>;
    },
  ): Promise<{ job: WorkspaceExportJob }>;
  wait(
    session: Session,
    workspaceId: string,
    job: WorkspaceExportJob,
    options: { signal: AbortSignal },
  ): Promise<WorkspaceExportJob>;
  download(
    session: Session,
    workspaceId: string,
    jobId: string,
    options: { signal: AbortSignal },
  ): Promise<Response>;
};

type NativePageExportDependencies = {
  service: NativePageExportService;
  saveStreamedResponse: typeof saveStreamedResponse;
  printExportDocument?: typeof printExportDocument;
};

type ExportDescriptor = {
  format: WorkspaceExportFormat;
  options?: Record<string, boolean>;
  scopeKind: typeof workspaceExportScopeKinds.page
    | typeof workspaceExportScopeKinds.database;
};

// The save picker names each type in the screen's language, so each is read when a file is saved.
const markdownFileType = (): StreamedResponseFileType => ({
  description: i18next.t("common:fileTypes.markdown"),
  extensions: [".md"],
  mimeType: "text/markdown",
});

const archiveFileType = (): StreamedResponseFileType => ({
  description: i18next.t("common:fileTypes.leafenArchive"),
  extensions: [".leafen.zip"],
  mimeType: "application/vnd.leafen.archive+zip",
});

const csvFileType = (): StreamedResponseFileType => ({
  description: i18next.t("common:fileTypes.csv"),
  extensions: [".csv"],
  mimeType: "text/csv",
});

const zipFileType = (): StreamedResponseFileType => ({
  description: i18next.t("common:fileTypes.zip"),
  extensions: [".zip"],
  mimeType: "application/zip",
});

/**
 * The file an export of a page or a database is saved as, by what it holds
 * and its format — the one rule for its export window and for the export its
 * inbox notice opens (saveFinishedExport).
 */
function exportFileFor(format: WorkspaceExportFormat, target: NativePageExportTarget): { name: string; type: StreamedResponseFileType } {
  const stem = safeLeafenFileStem(exportFileTitle(target));
  switch (format) {
    case workspaceExportFormats.html: return { name: `${stem}-html.zip`, type: zipFileType() };
    case workspaceExportFormats.markdownCsv: return { name: `${stem}-markdown-csv.zip`, type: zipFileType() };
    case workspaceExportFormats.pageMarkdown:
      return { name: pageMarkdownFileName(exportFileTitle(target), String(i18next.t("common:labels.untitled"))), type: markdownFileType() };
    case workspaceExportFormats.notionMarkdown: return { name: `${stem}-notion.md`, type: markdownFileType() };
    case workspaceExportFormats.databaseCsv: return { name: `${stem}.csv`, type: csvFileType() };
    default: return { name: leafenArchiveFileName(exportFileTitle(target)), type: archiveFileType() };
  }
}

/** The page export dialog's readable formats and their choices. */
export type PageDocumentExportInput = {
  format: "html" | "markdown_csv";
  includeFiles: boolean;
  includeSubpages: boolean;
  createFolders: boolean;
  includeComments: boolean;
  defaultDatabaseViews: boolean;
};

export type PagePrintExportInput = {
  includeFiles: boolean;
  includeSubpages: boolean;
  defaultDatabaseViews: boolean;
  paper: PrintPaperFormat;
  scale: number;
};

function completedExportError(job: WorkspaceExportJob) {
  const message = job.errorCode || "LEAFEN_WORKSPACE_EXPORT_NOT_COMPLETED";
  return Object.assign(new Error(message), {
    code: job.errorCode,
    diagnosticReference: job.diagnosticReference,
  });
}

export function createNativePageExportAdapter(
  dependencies: NativePageExportDependencies = {
    saveStreamedResponse,
    service: workspaceExportService,
  },
) {
  async function runScoped(
    target: NativePageExportTarget,
    context: NativePageExportContext,
    descriptor: Omit<ExportDescriptor, "fileName" | "fileType">,
  ) {
    const signal = context.signal ?? new AbortController().signal;
    signal.throwIfAborted();
    const started = await dependencies.service.start(context.session, {
      workspaceId: target.workspaceId,
      format: descriptor.format,
      scope: { kind: descriptor.scopeKind, targetId: target.id },
      options: descriptor.options ?? { includeFiles: true },
    });
    signal.throwIfAborted();
    const completed = await dependencies.service.wait(
      context.session,
      target.workspaceId,
      started.job,
      { signal },
    );
    signal.throwIfAborted();
    if (completed.status !== "completed") throw completedExportError(completed);
    const response = await dependencies.service.download(
      context.session,
      target.workspaceId,
      completed.id,
      { signal },
    );
    signal.throwIfAborted();
    return { completed, response, signal };
  }

  async function exportScoped(
    target: NativePageExportTarget,
    context: NativePageExportContext,
    descriptor: ExportDescriptor,
  ) {
    const { completed, response, signal } = await runScoped(target, context, descriptor);
    const file = exportFileFor(descriptor.format, target);
    // The server made the file: a save this device refuses says so, not
    // that the export failed (pageExportFailure.ts).
    const saved = await dependencies.saveStreamedResponse(response, file.name, file.type).catch((error: unknown) => {
      if (signal.aborted || (error instanceof DOMException && error.name === "AbortError")) throw error;
      throw Object.assign(new Error("The exported file couldn't be saved on this device.", { cause: error }), {
        code: PAGE_EXPORT_SAVE_FAILED,
      });
    });
    signal.throwIfAborted();
    // A save window closed without saving ends the export as a cancel does,
    // saying nothing was downloaded.
    if (saved === "cancelled") throw new DOMException("The save was canceled.", "AbortError");
    return completed;
  }

  function exportDocument(
    target: NativePageExportTarget,
    input: PageDocumentExportInput,
    context: NativePageExportContext,
    scopeKind: ExportDescriptor["scopeKind"],
  ) {
    return exportScoped(target, context, {
      format: input.format === "html" ? workspaceExportFormats.html : workspaceExportFormats.markdownCsv,
      options: {
        includeFiles: input.includeFiles,
        includeSubpages: input.includeSubpages,
        createFolders: input.createFolders,
        defaultDatabaseViews: input.defaultDatabaseViews,
        ...(input.format === "html" ? { includeComments: input.includeComments } : {}),
      },
      scopeKind,
    });
  }

  return {
    /** HTML or Markdown & CSV: a ZIP of the page, its subpages, databases and files. */
    exportPageDocument(page: NativePageExportTarget, input: PageDocumentExportInput, context: NativePageExportContext) {
      return exportDocument(page, input, context, workspaceExportScopeKinds.page);
    },

    /**
     * A database's HTML or Markdown & CSV: its CSV (and its "_all" CSV), or its table's HTML and CSV,
     * its row pages with subpages. The target is its data source.
     */
    exportDatabaseDocument(database: NativePageExportTarget, input: PageDocumentExportInput, context: NativePageExportContext) {
      return exportDocument(database, input, context, workspaceExportScopeKinds.database);
    },

    /** PDF: prints the page's printable export, or a database's, through the browser; the Mac app saves it as a file named by its title. */
    async printPage(
      page: NativePageExportTarget,
      input: PagePrintExportInput,
      context: NativePageExportContext,
      scopeKind: typeof workspaceExportScopeKinds.page | typeof workspaceExportScopeKinds.database = workspaceExportScopeKinds.page,
    ) {
      const { completed, response, signal } = await runScoped(page, context, {
        format: workspaceExportFormats.printHtml,
        options: {
          includeFiles: input.includeFiles,
          includeSubpages: input.includeSubpages,
          defaultDatabaseViews: input.defaultDatabaseViews,
        },
        scopeKind,
      });
      const html = await readPrintableExport(response);
      signal.throwIfAborted();
      await (dependencies.printExportDocument ?? printExportDocument)(html, {
        paper: input.paper, scale: input.scale, signal, fileName: `${safeLeafenFileStem(exportFileTitle(page))}.pdf`,
      });
      return completed;
    },

    exportPageAsMarkdown(page: NativePageExportTarget, context: NativePageExportContext) {
      return exportScoped(page, context, {
        format: workspaceExportFormats.pageMarkdown,
        scopeKind: workspaceExportScopeKinds.page,
      });
    },

    exportPageAsNotionMarkdown(page: NativePageExportTarget, context: NativePageExportContext) {
      return exportScoped(page, context, {
        format: workspaceExportFormats.notionMarkdown,
        scopeKind: workspaceExportScopeKinds.page,
      });
    },

    exportPageAsNativeArchive(page: NativePageExportTarget, context: NativePageExportContext, withOutside = false) {
      return exportScoped(page, context, {
        format: workspaceExportFormats.pageNativeArchive,
        options: { includeFiles: true, ...(withOutside ? { includeLinkedDatabases: true } : {}) },
        scopeKind: workspaceExportScopeKinds.page,
      });
    },

    /** A database's Leafen archive: the database alone, which comes back as a full-page database. */
    exportDatabaseAsNativeArchive(database: NativePageExportTarget, context: NativePageExportContext, withOutside = false) {
      return exportScoped(database, context, {
        format: workspaceExportFormats.pageNativeArchive,
        options: { includeFiles: true, ...(withOutside ? { includeLinkedDatabases: true } : {}) },
        scopeKind: workspaceExportScopeKinds.database,
      });
    },

    exportDatabaseAsCsv(database: NativePageExportTarget, context: NativePageExportContext) {
      return exportScoped(database, context, {
        format: workspaceExportFormats.databaseCsv,
        scopeKind: workspaceExportScopeKinds.database,
      });
    },
  };
}

/** The database a page's screen shows, and whether it goes out as that database in every format: an inline one opened on its own, or a linked one. */
export type MenuExportDatabase = NativePageExportTarget & { inline: boolean };

/**
 * Exports what the page menu's screen shows, in the format chosen: an inline
 * database opened on its own is its database in every format, and so is a
 * linked database, opened alone or as a full page, whose database is its
 * source, named after it; a database
 * page's HTML and Markdown & CSV are its database's, and a full-page database's PDF and archive its page's, which
 * holds only the database.
 */
export async function exportMenuChoice(
  page: NativePageExportTarget, shown: MenuExportDatabase | null, choice: PageExportChoice, context: NativePageExportContext,
) {
  const database = shown && (shown.inline || (choice.format !== "pdf" && choice.format !== "leafen_archive"))
    ? { id: shown.id, title: shown.title, workspaceId: shown.workspaceId } : null;
  if (choice.format === "leafen_archive") {
    if (database) await nativePageExportAdapter.exportDatabaseAsNativeArchive(database, context, choice.withOutside);
    else await nativePageExportAdapter.exportPageAsNativeArchive(page, context, choice.withOutside);
  } else if (choice.format === "pdf") {
    await nativePageExportAdapter.printPage(database ?? page, choice, context,
      database ? workspaceExportScopeKinds.database : workspaceExportScopeKinds.page);
  } else if (database) {
    await nativePageExportAdapter.exportDatabaseDocument(database, { ...choice, format: choice.format }, context);
  } else await nativePageExportAdapter.exportPageDocument(page, { ...choice, format: choice.format }, context);
}

const nativePageExportAdapter = createNativePageExportAdapter();

export const exportPageDocument = nativePageExportAdapter.exportPageDocument;
export const printPage = nativePageExportAdapter.printPage;

/**
 * Whether a PDF export opens a print window, which the notice after it says.
 * The Mac app's window saves the file instead, which comes down with no
 * notice.
 */
export const pdfOpensPrintWindow = () => !savesPdfFile();

/**
 * Saves a page's or a database's export that ended away from its window —
 * opened from its inbox notice (FinishedExportDialog) — as that window would
 * have: named by what it holds now, a PDF through the print window (A4 at its
 * full size, as the window opens; the paper chosen then stayed with it).
 */
export async function saveFinishedExport(session: Session, job: WorkspaceExportJob, title: string): Promise<"saved" | "cancelled"> {
  const target = { id: job.scope.targetId, title, workspaceId: job.workspaceId };
  const signal = new AbortController().signal;
  const response = await workspaceExportService.download(session, job.workspaceId, job.id, { signal });
  if (job.format === workspaceExportFormats.printHtml) {
    const html = await readPrintableExport(response);
    await printExportDocument(html, { paper: "A4", scale: PRINT_SCALE_BOUNDS.default, signal,
      fileName: `${safeLeafenFileStem(exportFileTitle(target))}.pdf` });
    return "saved";
  }
  const file = exportFileFor(job.format, target);
  return saveStreamedResponse(response, file.name, file.type);
}
