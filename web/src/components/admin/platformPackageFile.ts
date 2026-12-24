// A zip's end record and its directory's entries, as the format lays them out.
const END_RECORD = 0x06054b50;
const DIRECTORY_ENTRY = 0x02014b50;
const PLATFORM_MANIFEST = "leafen-service-app.json";

/**
 * Whether a file is an app on the app platform's package — a zip holding its
 * manifest at the top — rather than a page plugin's: read from the zip's
 * directory at its end, so a large package isn't read whole.
 */
export async function isPlatformPackage(file: Blob): Promise<boolean> {
  const tailSize = Math.min(file.size, 22 + 0xffff);
  const tail = new DataView(await file.slice(file.size - tailSize).arrayBuffer());
  let end = -1;
  for (let at = tail.byteLength - 22; at >= 0; at -= 1) {
    if (tail.getUint32(at, true) === END_RECORD) {
      end = at;
      break;
    }
  }
  if (end < 0) return false;
  const size = tail.getUint32(end + 12, true), offset = tail.getUint32(end + 16, true);
  if (offset + size > file.size) return false;
  const directory = new DataView(await file.slice(offset, offset + size).arrayBuffer());
  const decoder = new TextDecoder();
  for (let at = 0; at + 46 <= directory.byteLength && directory.getUint32(at, true) === DIRECTORY_ENTRY;) {
    const nameLength = directory.getUint16(at + 28, true), extra = directory.getUint16(at + 30, true), comment = directory.getUint16(at + 32, true);
    const name = decoder.decode(new Uint8Array(directory.buffer, directory.byteOffset + at + 46, Math.min(nameLength, directory.byteLength - at - 46)));
    if (name === PLATFORM_MANIFEST) return true;
    at += 46 + nameLength + extra + comment;
  }
  return false;
}
