import { cn } from "@/lib/utils";
import { smoothPath } from "@/lib/insights";

// Small SVG charts in the Jobira palette. Every chart takes real numbers and
// an aria-label that says what it shows; none of them invent data.

export type ChartSeries = { name: string; colour: string; points: number[] };

// The top of the y axis: four steps of 1, 2 or 5 x 10^n that cover the peak.
function niceMax(peak: number) {
  if (peak <= 4) return 4;
  const rawStep = peak / 4;
  const power = Math.pow(10, Math.floor(Math.log10(rawStep)));
  const step = [1, 2, 5, 10].map((m) => m * power).find((candidate) => candidate >= rawStep) ?? rawStep;
  return step * 4;
}

const W = 640;
const PAD = { left: 34, right: 10, top: 12, bottom: 28 };

function Axes({ height, yMax, labels, x, tickEvery }: { height: number; yMax: number; labels: string[]; x: (i: number) => number; tickEvery: number }) {
  const innerH = height - PAD.top - PAD.bottom;
  const y = (value: number) => PAD.top + innerH - (value / yMax) * innerH;
  return (
    <>
      {[0, yMax / 2, yMax].map((value) => (
        <g key={value}>
          <line x1={PAD.left} x2={W - PAD.right} y1={y(value)} y2={y(value)} stroke="var(--border)" strokeDasharray={value === 0 ? undefined : "3 4"} />
          <text x={PAD.left - 8} y={y(value) + 4} textAnchor="end" fontSize="13" fill="var(--muted-foreground)">
            {Number.isInteger(value) ? value : value.toFixed(1)}
          </text>
        </g>
      ))}
      {labels.map((label, index) =>
        index % tickEvery === 0 || index === labels.length - 1 ? (
          <text key={`${label}-${index}`} x={x(index)} y={height - 6} textAnchor="middle" fontSize="13" fill="var(--muted-foreground)">
            {label}
          </text>
        ) : null,
      )}
    </>
  );
}

export function LineChart({ labels, series, height = 230, ariaLabel, area = true }: { labels: string[]; series: ChartSeries[]; height?: number; ariaLabel: string; area?: boolean }) {
  const innerW = W - PAD.left - PAD.right;
  const innerH = height - PAD.top - PAD.bottom;
  const yMax = niceMax(Math.max(1, ...series.flatMap((s) => s.points)));
  const x = (index: number) => PAD.left + (labels.length <= 1 ? innerW / 2 : (index / (labels.length - 1)) * innerW);
  const y = (value: number) => PAD.top + innerH - (value / yMax) * innerH;
  const tickEvery = Math.max(1, Math.round(labels.length / 6));

  return (
    <svg viewBox={`0 0 ${W} ${height}`} className="h-auto max-h-80 w-full" role="img" aria-label={ariaLabel}>
      <Axes height={height} yMax={yMax} labels={labels} x={x} tickEvery={tickEvery} />
      {series.map((s) => {
        const points = s.points.map((value, index) => [x(index), y(value)] as [number, number]);
        if (points.length === 0) return null;
        const line = smoothPath(points);
        return (
          <g key={s.name}>
            {area && <path d={`${line} L${points[points.length - 1][0]},${y(0)} L${points[0][0]},${y(0)} Z`} fill={s.colour} opacity={0.08} />}
            <path d={line} fill="none" stroke={s.colour} strokeWidth={2.5} strokeLinecap="round" className="chart-line" />
            {points.length <= 12 && points.map(([px, py], index) => <circle key={index} cx={px} cy={py} r={3.5} fill={s.colour} />)}
          </g>
        );
      })}
    </svg>
  );
}

export function BarChart({ labels, series, height = 230, ariaLabel }: { labels: string[]; series: ChartSeries[]; height?: number; ariaLabel: string }) {
  const innerW = W - PAD.left - PAD.right;
  const innerH = height - PAD.top - PAD.bottom;
  const yMax = niceMax(Math.max(1, ...series.flatMap((s) => s.points)));
  const slot = innerW / Math.max(1, labels.length);
  const x = (index: number) => PAD.left + slot * index + slot / 2;
  const barW = Math.min(22, (slot * 0.7) / Math.max(1, series.length));

  return (
    <svg viewBox={`0 0 ${W} ${height}`} className="h-auto max-h-80 w-full" role="img" aria-label={ariaLabel}>
      <Axes height={height} yMax={yMax} labels={labels} x={x} tickEvery={1} />
      {labels.map((label, index) =>
        series.map((s, seriesIndex) => {
          const value = s.points[index] ?? 0;
          const h = (value / yMax) * innerH;
          const left = x(index) - (barW * series.length) / 2 + seriesIndex * barW;
          return (
            <rect
              key={`${label}-${s.name}`}
              x={left + 1}
              y={PAD.top + innerH - h}
              width={barW - 2}
              height={h}
              rx={3}
              fill={s.colour}
              className="chart-bar"
              style={{ animationDelay: `${index * 40}ms` }}
            >
              <title>{`${label} · ${s.name}: ${value}`}</title>
            </rect>
          );
        }),
      )}
    </svg>
  );
}

export function ChartLegend({ series, className }: { series: { name: string; colour: string; value?: string | number }[]; className?: string }) {
  return (
    <ul className={cn("flex flex-wrap gap-x-4 gap-y-1.5 text-xs", className)}>
      {series.map((s) => (
        <li key={s.name} className="flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full" style={{ background: s.colour }} aria-hidden="true" />
          {s.name}
          {s.value !== undefined && <span className="text-muted-foreground">({s.value})</span>}
        </li>
      ))}
    </ul>
  );
}

// A donut with the total in the middle and a legend with percentages.
export function DonutChart({ items, centreLabel, ariaLabel }: { items: { name: string; value: number; colour: string }[]; centreLabel: string; ariaLabel: string }) {
  const total = items.reduce((sum, item) => sum + item.value, 0);
  const r = 52;
  const c = 2 * Math.PI * r;
  let offset = 0;

  return (
    <div className="flex flex-col items-center gap-5 sm:flex-row">
      <svg viewBox="0 0 140 140" className="h-36 w-36 shrink-0" role="img" aria-label={ariaLabel}>
        <circle cx="70" cy="70" r={r} fill="none" stroke="var(--muted)" strokeWidth="18" />
        {total > 0 &&
          items.map((item) => {
            const length = (item.value / total) * c;
            const segment = (
              <circle
                key={item.name}
                cx="70"
                cy="70"
                r={r}
                fill="none"
                stroke={item.colour}
                strokeWidth="18"
                strokeDasharray={`${Math.max(0, length - 1.5)} ${c}`}
                strokeDashoffset={-offset}
                transform="rotate(-90 70 70)"
              />
            );
            offset += length;
            return segment;
          })}
        <text x="70" y="68" textAnchor="middle" fontSize="26" fontWeight="600" fill="var(--foreground)" className="font-display">
          {total}
        </text>
        <text x="70" y="88" textAnchor="middle" fontSize="11" fill="var(--muted-foreground)">
          {centreLabel}
        </text>
      </svg>
      <ul className="w-full space-y-2 text-sm">
        {items.map((item) => (
          <li key={item.name} className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: item.colour }} aria-hidden="true" />
            <span className="min-w-0 flex-1 truncate">{item.name}</span>
            <span className="font-semibold">{total > 0 ? Math.round((item.value / total) * 100) : 0}%</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

// Horizontal bars, longest first, with the count (or a formatted value).
export function BarList({ items, colour = "var(--brand-blue)", format = (value: number) => String(value) }: { items: { name: string; value: number }[]; colour?: string; format?: (value: number) => string }) {
  const max = Math.max(1, ...items.map((item) => item.value));
  return (
    <ul className="space-y-3">
      {items.map((item) => (
        <li key={item.name} className="grid grid-cols-[minmax(0,9rem)_1fr_auto] items-center gap-3 text-sm">
          <span className="truncate">{item.name}</span>
          <span className="h-2 overflow-hidden rounded-full bg-muted" aria-hidden="true">
            <span className="block h-full rounded-full" style={{ width: `${(item.value / max) * 100}%`, background: colour }} />
          </span>
          <span className="font-semibold">{format(item.value)}</span>
        </li>
      ))}
    </ul>
  );
}

export function ProgressRing({ value, size = 96, label, colour = "var(--brand-leaf)" }: { value: number; size?: number; label?: string; colour?: string }) {
  const r = 40;
  const c = 2 * Math.PI * r;
  const clamped = Math.max(0, Math.min(100, value));
  return (
    <svg viewBox="0 0 100 100" width={size} height={size} role="img" aria-label={label ?? `${clamped}%`}>
      <circle cx="50" cy="50" r={r} fill="none" stroke="var(--muted)" strokeWidth="9" />
      <circle cx="50" cy="50" r={r} fill="none" stroke={colour} strokeWidth="9" strokeLinecap="round" strokeDasharray={`${(clamped / 100) * c} ${c}`} transform="rotate(-90 50 50)" className="transition-[stroke-dasharray] duration-700" />
      <text x="50" y="56" textAnchor="middle" fontSize="20" fontWeight="700" fill="var(--foreground)">
        {clamped}%
      </text>
    </svg>
  );
}
