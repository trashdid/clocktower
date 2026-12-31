// Reject ASCII control characters (0x00-0x1F, 0x7F) to block protocol obfuscation.
// eslint-disable-next-line no-control-regex
const CONTROL_CHARS_RE = /[\u0000-\u001F\u007F]/;

export function safeUrl(raw: string | null | undefined): string | null {
  if (!raw) {
    return null;
  }

  const trimmed = raw.trim();
  if (!trimmed || CONTROL_CHARS_RE.test(trimmed)) {
    return null;
  }

  if (trimmed.startsWith('/')) {
    if (trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
      return null;
    }
    return trimmed;
  }

  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return trimmed;
    }
    return null;
  } catch {
    return null;
  }
}

export function buildContainerLogsUrl(
  template: string | null | undefined,
  container: string | null | undefined,
): string | null {
  if (!template || !container) {
    return null;
  }
  const trimmedTemplate = template.trim();
  const trimmedContainer = container.trim();
  if (!trimmedTemplate || !trimmedContainer) {
    return null;
  }
  const substituted = trimmedTemplate.replaceAll(
    '{container}',
    encodeURIComponent(trimmedContainer),
  );
  return safeUrl(substituted);
}
