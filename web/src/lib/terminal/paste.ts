// What a paste does before it reaches the shell.

/** Pasted text without escape codes: with them, text from a web page could
 *  end the shell's paste mode early and run what follows. */
export function cleanPaste(text: string): string {
  return text.replace(/\r\n/g, '\n').replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\x80-\x9f]/g, '');
}

/** Whether pasting would run something at once. A shell that knows pastes
 *  (bracketed) holds the text until Enter; others run each line. */
export function runsAtOnce(text: string, bracketed: boolean): boolean {
  return !bracketed && /[\r\n]/.test(text);
}

/** What OSC 52 asks to be copied, or null: a question about the clipboard
 *  is never answered, so a program can't read it. */
export function osc52(data: string): string | null {
  const b64 = data.slice(data.indexOf(';') + 1);
  if (!data.includes(';') || b64 === '?' || b64 === '') return null;
  try {
    return new TextDecoder().decode(Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)));
  } catch {
    return null;
  }
}
