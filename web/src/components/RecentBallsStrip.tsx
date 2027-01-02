import { useEffect, useRef } from 'react';
import type { BallChip } from '../types/rpl';
import { BallChipPill } from './BallChipPill';

interface Props {
  balls?: BallChip[] | null;
  limit?: number;
  showOverLabels?: boolean;
  animateSeq?: number | null;
}

function overGroupKey(overLabel?: string): string {
  const head = (overLabel || '0').split('.')[0];
  const idx = parseInt(head, 10);
  return Number.isNaN(idx) ? '' : String(idx + 1);
}

export function RecentBallsStrip({ balls, limit = 12, showOverLabels = true, animateSeq }: Props) {
  const scrollerRef = useRef<HTMLDivElement>(null);
  const sliced = (balls || []).slice(-limit);
  const lastSeq = sliced.length > 0 ? sliced[sliced.length - 1].seq : 0;

  useEffect(() => {
    const el = scrollerRef.current;
    if (el) {
      el.scrollLeft = el.scrollWidth;
    }
  }, [lastSeq, sliced.length]);

  if (sliced.length === 0) return null;

  const groups: { over: string; items: BallChip[] }[] = [];
  for (const chip of sliced) {
    const over = overGroupKey(chip.overLabel);
    const prev = groups[groups.length - 1];
    if (prev && prev.over === over) {
      prev.items.push(chip);
    } else {
      groups.push({ over, items: [chip] });
    }
  }

  return (
    <div
      ref={scrollerRef}
      className="no-scrollbar flex max-w-full flex-nowrap items-center gap-2 overflow-x-auto pb-0.5"
    >
      {groups.map((grp, gIdx) => (
        <div key={`${grp.over}-${grp.items[0].seq}`} className="flex shrink-0 items-center gap-1.5">
          {gIdx > 0 && <span className="h-5 w-px bg-slate-300" aria-hidden="true" />}
          {showOverLabels && grp.over && (
            <span className="text-[10px] font-bold uppercase tracking-wide text-slate-400 tabular-nums">
              Ov {grp.over}
            </span>
          )}
          <div className="flex items-center gap-1">
            {grp.items.map((c) => (
              <span key={c.seq} className={animateSeq === c.seq ? 'rpl-chip-pop' : undefined}>
                <BallChipPill chip={c} />
              </span>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
