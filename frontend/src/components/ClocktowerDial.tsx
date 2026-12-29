export interface ClocktowerEmblemProps {
  className?: string;
}

export function ClocktowerEmblem({ className = 'h-[18px] w-[18px]' }: ClocktowerEmblemProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
      className={`shrink-0 ${className}`.trim()}
    >
      <circle cx="12" cy="12" r="9.5" stroke="var(--ct-accent-primary)" strokeWidth="1.5" />
      <line x1="12" y1="2.5" x2="12" y2="5" stroke="var(--ct-accent-primary)" strokeWidth="1.5" />
      <line x1="21.5" y1="12" x2="19" y2="12" stroke="var(--ct-accent-primary)" strokeWidth="1.2" />
      <line x1="12" y1="21.5" x2="12" y2="19" stroke="var(--ct-accent-primary)" strokeWidth="1.2" />
      <line x1="2.5" y1="12" x2="5" y2="12" stroke="var(--ct-accent-primary)" strokeWidth="1.2" />
      <line
        x1="12"
        y1="12"
        x2="12"
        y2="7.2"
        stroke="var(--ct-text-primary)"
        strokeWidth="1.6"
        strokeLinecap="round"
      />
      <line
        x1="12"
        y1="12"
        x2="15.8"
        y2="13.8"
        stroke="var(--ct-accent-secondary)"
        strokeWidth="1.4"
        strokeLinecap="round"
      />
      <circle cx="12" cy="12" r="1.4" fill="var(--ct-accent-secondary)" />
    </svg>
  );
}

interface DialTick {
  index: number;
  x1: number;
  y1: number;
  x2: number;
  y2: number;
  kind: 'cardinal' | 'hour' | 'minute';
}

const DIAL_TICKS: DialTick[] = Array.from({ length: 60 }, (_, index) => {
  const angleRad = ((index * 6 - 90) * Math.PI) / 180;
  const kind: DialTick['kind'] =
    index % 15 === 0 ? 'cardinal' : index % 5 === 0 ? 'hour' : 'minute';
  const outerR = 44.5;
  const innerR = kind === 'cardinal' ? 37.5 : kind === 'hour' ? 39.8 : 42.2;
  const cos = Math.cos(angleRad);
  const sin = Math.sin(angleRad);

  return {
    index,
    x1: Number((50 + innerR * cos).toFixed(2)),
    y1: Number((50 + innerR * sin).toFixed(2)),
    x2: Number((50 + outerR * cos).toFixed(2)),
    y2: Number((50 + outerR * sin).toFixed(2)),
    kind,
  };
});

export interface ChronometerDialProps {
  date: Date;
  className?: string;
}

export function ChronometerDial({ date, className = '' }: ChronometerDialProps) {
  const hours = date.getHours();
  const minutes = date.getMinutes();
  const seconds = date.getSeconds();

  const hourAngle = ((hours % 12) + minutes / 60) * 30;
  const minuteAngle = (minutes + seconds / 60) * 6;
  const secondAngle = seconds * 6;

  return (
    <svg viewBox="0 0 100 100" aria-hidden="true" className={`shrink-0 ${className}`.trim()}>
      <circle
        cx="50"
        cy="50"
        r="47.5"
        fill="var(--ct-bg-canvas)"
        stroke="var(--ct-border-subtle)"
        strokeWidth="1.2"
      />
      <circle
        cx="50"
        cy="50"
        r="34"
        fill="none"
        stroke="var(--ct-border-subtle)"
        strokeWidth="0.6"
        strokeDasharray="1.5 3.5"
      />

      {DIAL_TICKS.map((tick) => (
        <line
          key={tick.index}
          x1={tick.x1}
          y1={tick.y1}
          x2={tick.x2}
          y2={tick.y2}
          stroke={
            tick.kind === 'cardinal'
              ? 'var(--ct-text-secondary)'
              : tick.kind === 'hour'
                ? 'var(--ct-text-muted)'
                : 'var(--ct-border-subtle)'
          }
          strokeWidth={tick.kind === 'cardinal' ? 1.8 : tick.kind === 'hour' ? 1.2 : 0.8}
          strokeLinecap="round"
        />
      ))}

      {/* Hour hand */}
      <line
        x1="50"
        y1="53"
        x2="50"
        y2="27"
        stroke="var(--ct-text-primary)"
        strokeWidth="2.6"
        strokeLinecap="round"
        transform={`rotate(${hourAngle.toFixed(2)} 50 50)`}
      />

      {/* Minute hand */}
      <line
        x1="50"
        y1="54"
        x2="50"
        y2="17"
        stroke="var(--ct-text-secondary)"
        strokeWidth="1.8"
        strokeLinecap="round"
        transform={`rotate(${minuteAngle.toFixed(2)} 50 50)`}
      />

      {/* Signature Burnished Brass second hand with counterweight tail */}
      <g
        className="ct-dial-hand-second"
        style={{
          transformOrigin: '50px 50px',
          transform: `rotate(${secondAngle}deg)`,
        }}
      >
        <line
          x1="50"
          y1="60"
          x2="50"
          y2="14"
          stroke="var(--ct-accent-secondary)"
          strokeWidth="1.2"
          strokeLinecap="round"
        />
      </g>

      {/* Dual center arbor */}
      <circle cx="50" cy="50" r="2.6" fill="var(--ct-accent-secondary)" />
      <circle cx="50" cy="50" r="1.1" fill="var(--ct-bg-canvas)" />
    </svg>
  );
}
