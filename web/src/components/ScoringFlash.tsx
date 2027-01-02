import { useEffect, useRef, useState } from 'react';
import type { MatchLiveSnapshot } from '../types/rpl';

export type FlashType = 'FOUR' | 'SIX' | 'WICKET' | 'FIFTY' | 'HUNDRED';

export interface ActiveFlash {
  seq: number;
  type: FlashType;
  label: string;
  subtitle: string;
  durationMs: number;
}

const FLASH_DURATION_MS: Record<FlashType, number> = {
  FOUR: 2250,
  SIX: 2550,
  WICKET: 2650,
  FIFTY: 3100,
  HUNDRED: 3300,
};

function isFlashType(v?: string): v is FlashType {
  return v === 'FOUR' || v === 'SIX' || v === 'WICKET' || v === 'FIFTY' || v === 'HUNDRED';
}

function defaultSubtitle(t: FlashType, snapshot: MatchLiveSnapshot): string {
  switch (t) {
    case 'FOUR':
      return 'BOUNDARY  •  +4 RUNS';
    case 'SIX':
      return 'MAXIMUM  •  +6 RUNS';
    case 'WICKET': {
      const lw = snapshot.lastWicket;
      if (lw) {
        return `${lw.name.toUpperCase()}  •  ${lw.runs} (${lw.balls})  •  ${lw.scoreAtFall}`;
      }
      return 'DISMISSAL  •  OUT';
    }
    case 'FIFTY':
      return 'HALF CENTURY  •  MILESTONE';
    case 'HUNDRED':
      return 'CENTURY  •  MILESTONE';
  }
}

export function useLiveFlash(snapshot: MatchLiveSnapshot | null) {
  const initRef = useRef<{ matchId: string; lastSeq: number; flashSeq: number; scoreKey: string } | null>(null);
  const [activeFlash, setActiveFlash] = useState<ActiveFlash | null>(null);
  const [cardEffect, setCardEffect] = useState<'none' | 'four' | 'six' | 'wicket' | 'milestone' | 'tick'>('none');
  const [effectKey, setEffectKey] = useState(0);
  const [newestChipSeq, setNewestChipSeq] = useState<number | null>(null);

  useEffect(() => {
    if (!snapshot) return;
    const scoreKey = `${snapshot.currentInnings}:${snapshot.score.runs}/${snapshot.score.wickets}:${snapshot.score.balls}`;
    const flashSeq = snapshot.flashEvent?.seq || 0;

    // Seed baseline on first load or match switch so stale events never replay.
    if (!initRef.current || initRef.current.matchId !== snapshot.matchId) {
      initRef.current = { matchId: snapshot.matchId, lastSeq: snapshot.lastSeq, flashSeq, scoreKey };
      setActiveFlash(null);
      setCardEffect('none');
      setNewestChipSeq(null);
      return;
    }

    const prev = initRef.current;
    const newFlash = isFlashType(snapshot.flashEvent?.type) && flashSeq > prev.flashSeq;

    initRef.current = { matchId: snapshot.matchId, lastSeq: snapshot.lastSeq, flashSeq, scoreKey };

    // Only animate big moments (FOUR, SIX, WICKET, 50, 100) — no animations on 0, 1, 2, 3, wd, nb, bye, lb.
    if (!newFlash) return;

    const latestBall = snapshot.recentBalls?.[snapshot.recentBalls.length - 1];
    if (latestBall) {
      setNewestChipSeq(latestBall.seq);
    }

    const fType = snapshot.flashEvent.type as FlashType;
    const durationMs = FLASH_DURATION_MS[fType];
    const headline =
      fType === 'FOUR'
        ? 'FOUR'
        : fType === 'SIX'
        ? 'SIX'
        : fType === 'WICKET'
        ? 'WICKET'
        : fType === 'FIFTY'
        ? '50'
        : '100';
    setActiveFlash({
      seq: flashSeq,
      type: fType,
      label: headline,
      subtitle: defaultSubtitle(fType, snapshot),
      durationMs,
    });
    setEffectKey((k) => k + 1);
    setCardEffect(
      fType === 'FOUR'
        ? 'four'
        : fType === 'SIX'
        ? 'six'
        : fType === 'WICKET'
        ? 'wicket'
        : 'milestone',
    );
    const timer = setTimeout(() => {
      setActiveFlash((cur) => (cur?.seq === flashSeq ? null : cur));
    }, durationMs);
    const cardTimer = setTimeout(() => setCardEffect('none'), 1300);
    return () => {
      clearTimeout(timer);
      clearTimeout(cardTimer);
    };
  }, [snapshot]);

  const cardAnimClass =
    cardEffect === 'four'
      ? 'rpl-card-four'
      : cardEffect === 'six'
      ? 'rpl-card-six'
      : cardEffect === 'wicket'
      ? 'rpl-card-wicket'
      : cardEffect === 'milestone'
      ? 'rpl-card-milestone'
      : cardEffect === 'tick'
      ? 'rpl-card-tick'
      : '';

  return { activeFlash, cardAnimClass, effectKey, newestChipSeq, hasScorePop: cardEffect !== 'none' };
}

/* ============================================================================
   INLINE CRICKET BROADCAST SVG SCENES (60fps GPU transform + opacity)
   ============================================================================ */

function FourScene({ size }: { size: number }) {
  return (
    <svg width={size} height={size * 0.62} viewBox="0 0 88 54" fill="none" aria-hidden="true">
      {/* Subtle green turf band */}
      <rect x="2" y="34" width="76" height="8" rx="4" fill="#10B981" opacity="0.22" />
      {/* Tapered comet speed trail */}
      <line x1="6" y1="30" x2="68" y2="30" stroke="#7DD3FC" strokeWidth="3.5" strokeLinecap="round" className="rpl-trail-four" />
      <line x1="16" y1="22" x2="58" y2="22" stroke="#38BDF8" strokeWidth="1.5" strokeLinecap="round" opacity="0.65" className="rpl-trail-four" />
      {/* White boundary rope */}
      <line x1="70" y1="8" x2="70" y2="46" stroke="#F8FAFC" strokeWidth="3" strokeDasharray="5 3" />
      {/* Boundary shockwave ripple on impact */}
      <circle cx="70" cy="31" r="10" stroke="#38BDF8" strokeWidth="2.5" fill="none" className="rpl-rope-ripple" />
      {/* Turf bounce shadow */}
      <ellipse cx="42" cy="39" rx="7" ry="2.2" fill="#0F172A" className="rpl-ball-four-shadow" />
      {/* Red leather cricket ball with stitched white seam */}
      <g transform="translate(42, 28)">
        <g className="rpl-ball-four">
          <circle cx="0" cy="0" r="8" fill="#DC2626" stroke="#FFFFFF" strokeWidth="1.3" />
          <circle cx="-2.2" cy="-2.2" r="2.2" fill="#FCA5A5" opacity="0.45" />
          <path d="M-5.5 -4.2 Q0 0 5.5 4.2" stroke="#FFFFFF" strokeWidth="1.3" strokeDasharray="2 1.5" fill="none" />
        </g>
      </g>
    </svg>
  );
}

function SixScene({ size }: { size: number }) {
  return (
    <svg width={size} height={size * 0.62} viewBox="0 0 88 54" fill="none" aria-hidden="true">
      {/* Ground + distant crowd tier arc */}
      <path d="M4 44 Q44 36 84 44" stroke="#6366F1" strokeWidth="2" opacity="0.45" fill="none" />
      <line x1="56" y1="42" x2="78" y2="42" stroke="#FCD34D" strokeWidth="2.5" strokeDasharray="4 3" />
      {/* Hawk-Eye parabolic golden launch trajectory */}
      <path d="M8 42 Q42 -6 78 36" stroke="#FBBF24" strokeWidth="2.8" strokeLinecap="round" fill="none" className="rpl-arc-six" />
      {/* Apex star glint */}
      <path d="M40 4 L41.5 8.5 L46 10 L41.5 11.5 L40 16 L38.5 11.5 L34 10 L38.5 8.5 Z" fill="#FEF08A" className="rpl-apex-glint" />
      {/* Soaring spinning cricket ball */}
      <g transform="translate(42, 26)">
        <g className="rpl-ball-six">
          <circle cx="0" cy="0" r="7.5" fill="#DC2626" stroke="#FEF08A" strokeWidth="1.5" />
          <path d="M-5 -3.5 Q0 0 5 3.5" stroke="#FFFFFF" strokeWidth="1.2" strokeDasharray="2 1.5" fill="none" />
        </g>
      </g>
    </svg>
  );
}

function WicketScene({ size }: { size: number }) {
  return (
    <svg width={size * 0.85} height={size * 0.62} viewBox="0 0 56 46" fill="none" aria-hidden="true">
      {/* White-hot impact flash & sparks */}
      <g className="rpl-impact">
        <circle cx="27" cy="22" r="9" fill="#FCA5A5" opacity="0.85" />
        <line x1="27" y1="10" x2="27" y2="4" stroke="#FEF08A" strokeWidth="2" strokeLinecap="round" />
        <line x1="17" y1="14" x2="12" y2="9" stroke="#FFFFFF" strokeWidth="1.8" strokeLinecap="round" />
        <line x1="37" y1="14" x2="42" y2="9" stroke="#FFFFFF" strokeWidth="1.8" strokeLinecap="round" />
      </g>
      {/* 3 Wooden Stumps */}
      <rect x="19.5" y="15" width="3.2" height="23" rx="1.2" fill="#FDE68A" />
      <g className="rpl-stump-mid">
        <rect x="26.4" y="15" width="3.2" height="23" rx="1.2" fill="#F59E0B" />
      </g>
      <g className="rpl-stump-off">
        <rect x="33.3" y="15" width="3.2" height="23" rx="1.2" fill="#FDE68A" />
      </g>
      {/* Tumbling Bails */}
      <g className="rpl-bail-l">
        <rect x="18.8" y="11.4" width="9" height="2.8" rx="1.3" fill="#FFFFFF" />
      </g>
      <g className="rpl-bail-r">
        <rect x="28.2" y="11.4" width="9" height="2.8" rx="1.3" fill="#FFFFFF" />
      </g>
      {/* Incoming delivery ball streaking into middle stump */}
      <g transform="translate(27, 23)">
        <g className="rpl-deliv-ball">
          <circle cx="0" cy="0" r="5.5" fill="#DC2626" stroke="#FFFFFF" strokeWidth="1.2" />
        </g>
      </g>
      {/* Popping crease line */}
      <line x1="10" y1="39.5" x2="46" y2="39.5" stroke="#FFFFFF" strokeWidth="2" strokeLinecap="round" opacity="0.55" />
    </svg>
  );
}

function MilestoneScene({ size }: { size: number }) {
  return (
    <svg width={size * 0.85} height={size * 0.62} viewBox="0 0 56 46" fill="none" aria-hidden="true">
      {/* Golden laurel arcs */}
      <path d="M18 37 Q6 25 16 10" stroke="#FCD34D" strokeWidth="2.2" strokeLinecap="round" fill="none" className="rpl-wreath-draw" />
      <path d="M38 37 Q50 25 40 10" stroke="#FCD34D" strokeWidth="2.2" strokeLinecap="round" fill="none" className="rpl-wreath-draw" />
      {/* Raised cricket bat salute */}
      <g className="rpl-bat-salute">
        <rect x="26" y="4" width="4" height="12" rx="1.5" fill="#1F2937" stroke="#FDE68A" strokeWidth="0.9" />
        <rect x="22.5" y="15" width="11" height="22" rx="2" fill="#F59E0B" stroke="#FEF3C7" strokeWidth="1.5" />
        <line x1="28" y1="16.5" x2="28" y2="35" stroke="#FEF3C7" strokeWidth="1.1" opacity="0.7" />
      </g>
    </svg>
  );
}

export function ScoringFlashBanner({
  flash,
  compact = false,
  overlay = false,
}: {
  flash: ActiveFlash | null;
  compact?: boolean;
  overlay?: boolean;
}) {
  if (!flash) return null;

  const durStyle = { ['--rpl-dur' as string]: `${flash.durationMs}ms` };
  let slateBg = '';
  let borderAccent = '';
  let railColor = '';
  let labelColor = 'text-white';
  let subColor = 'text-white/85';
  let animClass = 'rpl-slate-sweep';
  let scene: React.ReactNode = null;
  const gSize = compact ? 50 : 80;

  switch (flash.type) {
    case 'FOUR':
      slateBg = 'bg-gradient-to-r from-[#061539] via-[#113A94] to-[#0B5CC8]';
      borderAccent = 'border-l-[5px] border-sky-400';
      railColor = 'bg-sky-300';
      subColor = 'text-sky-200';
      scene = <FourScene size={gSize} />;
      break;
    case 'SIX':
      slateBg = 'bg-gradient-to-r from-[#17133B] via-[#312E81] to-[#581C87]';
      borderAccent = 'border-l-[5px] border-amber-400';
      railColor = 'bg-amber-300';
      labelColor = 'text-amber-300';
      subColor = 'text-amber-100';
      scene = <SixScene size={gSize} />;
      break;
    case 'WICKET':
      slateBg = 'bg-gradient-to-r from-[#121215] via-[#7F1D1D] to-[#B91C1C]';
      borderAccent = 'border-l-[5px] border-red-400';
      railColor = 'bg-red-300';
      subColor = 'text-red-100';
      animClass = 'rpl-slate-wicket';
      scene = <WicketScene size={gSize} />;
      break;
    case 'FIFTY':
    case 'HUNDRED':
      slateBg = 'bg-gradient-to-r from-[#063E2F] via-[#047857] to-[#92400E]';
      borderAccent = 'border-l-[5px] border-amber-300';
      railColor = 'bg-amber-200';
      labelColor = 'text-amber-200';
      subColor = 'text-emerald-100';
      scene = <MilestoneScene size={gSize} />;
      break;
  }

  const cardContent = (
    <div
      style={durStyle}
      className={`rpl-shimmer relative ${slateBg} ${borderAccent} ${animClass} rounded-sm shadow-2xl ring-1 ring-white/15`}
    >
      {/* Subtle diagonal racing speed stripes */}
      <div className="rpl-stripes pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
        <div className="absolute -top-6 right-10 h-32 w-4 rotate-12 bg-white/10" />
        <div className="absolute -top-6 right-20 h-32 w-2 rotate-12 bg-white/10" />
      </div>

      <div
        className={`rpl-slate-unskew relative flex items-center ${
          compact ? 'gap-2.5 px-4 py-1.5' : 'gap-4 px-6 py-3 sm:px-9'
        }`}
      >
        <div className="shrink-0">{scene}</div>
        <div className="flex flex-col leading-none">
          <span
            className={`rpl-headline-in font-black uppercase ${labelColor} ${
              compact ? 'text-lg' : 'text-3xl sm:text-4xl'
            }`}
          >
            {flash.label}
          </span>
          <span
            className={`rpl-subtitle-in mt-1.5 font-extrabold uppercase tracking-[0.18em] ${subColor} ${
              compact ? 'text-[9px]' : 'text-[10px] sm:text-[11px]'
            }`}
          >
            {flash.subtitle}
          </span>
        </div>
      </div>

      {/* TV hold-timer depletion bar */}
      <div className={`rpl-drain-bar h-[3px] w-full ${railColor} opacity-85`} />
    </div>
  );

  if (overlay) {
    return (
      <div
        key={flash.seq}
        style={durStyle}
        className="rpl-backdrop-fade pointer-events-none absolute inset-0 z-30 flex items-center justify-center rounded-xl bg-slate-950/45 backdrop-blur-[2px]"
      >
        {cardContent}
      </div>
    );
  }

  return (
    <div key={flash.seq} className="pointer-events-none flex justify-center overflow-hidden px-1 py-0.5">
      {cardContent}
    </div>
  );
}
