// What is typed in the terminal goes to the gateway in order. One request
// is in flight at a time; everything typed meanwhile is joined and sent as
// the next one. On a fast link that is a request a key, as before. On a
// slow one a burst of typing or a paste takes a few requests instead of one
// per key queued behind each other.

/** The gateway takes up to 64 KB of input a request; stay well under it. */
export const maxInput = 32 * 1024;

export function inputQueue(post: (body: Uint8Array) => Promise<unknown>, max = maxInput): (chunk: Uint8Array) => void {
  let waiting: Uint8Array[] = [];
  let busy = false;

  const next = (): Uint8Array => {
    let size = 0;
    let n = 0;
    while (n < waiting.length && (n === 0 || size + waiting[n].length <= max)) size += waiting[n++].length;
    const body = new Uint8Array(size);
    let at = 0;
    for (const c of waiting.splice(0, n)) {
      body.set(c, at);
      at += c.length;
    }
    return body;
  };

  const pump = async () => {
    busy = true;
    while (waiting.length) {
      // A failed request loses its keys, as a dropped connection would; the
      // output stream ending is what tells the person.
      await post(next()).catch(() => undefined);
    }
    busy = false;
  };

  return (chunk) => {
    // A paste larger than one request is cut into several.
    for (let i = 0; i < chunk.length; i += max) waiting.push(chunk.subarray(i, i + max));
    if (!busy) void pump();
  };
}
