import type { DeviceKind, Mode } from './types';

export const kinds: { value: DeviceKind; label: string }[] = [
  { value: 'phone', label: 'Handy' },
  { value: 'tablet', label: 'Tablet' },
  { value: 'laptop', label: 'Laptop' },
  { value: 'desktop', label: 'PC' },
  { value: 'other', label: 'Anderes' },
];

export const modes: { value: Mode; label: string; text: string }[] = [
  {
    value: 'full',
    label: 'Alles über den VPN',
    text: 'Das ganze Internet läuft über deinen Server.',
  },
  {
    value: 'vpn_only',
    label: 'Nur Heimnetz von Threadgate',
    text: 'Nur das VPN-Netz. Alles andere geht den normalen Weg.',
  },
];

/** "1.1.1.1, 9.9.9.9" becomes a list; the server validates the addresses. */
export const splitList = (value: string) =>
  value
    .split(/[\s,;]+/)
    .map((v) => v.trim())
    .filter(Boolean);

/** Case-insensitive match of every typed word, for the command palette. */
export function matches(label: string, query: string): boolean {
  const text = label.toLocaleLowerCase('de-DE');
  return query
    .toLocaleLowerCase('de-DE')
    .split(/\s+/)
    .every((word) => text.includes(word));
}

/** An SVG as image source. As an <img> it cannot run anything. */
export const svgSource = (svg: string) =>
  `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
