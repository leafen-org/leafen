/** Downloads what an editor handed over as a file of the person's. */
export function download(made: Uint8Array | Blob, name: string): void {
  const address = URL.createObjectURL(made instanceof Blob ? made : new Blob([made as BlobPart]));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(address), 60_000);
}
