import { describe, expect, it } from 'vitest';
import css from '../app.css?raw';

// WCAG AA for the tokens in app.css, in the worst case: glass lying on the
// strongest part of each light field behind it.
type Rgba = [number, number, number, number];

function tokens(block: string): Record<string, Rgba> {
  const out: Record<string, Rgba> = {};
  for (const [, name, value] of block.matchAll(/--([\w-]+):\s*(#[0-9a-f]{6}|rgb\([^)]*\));/g)) {
    if (value!.startsWith('#')) {
      const n = parseInt(value!.slice(1), 16);
      out[name!] = [n >> 16, (n >> 8) & 255, n & 255, 1];
    } else {
      const [r, g, b, a = 1] = value!.match(/[\d.]+/g)!.map(Number);
      out[name!] = [r!, g!, b!, a];
    }
  }
  return out;
}

const over = (top: Rgba, under: Rgba): Rgba => [
  top[0] * top[3] + under[0] * (1 - top[3]),
  top[1] * top[3] + under[1] * (1 - top[3]),
  top[2] * top[3] + under[2] * (1 - top[3]),
  1,
];

function luminance([r, g, b]: Rgba): number {
  const lin = (c: number) =>
    c / 255 <= 0.04045 ? c / 255 / 12.92 : ((c / 255 + 0.055) / 1.055) ** 2.4;
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

function ratio(a: Rgba, b: Rgba): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi! + 0.05) / (lo! + 0.05);
}

const light = tokens(
  css.slice(css.indexOf(':root {'), css.indexOf('@media (prefers-color-scheme: dark)')),
);
const dark = tokens(
  css.slice(css.indexOf(":root[data-theme='dark'] {"), css.indexOf('@layer base')),
);

describe.each([
  ['light', light],
  ['dark', dark],
])('%s theme contrast', (_, t) => {
  const behind = ['bg', 'aura-1', 'aura-2', 'aura-3'].map((k) => t[k]!);
  const glass = behind.map((b) => over(t['glass']!, b));
  const dialog = behind.map((b) => over(t['glass-strong']!, b));
  const surfaces = [t['surface']!, ...behind.slice(0, 1), ...glass, ...dialog];

  const check = (fg: string, backgrounds: Rgba[], min: number) => {
    const worst = Math.min(...backgrounds.map((bg) => ratio(over(t[fg]!, bg), bg)));
    expect(worst, `${fg}: ${worst.toFixed(2)}`).toBeGreaterThanOrEqual(min);
  };

  it('text is readable', () => {
    for (const fg of ['text', 'muted', 'accent', 'upload', 'ok', 'warn', 'bad'])
      check(fg, surfaces, 4.5);
  });
  it('text on fields and soft buttons is readable', () => {
    const filled = [...glass, ...dialog].map((b) => over(t['sunken']!, b));
    for (const fg of ['text', 'muted']) check(fg, filled, 4.5);
  });
  it('button labels are readable', () => {
    check('accent-contrast', [t['accent']!, t['accent-deep']!], 4.5);
  });
  it('field borders and status dots are visible', () => {
    check('line-strong', surfaces, 3);
  });
});
