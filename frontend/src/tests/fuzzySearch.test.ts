import { describe, expect, it } from 'vitest';
import { bestFuzzyScore, fuzzyScore } from '../utils/fuzzySearch';

describe('utils/fuzzySearch', () => {
  it('returns 0 for empty queries and null when characters do not match in order', () => {
    expect(fuzzyScore('', 'Penpot')).toBe(0);
    expect(fuzzyScore('   ', 'Penpot')).toBe(0);
    expect(fuzzyScore('xyz', 'Penpot')).toBeNull();
    expect(fuzzyScore('tpp', 'Penpot')).toBeNull();
  });

  it('ranks exact > prefix > word boundary > substring > ordered subsequence', () => {
    const exact = fuzzyScore('penpot', 'Penpot')!;
    const prefix = fuzzyScore('pen', 'Penpot')!;
    const wordBoundary = fuzzyScore('pen', 'My Penpot Studio')!;
    const midSubstring = fuzzyScore('pen', 'OpenVPN')!;
    const subsequence = fuzzyScore('pnp', 'Penpot')!;

    expect(exact).toBeGreaterThan(prefix);
    expect(prefix).toBeGreaterThan(wordBoundary);
    expect(wordBoundary).toBeGreaterThan(midSubstring);
    expect(midSubstring).toBeGreaterThan(subsequence);
    expect(subsequence).toBeGreaterThan(0);
  });

  it('matches case-insensitively across candidate fields with primary field preference', () => {
    const primaryHit = bestFuzzyScore('pen', ['Penpot', 'Design tool']);
    const secondaryHit = bestFuzzyScore('pen', ['Other App', 'Penpot alternative']);

    expect(primaryHit).not.toBeNull();
    expect(secondaryHit).not.toBeNull();
    expect(primaryHit!).toBeGreaterThan(secondaryHit!);
    expect(bestFuzzyScore('pnp', [null, undefined, 'Penpot'])).toBeGreaterThan(0);
    expect(bestFuzzyScore('zzz', ['Penpot', 'Design tool'])).toBeNull();
  });
});
