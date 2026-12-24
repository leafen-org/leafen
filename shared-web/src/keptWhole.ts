/**
 * Puts an answer in one of this browser's caches as it comes, where there is room for it, and says whether it is there:
 * not one that breaks off or comes shorter than it is (`whole`, 0 where that isn't known) — the browser's own copy can be
 * cut short —, which is read from the server next time. `sent` is how many bytes it says it sends.
 */
export async function putWhole(cache: Cache, key: string, answer: Response, { whole, sent = 0 }: { whole: number; sent?: number }): Promise<boolean> {
  try {
    const room = await navigator.storage?.estimate?.().catch(() => undefined);
    // A private window keeps it in memory, with little room: it isn't held there for nothing.
    if (room?.quota !== undefined && room.quota - (room.usage ?? 0) < 2 * Math.max(whole, Number.isFinite(sent) ? sent : 0)) {
      await answer.body?.cancel();
      return false;
    }
    let come = 0;
    const counted = answer.body?.pipeThrough(new TransformStream<Uint8Array, Uint8Array>({
      transform: (part, out) => ((come += part.byteLength), out.enqueue(part)),
      flush: () => {
        if (whole && come !== whole) throw new Error("cut short");
      },
    }));
    await cache.put(key, new Response(counted, { status: answer.status, statusText: answer.statusText, headers: answer.headers }));
    return true;
  } catch {
    return false;
  }
}
