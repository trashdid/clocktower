function isWordBoundary(text: string, index: number): boolean {
  if (index <= 0) {
    return true;
  }
  const prev = text[index - 1] ?? '';
  const curr = text[index] ?? '';
  if (/[\s\-_/.:]/.test(prev)) {
    return true;
  }
  // camelCase boundary: lowercase followed by uppercase
  if (prev >= 'a' && prev <= 'z' && curr >= 'A' && curr <= 'Z') {
    return true;
  }
  return false;
}

/**
 * Lightweight ranked fuzzy scorer.
 * Returns null when query characters do not appear in order within text.
 * Higher scores indicate stronger matches:
 *   exact > prefix > word-boundary/substring > ordered subsequence.
 */
export function fuzzyScore(query: string, text: string): number | null {
  const normalizedQuery = query.trim().toLowerCase();
  if (!normalizedQuery) {
    return 0;
  }

  const trimmedText = text.trim();
  if (!trimmedText) {
    return null;
  }

  const lowerText = trimmedText.toLowerCase();

  if (lowerText === normalizedQuery) {
    return 1000 - Math.min(trimmedText.length, 50);
  }

  if (lowerText.startsWith(normalizedQuery)) {
    return 800 - Math.min(trimmedText.length - normalizedQuery.length, 100);
  }

  const subIndex = lowerText.indexOf(normalizedQuery);
  if (subIndex !== -1) {
    const boundaryBonus = isWordBoundary(trimmedText, subIndex) ? 120 : 0;
    return 520 + boundaryBonus - Math.min(subIndex, 100) - Math.min(trimmedText.length * 0.2, 40);
  }

  // Ordered subsequence scan with bonuses for consecutive chars & word boundaries
  let score = 100;
  let searchPos = 0;
  let lastMatchIdx = -1;
  let consecutive = 0;

  for (let i = 0; i < normalizedQuery.length; i++) {
    const ch = normalizedQuery[i];
    if (!ch) {
      continue;
    }
    const foundIdx = lowerText.indexOf(ch, searchPos);
    if (foundIdx === -1) {
      return null;
    }

    if (lastMatchIdx !== -1 && foundIdx === lastMatchIdx + 1) {
      consecutive += 1;
      score += 24 + Math.min(consecutive * 6, 30);
    } else {
      consecutive = 0;
      const gap = lastMatchIdx === -1 ? foundIdx : foundIdx - lastMatchIdx - 1;
      score -= Math.min(gap * 4, 48);
    }

    if (isWordBoundary(trimmedText, foundIdx)) {
      score += 28;
    }

    lastMatchIdx = foundIdx;
    searchPos = foundIdx + 1;
  }

  // Favor shorter targets when subsequence scores tie
  score -= Math.min(trimmedText.length * 0.25, 30);
  return Math.max(1, Math.round(score));
}

/**
 * Returns the highest fuzzy match score across a list of candidate fields,
 * applying optional weight offsets (e.g. primary title weighted above description).
 */
export function bestFuzzyScore(
  query: string,
  fields: ReadonlyArray<string | null | undefined>,
): number | null {
  const normalizedQuery = query.trim();
  if (!normalizedQuery) {
    return 0;
  }

  let best: number | null = null;
  for (let idx = 0; idx < fields.length; idx++) {
    const field = fields[idx];
    if (!field) {
      continue;
    }
    const rawScore = fuzzyScore(normalizedQuery, field);
    if (rawScore === null) {
      continue;
    }
    // Slight preference for earlier fields (name/label over description/keywords)
    const weighted = rawScore - Math.min(idx * 18, 90);
    if (best === null || weighted > best) {
      best = weighted;
    }
  }
  return best;
}
