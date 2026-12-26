// What the page can show itself, and how it asks for it. A browser may
// still not know a file's insides (many films are like that), so whatever
// shows one also has to cope with it not working.
import type { Entry } from './files';

export type Media = 'picture' | 'video' | 'audio';
// The gateway keeps the same list (internal/gateway/files_view.go).
export const MEDIA: Record<Media, string> = {
  picture: 'jpg jpeg png gif webp avif bmp svg heic tif tiff',
  video: 'mp4 m4v mov webm mkv ogv',
  audio: 'mp3 m4a m4b aac flac ogg oga opus wav',
};
const extOf = (name: string): string => (name.includes('.') ? name.slice(name.lastIndexOf('.') + 1).toLowerCase() : '');

/** What a file can be shown as here, or ''. */
export function mediaOf(e: Pick<Entry, 'name' | 'type' | 'locked'>): Media | '' {
  if (e.type !== 'file' || e.locked) return '';
  const ext = extOf(e.name);
  return (Object.keys(MEDIA) as Media[]).find((k) => MEDIA[k].split(' ').includes(ext)) ?? '';
}

/** How a file gets its thumbnail: made on the server, the picture itself
 *  (the server can't open that kind, and it is small), a frame the browser
 *  takes from a film, or not at all. */
export type ThumbWay = 'server' | 'itself' | 'frame' | '';
const SMALL = 3e6;
export function thumbWay(e: Pick<Entry, 'name' | 'type' | 'locked' | 'size'>): ThumbWay {
  const kind = mediaOf(e);
  if (kind === 'video') return 'frame';
  if (kind !== 'picture' || !e.size) return '';
  const ext = extOf(e.name);
  if (['jpg', 'jpeg', 'png', 'gif'].includes(ext)) return e.size <= 64 * 2 ** 20 ? 'server' : '';
  return ['webp', 'avif', 'bmp', 'svg'].includes(ext) && e.size <= SMALL ? 'itself' : '';
}

export const viewURL = (path: string, thumb = false): string => '/api/files/view?path=' + encodeURIComponent(path) + (thumb ? '&for=thumb' : '');
export const thumbURL = (path: string, e: Pick<Entry, 'modified' | 'size'>): string =>
  `/api/files/thumb?path=${encodeURIComponent(path)}&v=${Date.parse(e.modified) || 0}-${e.size}`;

/** Runs a few jobs at a time, in order. A job that is no longer wanted when
 *  its turn comes is passed over. */
export function line(most: number) {
  const waiting: (() => void)[] = [];
  let going = 0;
  // Whoever waits longest takes over the place, so nobody slips in between.
  const next = () => { const w = waiting.shift(); if (w) w(); else going--; };
  return async <T>(job: () => Promise<T>, signal: AbortSignal): Promise<T> => {
    if (going >= most) await new Promise<void>((r) => waiting.push(r));
    else going++;
    try {
      signal.throwIfAborted();
      return await job();
    } finally {
      next();
    }
  };
}
