import { useEffect, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';
import { apiFetch, mediaUrl } from '../lib/api';
import { useMatchStream, useTournamentStream } from '../lib/sse';
import type { MatchLiveSnapshot, Sponsor } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { BallChipPill } from '../components/BallChipPill';

export default function OverlayPage() {
  const { matchId } = useParams<{ matchId: string }>();
  const [params] = useSearchParams();
  const bgMode = params.get('bg') || 'transparent';
  const scale = Number(params.get('scale') || '1');

  const [initial, setInitial] = useState<MatchLiveSnapshot | null>(null);
  const [sponsors, setSponsors] = useState<Sponsor[]>([]);
  const [spIdx, setSpIdx] = useState(0);
  const [flashKey, setFlashKey] = useState<number>(0);

  const overlaySponsors = sponsors.filter((s) => s.isActive && (s.placement === 'ALL' || s.placement === 'OVERLAY'));

  useEffect(() => {
    if (overlaySponsors.length <= 1) return;
    const t = setInterval(() => setSpIdx((i) => (i + 1) % overlaySponsors.length), 8000);
    return () => clearInterval(t);
  }, [overlaySponsors.length]);

  useEffect(() => {
    apiFetch<{ sponsors: Sponsor[] }>('/api/sponsors').then((r) => setSponsors(r.sponsors || [])).catch(() => {});
  }, []);

  useTournamentStream(() => {}, undefined, undefined, (sp) => setSponsors(sp));

  useEffect(() => {
    if (!matchId) return;
    apiFetch<MatchLiveSnapshot>(`/api/matches/${matchId}`).then(setInitial);
  }, [matchId]);

  const { snapshot } = useMatchStream(matchId, initial);

  useEffect(() => {
    if (snapshot?.flashEvent?.type && snapshot.flashEvent.type !== 'NONE') {
      setFlashKey(snapshot.flashEvent.seq);
    }
  }, [snapshot?.flashEvent?.seq, snapshot?.flashEvent?.type]);

  const bgClass = bgMode === 'chroma' ? 'bg-[#00B140]' : 'bg-transparent';

  if (!snapshot) {
    return <div className={`min-h-screen ${bgClass}`} />;
  }

  return (
    <div className={`flex min-h-screen flex-col justify-end p-4 ${bgClass}`}>
      <div style={{ transform: `scale(${scale})`, transformOrigin: 'bottom center' }} className="mx-auto w-full max-w-5xl">
        {snapshot.flashEvent.type !== 'NONE' && (
          <div key={flashKey} className="animate-flash-banner mb-2 flex justify-center">
            <div className="rounded-full bg-gradient-to-r from-amber-500 via-red-600 to-purple-700 px-6 py-1.5 text-lg font-black tracking-wider text-white shadow-lg">
              {snapshot.flashEvent.label}
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-white/15 bg-slate-950/95 px-4 py-2.5 text-white shadow-2xl">
          <div className="flex items-center gap-3">
            <Avatar src={snapshot.battingTeam.logoUrl} name={snapshot.battingTeam.shortName} size={40} />
            <div>
              <div className="flex items-center gap-2">
                <span className="text-sm font-extrabold tracking-wide text-emerald-300">{snapshot.battingTeam.shortName}</span>
                <span className="text-2xl font-black tabular-nums">
                  {snapshot.score.runs}/{snapshot.score.wickets}
                </span>
                <span className="text-sm font-bold tabular-nums text-slate-300">({snapshot.score.overs})</span>
                {snapshot.isFreeHit && (
                  <span className="animate-pulse rounded bg-amber-500 px-1.5 py-0.5 text-[10px] font-black text-slate-950">
                    FREE HIT
                  </span>
                )}
              </div>
              <div className="text-[11px] font-medium text-slate-300">
                {snapshot.equation || snapshot.resultSummary || `vs ${snapshot.bowlingTeam.shortName} • CRR ${snapshot.crr}`}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-4 text-xs tabular-nums">
            {snapshot.batters.map((b) => (
              <div key={b.playerId} className={b.onStrike ? 'font-bold text-white' : 'text-slate-300'}>
                <span>{b.name}</span>
                {b.onStrike ? '*' : ''}: {b.runs}({b.balls})
              </div>
            ))}
            {snapshot.bowler && (
              <div className="border-l border-white/15 pl-3 text-emerald-200">
                <span>{snapshot.bowler.name}</span>: {snapshot.bowler.wickets}-
                {snapshot.bowler.runs} ({snapshot.bowler.overs})
              </div>
            )}
          </div>

          <div className="flex items-center gap-1">
            {(snapshot.recentBalls || []).slice(-6).map((c) => (
              <BallChipPill key={c.seq} chip={c} />
            ))}
          </div>
          {(() => {
            const ovSp = overlaySponsors.length > 0 ? overlaySponsors[spIdx % overlaySponsors.length] : null;
            if (!ovSp) return null;
            return (
              <div className="flex items-center gap-2 border-l border-white/15 pl-3 text-xs">
                {ovSp.imageUrl && ovSp.mediaType !== 'VIDEO' && (
                  <img src={mediaUrl(ovSp.imageUrl)} alt={ovSp.name || 'Sponsor'} className="h-6 w-auto rounded bg-white px-1" />
                )}
                {ovSp.name && <span className="font-bold text-amber-300">{ovSp.name}</span>}
              </div>
            );
          })()}
        </div>
      </div>
    </div>
  );
}
