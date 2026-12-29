import { useEffect, useState } from 'react';
import { mediaUrl } from '../lib/api';
import type { Sponsor } from '../types/rpl';

interface Props {
  sponsors: Sponsor[];
  placement: 'HOME' | 'SIDEBAR' | 'MATCH';
}

function isVideoAd(sp: Sponsor): boolean {
  if (sp.mediaType === 'VIDEO') return true;
  const u = (sp.imageUrl || '').toLowerCase();
  return u.endsWith('.mp4') || u.endsWith('.webm');
}

function safeHttpUrl(raw?: string): string {
  if (!raw) return '';
  try {
    const parsed = new URL(raw.trim());
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.toString() : '';
  } catch {
    return '';
  }
}

function VideoAdCard({
  sp,
  hasMultiple,
  onVideoEnded,
}: {
  sp: Sponsor;
  hasMultiple: boolean;
  onVideoEnded: () => void;
}) {
  const [muted, setMuted] = useState(true);
  const safeLink = safeHttpUrl(sp.linkUrl);
  const hasFooter = Boolean(sp.name || sp.tagline || safeLink);

  return (
    <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xs">
      <div className="relative bg-black">
        <video
          key={sp.id}
          src={mediaUrl(sp.imageUrl)}
          poster={sp.posterUrl ? mediaUrl(sp.posterUrl) : undefined}
          autoPlay
          muted={muted}
          loop={!hasMultiple}
          onEnded={hasMultiple ? onVideoEnded : undefined}
          playsInline
          className="max-h-64 w-full object-cover"
        />
        <span className="absolute top-2 left-2 rounded bg-black/65 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white">
          Sponsored
        </span>
        <button
          type="button"
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            setMuted((m) => !m);
          }}
          className="absolute right-2 bottom-2 rounded-full bg-black/75 px-2.5 py-1 text-[11px] font-bold text-white hover:bg-black"
        >
          {muted ? '🔇 Unmute' : '🔊 Mute'}
        </button>
      </div>

      {hasFooter && (
        <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
          <div>
            {sp.name && <div className="text-sm font-extrabold text-slate-900">{sp.name}</div>}
            {sp.tagline && <div className="text-xs text-slate-600">{sp.tagline}</div>}
          </div>
          {safeLink && (
            <a
              href={safeLink}
              target="_blank"
              rel="noopener noreferrer"
              className="rounded-lg bg-[#009270] px-3 py-1.5 text-xs font-bold text-white hover:bg-[#007a5e]"
            >
              Visit →
            </a>
          )}
        </div>
      )}
    </div>
  );
}

export function SponsorBanner({ sponsors, placement }: Props) {
  const visible = sponsors.filter((s) => {
    if (!s.isActive) return false;
    if (placement === 'SIDEBAR') return s.placement === 'SIDEBAR';
    return s.placement === 'ALL' || s.placement === placement;
  });

  const [idx, setIdx] = useState(0);
  const [paused, setPaused] = useState(false);

  const safeIdx = visible.length > 0 ? idx % visible.length : 0;
  const current = visible[safeIdx];
  const currentIsVideo = current ? isVideoAd(current) : false;

  useEffect(() => {
    if (visible.length <= 1 || paused || currentIsVideo) return;
    const t = setInterval(() => {
      setIdx((i) => (i + 1) % visible.length);
    }, 6000);
    return () => clearInterval(t);
  }, [visible.length, paused, currentIsVideo]);

  if (!current) return null;

  const safeLink = safeHttpUrl(current.linkUrl);
  const nextSlide = () => setIdx((i) => (i + 1) % visible.length);

  const renderDots = () =>
    visible.length > 1 ? (
      <div className="mt-1.5 flex items-center justify-center gap-1.5">
        {visible.map((v, i) => (
          <button
            key={v.id}
            type="button"
            aria-label={`Show ad ${i + 1}`}
            onClick={() => setIdx(i)}
            className={`h-1.5 rounded-full transition-all ${
              i === safeIdx ? 'w-4 bg-[#009270]' : 'w-1.5 bg-slate-300 hover:bg-slate-400'
            }`}
          />
        ))}
      </div>
    ) : null;

  if (currentIsVideo) {
    return (
      <section onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}>
        <VideoAdCard sp={current} hasMultiple={visible.length > 1} onVideoEnded={nextSlide} />
        {renderDots()}
      </section>
    );
  }

  if (current.imageUrl) {
    const card = (
      <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xs transition hover:border-[#009270]">
        <div className="relative">
          <img
            src={mediaUrl(current.imageUrl)}
            alt={current.name || 'Sponsored Ad'}
            className="block w-full h-auto"
            loading="lazy"
          />
          <span className="absolute top-2 left-2 rounded bg-black/60 px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-white">
            Sponsored
          </span>
        </div>
        {(current.name || current.tagline) && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 px-4 py-2">
            <div className="flex flex-wrap items-center gap-2">
              {current.name && <span className="text-sm font-extrabold text-slate-900">{current.name}</span>}
              {current.tagline && <span className="text-xs text-slate-600">{current.tagline}</span>}
            </div>
            {safeLink && (
              <span className="rounded-lg bg-[#009270] px-3 py-1 text-xs font-bold text-white">Visit →</span>
            )}
          </div>
        )}
      </div>
    );

    return (
      <section onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}>
        {safeLink ? (
          <a href={safeLink} target="_blank" rel="noopener noreferrer" className="block">
            {card}
          </a>
        ) : (
          card
        )}
        {renderDots()}
      </section>
    );
  }

  const textCard = (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-white px-4 py-3 shadow-xs">
      <div>
        <div className="flex items-center gap-2">
          <span className="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wider text-slate-600">
            Sponsored
          </span>
          {current.name && <span className="text-sm font-extrabold text-slate-900">{current.name}</span>}
        </div>
        {current.tagline && <p className="mt-0.5 text-xs text-slate-600">{current.tagline}</p>}
      </div>
      {safeLink && <span className="rounded-lg bg-[#009270] px-3 py-1.5 text-xs font-bold text-white">Visit →</span>}
    </div>
  );

  return (
    <section onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}>
      {safeLink ? (
        <a href={safeLink} target="_blank" rel="noopener noreferrer" className="block">
          {textCard}
        </a>
      ) : (
        textCard
      )}
      {renderDots()}
    </section>
  );
}
