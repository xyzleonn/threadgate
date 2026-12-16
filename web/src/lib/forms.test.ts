import { describe, expect, it } from 'vitest';
import { matches, splitList, svgSource } from './forms';

describe('forms', () => {
  it('splits address lists', () => {
    expect(splitList(' 10.66.0.1, fdd2::1;9.9.9.9 ')).toEqual(['10.66.0.1', 'fdd2::1', '9.9.9.9']);
    expect(splitList('  ')).toEqual([]);
  });
  it('matches all words in any order', () => {
    expect(matches('Gerät hinzufügen', 'hinz ger')).toBe(true);
    expect(matches('Gerät hinzufügen', 'löschen')).toBe(false);
    expect(matches('Übersicht', '')).toBe(true);
  });
  it('encodes SVG for an image source', () => {
    expect(svgSource('<svg fill="#000"/>')).toBe(
      'data:image/svg+xml;charset=utf-8,%3Csvg%20fill%3D%22%23000%22%2F%3E',
    );
  });
});
