export interface ServiceIconFallbackProps {
  name: string;
  seed?: string;
  size?: 'sm' | 'md';
  className?: string;
}

const ACCENT_TOKENS = [
  'var(--ct-accent-primary)',
  'var(--ct-accent-secondary)',
  'var(--ct-accent-tertiary)',
] as const;

function hashString(input: string): number {
  let hash = 0;
  for (let i = 0; i < input.length; i += 1) {
    hash = (hash * 31 + input.charCodeAt(i)) >>> 0;
  }
  return hash;
}

function extractMonogram(name: string): string {
  const parts = name
    .trim()
    .split(/[\s\-_./]+/)
    .filter(Boolean);

  if (parts.length === 0) {
    return 'CT';
  }
  if (parts.length === 1) {
    const word = parts[0] ?? 'CT';
    const internalUpper = word.slice(1).match(/[A-Z]/);
    if (internalUpper && internalUpper[0]) {
      return `${word[0] ?? ''}${internalUpper[0]}`.toUpperCase();
    }
    return word.slice(0, 2).toUpperCase();
  }
  const first = parts[0]?.[0] ?? '';
  const second = parts[1]?.[0] ?? '';
  return `${first}${second}`.toUpperCase() || 'CT';
}

export function ServiceIconFallback({
  name,
  seed,
  size = 'md',
  className = '',
}: ServiceIconFallbackProps) {
  const monogram = extractMonogram(name);
  const accentIndex = hashString(seed ?? name) % ACCENT_TOKENS.length;
  const accentColor = ACCENT_TOKENS[accentIndex] ?? 'var(--ct-accent-primary)';
  const dimensions = size === 'sm' ? 'h-full w-full' : 'h-full w-full';

  return (
    <span
      aria-hidden="true"
      className={`inline-flex shrink-0 items-center justify-center ${dimensions} ${className}`.trim()}
    >
      <svg viewBox="0 0 32 32" width="100%" height="100%" role="img" aria-hidden="true">
        {/* 4-corner L-shaped Swiss architectural registration marks */}
        <path
          d="M2.5 7V2.5H7M25 2.5H29.5V7M29.5 25V29.5H25M7 29.5H2.5V25"
          fill="none"
          stroke={accentColor}
          strokeOpacity="0.55"
          strokeWidth="1.2"
          strokeLinecap="square"
        />
        <text
          x="16"
          y="16.5"
          textAnchor="middle"
          dominantBaseline="central"
          fill={accentColor}
          fontSize="11.5"
          fontWeight="600"
          letterSpacing="0.06em"
          fontFamily="var(--ct-font-mono)"
        >
          {monogram}
        </text>
      </svg>
    </span>
  );
}
