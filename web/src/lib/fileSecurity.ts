import { sandboxedHtmlContentType, sandboxedHtmlExtensions } from "@/fileSecurityPolicy.generated";

// Any file uploads: what the server serves a file as from its
// own origin it decides itself (product_file_served_type.go), so nothing here
// refuses one.

export interface FileTypeDescriptor {
  name?: string;
  type?: string;
}

export function normalizedFileContentType(value: string | undefined) {
  return (value ?? "").split(";", 1)[0].trim().toLowerCase();
}

const SANDBOXED_HTML_EXTENSION_RE = new RegExp(`\\.(?:${sandboxedHtmlExtensions.join("|")})$`, "i");

/** An HTML file the server keeps to open only in a frame with no origin
 * (docs/app-platform.md 14); a build without the app platform keeps it as a
 * plain file. */
export function isSandboxedHtmlFile(file: FileTypeDescriptor) {
  const contentType = normalizedFileContentType(file.type);
  return SANDBOXED_HTML_EXTENSION_RE.test((file.name ?? "").trim())
    && (contentType === sandboxedHtmlContentType || contentType === "" || contentType === "application/octet-stream");
}
