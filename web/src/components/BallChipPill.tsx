import type { BallChip } from '../types/rpl';

const kindStyles: Record<BallChip['kind'], string> = {
  dot: 'bg-slate-200 text-slate-700',
  run: 'bg-emerald-100 text-emerald-800',
  four: 'bg-blue-600 text-white',
  six: 'bg-purple-600 text-white',
  wicket: 'bg-red-600 text-white',
  extra: 'bg-amber-500 text-white',
};

export function BallChipPill({ chip }: { chip: BallChip }) {
  return (
    <span
      title={chip.overLabel ? `Over ${chip.overLabel}` : undefined}
      className={`inline-flex min-w-[28px] items-center justify-center rounded-full px-2 py-0.5 text-xs font-bold tabular-nums ${
        kindStyles[chip.kind] || kindStyles.dot
      }`}
    >
      {chip.chip}
    </span>
  );
}
