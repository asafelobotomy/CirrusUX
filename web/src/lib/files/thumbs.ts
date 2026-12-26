// Thumbnails, a few at a time so the rest of the page isn't kept waiting,
// and each made only once while the page is open.
import { line, thumbURL, thumbWay, viewURL } from './media';
import type { Entry } from './files';

const made = new Map<string, string>(); // '' is one that couldn't be made
const KEEP = 600;
const turn = line(3);

function keep(key: string, src: string): void {
  made.set(key, src);
  if (made.size <= KEEP) return;
  const [old, was] = made.entries().next().value!;
  made.delete(old);
  if (was.startsWith('blob:')) URL.revokeObjectURL(was);
}

const once = (el: EventTarget, good: string, ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((ok, fail) => {
    const no = () => { clearTimeout(timer); fail(new Error('no thumbnail')); };
    const timer = setTimeout(no, ms);
    el.addEventListener(good, () => { clearTimeout(timer); ok(); }, { once: true });
    el.addEventListener('error', no, { once: true });
    signal.addEventListener('abort', no, { once: true });
  });

/** A picture from a little way into a film. */
async function frame(src: string, signal: AbortSignal): Promise<string> {
  const v = document.createElement('video');
  v.muted = true;
  v.playsInline = true;
  v.preload = 'auto';
  try {
    const ready = once(v, 'loadeddata', 15_000, signal);
    v.src = src;
    await ready;
    if (!v.videoWidth) throw new Error('no picture');
    if (Number.isFinite(v.duration) && v.duration > 1) {
      const there = once(v, 'seeked', 15_000, signal);
      v.currentTime = Math.min(v.duration / 10, 30);
      await there;
    }
    const by = Math.min(1, 360 / Math.max(v.videoWidth, v.videoHeight));
    const c = document.createElement('canvas');
    c.width = Math.max(1, Math.round(v.videoWidth * by));
    c.height = Math.max(1, Math.round(v.videoHeight * by));
    c.getContext('2d')!.drawImage(v, 0, 0, c.width, c.height);
    const blob = await new Promise<Blob | null>((r) => c.toBlob(r, 'image/jpeg', 0.8));
    if (!blob) throw new Error('no picture');
    return URL.createObjectURL(blob);
  } finally {
    v.removeAttribute('src'); // lets go of the film
    v.load();
  }
}

/** The server didn't answer, which says nothing about the picture. */
class Later extends Error {}

async function picture(src: string, signal: AbortSignal): Promise<string> {
  const r = await fetch(src, { signal });
  if (r.status >= 500) throw new Later();
  if (!r.ok) throw new Error('no thumbnail');
  return URL.createObjectURL(await r.blob());
}

/** A thumbnail's address, or '' if there is none. */
export async function thumb(path: string, e: Entry, signal: AbortSignal): Promise<string> {
  const way = thumbWay(e);
  if (!way) return '';
  const key = `${path}\n${e.modified}\n${e.size}`;
  const had = made.get(key);
  if (had !== undefined) return had;
  try {
    const src = await turn(() => (way === 'server' ? picture(thumbURL(path, e), signal) : way === 'itself' ? picture(viewURL(path, true), signal) : frame(viewURL(path, true), signal)), signal);
    keep(key, src);
    return src;
  } catch (x) {
    if (!signal.aborted && !(x instanceof Later)) keep(key, '');
    return '';
  }
}
