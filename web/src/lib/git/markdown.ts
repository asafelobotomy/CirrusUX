// A README's Markdown as plain data for Markdown.svelte to draw. Nothing in
// it becomes HTML: tags stay as text, pictures become their description,
// and only web addresses and files in the repository become links. No
// imports, so the unit tests run it.

export type Inline =
  | { kind: 'text' | 'code' | 'strong' | 'em'; text: string }
  | { kind: 'link'; text: string; href: string }
  | { kind: 'file'; text: string; path: string };
export interface Item { depth: number; mark: string; done?: boolean; text: Inline[] }
export type Block =
  | { kind: 'heading'; level: number; text: Inline[] }
  | { kind: 'para' | 'quote'; text: Inline[] }
  | { kind: 'code'; text: string }
  | { kind: 'list'; items: Item[] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { kind: 'rule' };

// A link's words are at most 1000 characters, so that a file full of "["
// isn't read to its end from each one.
const INLINE = /(`+)(.+?)\1(?!`)|!\[([^\]]{0,1000})\]\([^)\s]*(?:\s+"[^"]*")?\)|\[([^\]]{1,1000})\]\(([^)\s]+)(?:\s+"[^"]*")?\)|<(https?:\/\/[^\s<>]+)>|(https?:\/\/[^\s<>()]+[^\s<>().,;:!?'"])|\*\*(.+?)\*\*|(?<![\w*])\*([^*\s](?:[^*]*[^*\s])?)\*(?![\w*])|(?<!\w)_([^_\s](?:[^_]*[^_\s])?)_(?!\w)/g;

/** A link's file in the repository, from the folder the README is in; null for one that leaves it. */
export function filePath(link: string, folder: string): string | null {
  const clean = link.split(/[?#]/)[0];
  if (!clean || /^[a-z][a-z0-9+.-]*:/i.test(clean) || clean.startsWith('//')) return null;
  const out = clean.startsWith('/') || !folder ? [] : folder.split('/');
  for (const part of clean.split('/')) {
    if (part === '' || part === '.') continue;
    if (part !== '..') out.push(part);
    else if (out.pop() === undefined) return null;
  }
  try {
    return decodeURIComponent(out.join('/'));
  } catch {
    return null;
  }
}

export function inline(s: string, folder = ''): Inline[] {
  const out: Inline[] = [];
  let at = 0;
  const text = (t: string) => t && out.push({ kind: 'text', text: t });
  for (const m of s.matchAll(INLINE)) {
    text(s.slice(at, m.index));
    at = m.index + m[0].length;
    if (m[2] !== undefined) out.push({ kind: 'code', text: m[2].trim() });
    else if (m[3] !== undefined) text(m[3]);
    else if (m[4] !== undefined) {
      const label = m[4].replace(/[`*]/g, '').replace(/!\[([^\]]*)$/, '$1');
      const path = filePath(m[5], folder);
      if (/^https?:\/\//i.test(m[5])) out.push({ kind: 'link', text: label, href: m[5] });
      else if (path) out.push({ kind: 'file', text: label, path });
      else text(label);
    } else if (m[6] ?? m[7]) out.push({ kind: 'link', text: m[6] ?? m[7], href: m[6] ?? m[7] });
    else if (m[8] !== undefined) out.push({ kind: 'strong', text: m[8].replace(/`/g, '') });
    else out.push({ kind: 'em', text: (m[9] ?? m[10]).replace(/`/g, '') });
  }
  text(s.slice(at));
  return out;
}

const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$/;
const HEAD = /^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/;
const FENCE = /^ {0,3}(```+|~~~+)/;
const RULE = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/;
const cells = (l: string) => l.trim().replace(/^\||\|$/g, '').split('|').map((c) => c.trim());

/** Reads a Markdown file into blocks. folder is where it sits, for its links. */
export function markdown(src: string, folder = ''): Block[] {
  const lines = src.replace(/\r\n?/g, '\n').replace(/<!--[\s\S]*?-->/g, '').split('\n');
  const out: Block[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length) out.push({ kind: 'para', text: inline(para.join(' '), folder) });
    para = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    const fence = FENCE.exec(l);
    if (fence) {
      flush();
      const body: string[] = [];
      while (++i < lines.length && !lines[i].trimStart().startsWith(fence[1])) body.push(lines[i]);
      out.push({ kind: 'code', text: body.join('\n') });
      continue;
    }
    const head = HEAD.exec(l);
    if (head) {
      flush();
      out.push({ kind: 'heading', level: head[1].length, text: inline(head[2], folder) });
      continue;
    }
    // A line of = or - under text makes it a heading.
    if (para.length === 1 && /^ {0,3}(=+|-{2,})\s*$/.test(l)) {
      out.push({ kind: 'heading', level: l.trim()[0] === '=' ? 1 : 2, text: inline(para[0], folder) });
      para = [];
      continue;
    }
    if (RULE.test(l)) {
      flush();
      out.push({ kind: 'rule' });
      continue;
    }
    if (l.includes('|') && /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$/.test(lines[i + 1] ?? '')) {
      flush();
      const width = cells(l).length;
      const rows: Inline[][][] = [];
      const headRow = cells(l).map((c) => inline(c, folder));
      for (i += 2; i < lines.length && lines[i].includes('|'); i++) rows.push(Array.from({ length: width }, (_, n) => inline(cells(lines[i])[n] ?? '', folder)));
      i--;
      out.push({ kind: 'table', head: headRow, rows });
      continue;
    }
    if (ITEM.test(l) && (!para.length || /^\s*([-*+]|1[.)])\s/.test(l))) {
      flush();
      const raw: { depth: number; mark: string; text: string }[] = [];
      for (; i < lines.length; i++) {
        const m = ITEM.exec(lines[i]);
        if (m) raw.push({ depth: Math.min(4, Math.floor(m[1].replace(/\t/g, '    ').length / 2)), mark: /\d/.test(m[2]) ? m[2].replace(')', '.') : '•', text: m[3] });
        else if (lines[i].trim() && /^\s/.test(lines[i]) && !FENCE.test(lines[i])) raw.at(-1)!.text += ' ' + lines[i].trim();
        else if (lines[i].trim() || !ITEM.test(lines[i + 1] ?? '')) break;
      }
      i--;
      out.push({ kind: 'list', items: raw.map((r) => {
        const box = /^\[([ xX])\]\s+(.*)$/.exec(r.text);
        return { depth: r.depth, mark: r.mark, ...(box ? { done: box[1] !== ' ' } : {}), text: inline(box ? box[2] : r.text, folder) };
      }) });
      continue;
    }
    if (/^ {0,3}>/.test(l)) {
      flush();
      const q: string[] = [];
      for (; i < lines.length && /^ {0,3}>/.test(lines[i]); i++) q.push(lines[i].replace(/^ {0,3}> ?/, '').trim());
      i--;
      out.push({ kind: 'quote', text: inline(q.filter(Boolean).join(' '), folder) });
      continue;
    }
    if (!l.trim()) flush();
    else para.push(l.trim());
  }
  flush();
  return out;
}
