// The Jent release supplies the favicon, ICO and touch icon together.
import { readFileSync } from 'node:fs';

const svg = readFileSync(new URL('../public/favicon.svg', import.meta.url), 'utf8');

export function renderLogoSvg(size = 64) {
  if (!Number.isFinite(size) || size <= 0) throw new RangeError('Expected a positive icon size');
  return svg.replace('width="64" height="64"', 'width="' + size + '" height="' + size + '"');
}
