// A sample AUR package for demo mode, shaped like the gateway's answer.
import type { AurView } from '../git/aur';

const patch = (file: string, from: string, to: string) =>
  `diff --git a/${file} b/${file}\n--- a/${file}\n+++ b/${file}\n@@ -1,3 +1,3 @@\n ${file === 'PKGBUILD' ? 'pkgname=website-tools' : 'pkgbase = website-tools'}\n-${from}\n+${to}\n${file === 'PKGBUILD' ? ' pkgrel=1' : ' \tpkgrel = 1'}\n`;

export const lookAur = async (name: string): Promise<AurView> => ({
  name, version: '1.0-1', now: '0.9-1', base: '0'.repeat(40), same: false, problems: [], notes: [], truncated: false, by: 'You <you@example.com>', key: true,
  files: [
    { path: '.SRCINFO', change: 'modified', added: 1, removed: 1, binary: false, patch: patch('.SRCINFO', '\tpkgver = 0.9', '\tpkgver = 1.0') },
    { path: 'PKGBUILD', change: 'modified', added: 1, removed: 1, binary: false, patch: patch('PKGBUILD', 'pkgver=0.9', 'pkgver=1.0') },
  ],
});
