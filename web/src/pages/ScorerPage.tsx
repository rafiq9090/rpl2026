import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ApiError, apiFetch } from '../lib/api';
import { enqueueBallEvent, listQueuedEvents, removeQueuedEvents } from '../lib/offlineQueue';
import { useMatchStream } from '../lib/sse';
import type { AuthUser, MatchLiveSnapshot, PlayerInfo } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { BallChipPill } from '../components/BallChipPill';

const FREE_HIT_ILLEGAL = new Set(['caught', 'bowled', 'lbw', 'stumped', 'hit_wicket']);

export default function ScorerPage() {
  const { matchId } = useParams<{ matchId: string }>();
  const [user, setUser] = useState<AuthUser | null>(null);
  const [authChecked, setAuthChecked] = useState(false);

  const [initial, setInitial] = useState<MatchLiveSnapshot | null>(null);
  const { snapshot, status: sseStatus } = useMatchStream(matchId, initial);
  const [localSnap, setLocalSnap] = useState<MatchLiveSnapshot | null>(null);
  const activeSnap = localSnap && (!snapshot || localSnap.revision >= snapshot.revision) ? localSnap : snapshot;

  const [playersMap, setPlayersMap] = useState<Record<string, PlayerInfo>>({});
  const [queuedCount, setQueuedCount] = useState(0);
  const [syncMsg, setSyncMsg] = useState('');
  const [conflictSnap, setConflictSnap] = useState<MatchLiveSnapshot | null>(null);

  // Modals
  const [openersModal, setOpenersModal] = useState(false);
  const [selStriker, setSelStriker] = useState('');
  const [selNonStriker, setSelNonStriker] = useState('');
  const [selBowler, setSelBowler] = useState('');

  const [extraModal, setExtraModal] = useState<'wd' | 'nb' | 'bye' | 'lb' | null>(null);
  const [wicketModal, setWicketModal] = useState(false);
  const [wType, setWType] = useState('caught');
  const [wDismissed, setWDismissed] = useState('');
  const [wFielder, setWFielder] = useState('');
  const [wNextBatter, setWNextBatter] = useState('');
  const [wNextEnd, setWNextEnd] = useState<'striker' | 'non_striker'>('striker');

  const [bowlerModal, setBowlerModal] = useState(false);
  const [moreModal, setMoreModal] = useState(false);
  const [retireBatter, setRetireBatter] = useState('');
  const [retireNext, setRetireNext] = useState('');
  const [revOvers, setRevOvers] = useState(10);
  const [revTarget, setRevTarget] = useState(0);

  // Auth & Wake Lock
  useEffect(() => {
    apiFetch<{ user: AuthUser }>('/api/auth/me')
      .then((res) => setUser(res.user))
      .catch(() => setUser(null))
      .finally(() => setAuthChecked(true));

    let wakeLock: WakeLockSentinel | null = null;
    const reqLock = async () => {
      try {
        if ('wakeLock' in navigator && document.visibilityState === 'visible') {
          wakeLock = await navigator.wakeLock.request('screen');
        }
      } catch {
        // ignore if unsupported
      }
    };
    reqLock();
    const onVis = () => {
      if (document.visibilityState === 'visible') reqLock();
    };
    document.addEventListener('visibilitychange', onVis);
    return () => {
      document.removeEventListener('visibilitychange', onVis);
      wakeLock?.release().catch(() => {});
    };
  }, []);

  // Load match + squads + acquire scorer lock
  useEffect(() => {
    if (!matchId || !user) return;
    apiFetch<MatchLiveSnapshot>(`/api/matches/${matchId}`).then((snap) => {
      setInitial(snap);
      setLocalSnap(snap);
      Promise.all([
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamA.id}`),
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamB.id}`),
      ]).then(([ta, tb]) => {
        const map: Record<string, PlayerInfo> = {};
        for (const p of [...(ta.players || []), ...(tb.players || [])]) {
          map[p.id] = p;
        }
        setPlayersMap(map);
      });
    });
    apiFetch(`/api/matches/${matchId}/lock`, { method: 'POST', body: JSON.stringify({}) }).catch(() => {});
  }, [matchId, user]);

  // Flush offline IndexedDB queue
  const flushQueue = useCallback(async () => {
    if (!matchId || !activeSnap) return;
    const queued = await listQueuedEvents(matchId);
    setQueuedCount(queued.length);
    if (queued.length === 0) return;

    try {
      const res = await apiFetch<{ ok: boolean; snapshot: MatchLiveSnapshot }>(`/api/matches/${matchId}/events/batch`, {
        method: 'POST',
        body: JSON.stringify({
          expectedRevision: activeSnap.revision,
          events: queued.map((q) => q.event),
        }),
      });
      await removeQueuedEvents(queued.map((q) => q.id));
      setQueuedCount(0);
      setLocalSnap(res.snapshot);
      setSyncMsg('');
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 409 && err.snapshot) {
        setConflictSnap(err.snapshot);
      } else if (err instanceof Error) {
        setSyncMsg(err.message);
      }
    }
  }, [matchId, activeSnap]);

  useEffect(() => {
    const onOnline = () => flushQueue();
    window.addEventListener('online', onOnline);
    return () => window.removeEventListener('online', onOnline);
  }, [flushQueue]);

  const sendEvent = async (eventPayload: Record<string, unknown>) => {
    if (!matchId || !activeSnap) return;
    setSyncMsg('');
    const event = {
      id: crypto.randomUUID(),
      innings: activeSnap.currentInnings,
      isSuperOver: activeSnap.currentInnings >= 3,
      ...eventPayload,
    };

    await enqueueBallEvent(matchId, event);
    const queued = await listQueuedEvents(matchId);
    setQueuedCount(queued.length);

    try {
      const res = await apiFetch<{ ok: boolean; snapshot: MatchLiveSnapshot }>(`/api/matches/${matchId}/events/batch`, {
        method: 'POST',
        body: JSON.stringify({
          expectedRevision: activeSnap.revision,
          events: queued.map((q) => q.event),
        }),
      });
      await removeQueuedEvents(queued.map((q) => q.id));
      setQueuedCount(0);
      setLocalSnap(res.snapshot);
      if (res.snapshot.needsBowler && !res.snapshot.needsOpeners) {
        setBowlerModal(true);
      }
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 409 && err.snapshot) {
        setConflictSnap(err.snapshot);
      } else if (err instanceof ApiError && err.status === 422) {
        // Invalid cricket rule: remove single failing event cleanly; if older queued events exist, let scorer retry/clear.
        if (queued.length <= 1) {
          await removeQueuedEvents([event.id]);
          setQueuedCount(0);
        }
        setSyncMsg(err.message);
      } else {
        setSyncMsg('Offline: queued locally');
      }
    }
  };

  const handleUndo = async () => {
    if (!matchId || !activeSnap) return;
    try {
      const res = await apiFetch<{ ok: boolean; snapshot: MatchLiveSnapshot }>(`/api/matches/${matchId}/undo`, {
        method: 'POST',
        body: JSON.stringify({ expectedRevision: activeSnap.revision }),
      });
      setLocalSnap(res.snapshot);
      setSyncMsg('Last ball undone');
    } catch (err: unknown) {
      setSyncMsg(err instanceof Error ? err.message : 'Undo failed');
    }
  };

  if (!authChecked) return <div className="p-6 text-sm text-slate-500">Loading…</div>;
  if (!user) {
    return (
      <div className="mx-auto max-w-md p-6 text-center">
        <p className="mb-3 text-sm font-semibold text-slate-700">Scorer login required.</p>
        <Link to="/admin" className="rounded-lg bg-[#009270] px-4 py-2 text-sm font-bold text-white">
          Go to Login
        </Link>
      </div>
    );
  }
  if (!activeSnap) return <div className="p-6 text-sm text-slate-500">Loading Scorer Pad…</div>;

  const batTeamXI =
    activeSnap.battingTeam.id === activeSnap.teamA.id ? activeSnap.teamAXi : activeSnap.teamBXi;
  const bowlTeamXI =
    activeSnap.bowlingTeam.id === activeSnap.teamA.id ? activeSnap.teamAXi : activeSnap.teamBXi;

  const curInnCard = activeSnap.innings.find((i) => i.inningsNumber === activeSnap.currentInnings);
  const outIds = new Set((curInnCard?.batters || []).filter((b) => b.status === 'OUT').map((b) => b.playerId));
  const activeIds = new Set(activeSnap.batters.map((b) => b.playerId));
  const availableBatters = (batTeamXI?.length ? batTeamXI : Object.keys(playersMap).filter((id) => playersMap[id].teamId === activeSnap.battingTeam.id))
    .filter((id) => !outIds.has(id) && !activeIds.has(id));
  const availableBowlers = bowlTeamXI?.length
    ? bowlTeamXI
    : Object.keys(playersMap).filter((id) => playersMap[id].teamId === activeSnap.bowlingTeam.id);

  const striker = activeSnap.batters.find((b) => b.onStrike) || activeSnap.batters[0];
  const nonStriker = activeSnap.batters.find((b) => !b.onStrike) || activeSnap.batters[1];

  return (
    <div className="min-h-screen bg-slate-100 pb-10">
      {/* Top Status Bar */}
      <header className="sticky top-0 z-30 bg-[#009270] px-3 py-2.5 text-white shadow">
        <div className="mx-auto flex max-w-xl items-center justify-between">
          <div>
            <div className="text-xs font-bold text-emerald-100">
              {activeSnap.battingTeam.shortName} vs {activeSnap.bowlingTeam.shortName} • Inn {activeSnap.currentInnings}
            </div>
            <div className="flex items-baseline gap-2">
              <span className="text-2xl font-black tabular-nums">
                {activeSnap.score.runs}/{activeSnap.score.wickets}
              </span>
              <span className="text-sm font-bold tabular-nums">({activeSnap.score.overs} ov)</span>
              {activeSnap.isFreeHit && (
                <span className="animate-pulse rounded bg-amber-400 px-1.5 py-0.5 text-[10px] font-black text-slate-950">
                  FREE HIT
                </span>
              )}
            </div>
          </div>

          <div className="flex flex-col items-end gap-1">
            <span
              className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${
                queuedCount > 0 ? 'bg-amber-400 text-slate-950' : sseStatus === 'connected' ? 'bg-emerald-950/40' : 'bg-amber-500'
              }`}
            >
              {queuedCount > 0 ? `⏳ ${queuedCount} queued` : '● Synced'}
            </span>
            <Link to={`/match/${activeSnap.matchId}`} className="text-[11px] font-semibold underline">
              Viewer ↗
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-xl space-y-3 p-3">
        {syncMsg && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-amber-100 p-2.5 text-xs font-bold text-amber-900">
            <span>{syncMsg}</span>
            {queuedCount > 0 && matchId && (
              <div className="flex gap-1.5">
                <button
                  onClick={flushQueue}
                  className="rounded bg-amber-600 px-2 py-1 text-[11px] font-bold text-white"
                >
                  Retry
                </button>
                <button
                  onClick={async () => {
                    const queued = await listQueuedEvents(matchId);
                    await removeQueuedEvents(queued.map((q) => q.id));
                    setQueuedCount(0);
                    setSyncMsg('Pending offline queue cleared');
                  }}
                  className="rounded border border-amber-700 px-2 py-1 text-[11px] font-bold text-amber-900"
                >
                  Clear Queue
                </button>
              </div>
            )}
          </div>
        )}

        {conflictSnap && (
          <div className="rounded-xl border-2 border-red-500 bg-white p-4 shadow">
            <div className="text-sm font-extrabold text-red-700">Revision Conflict Detected</div>
            <p className="mt-1 text-xs text-slate-600">
              Server is at revision {conflictSnap.revision} ({conflictSnap.score.runs}/{conflictSnap.score.wickets}).
            </p>
            <button
              onClick={() => {
                setLocalSnap(conflictSnap);
                setConflictSnap(null);
              }}
              className="mt-2 rounded bg-red-600 px-3 py-1.5 text-xs font-bold text-white"
            >
              Accept Server State
            </button>
          </div>
        )}

        {/* Needs Openers Banner */}
        {activeSnap.needsOpeners && (
          <button
            onClick={() => setOpenersModal(true)}
            className="w-full rounded-xl bg-slate-900 py-4 text-sm font-extrabold text-white shadow"
          >
            Tap to Select Openers & Bowler
          </button>
        )}

        {/* Current Crease Card */}
        {!activeSnap.needsOpeners && (
          <div className="rounded-xl border border-slate-200 bg-white p-3 shadow-xs">
            <div className="grid grid-cols-2 gap-2 text-xs">
              {activeSnap.batters.map((b) => (
                <div
                  key={b.playerId}
                  className={`rounded-lg p-2 ${b.onStrike ? 'bg-emerald-50 ring-1 ring-[#009270]' : 'bg-slate-50'}`}
                >
                  <div className="truncate font-bold text-slate-900">
                    {b.name} {b.onStrike && '*'}
                  </div>
                  <div className="mt-0.5 text-base font-black tabular-nums text-slate-900">
                    {b.runs} <span className="text-xs font-normal text-slate-500">({b.balls})</span>
                  </div>
                </div>
              ))}
            </div>
            {activeSnap.bowler && (
              <div className="mt-2 flex items-center justify-between border-t border-slate-100 pt-2 text-xs">
                <span className="font-bold text-slate-800">
                  Bowler: {activeSnap.bowler.name}
                </span>
                <span className="font-bold tabular-nums text-slate-700">
                  {activeSnap.bowler.wickets}-{activeSnap.bowler.runs} ({activeSnap.bowler.overs})
                </span>
              </div>
            )}
            {activeSnap.recentBalls && activeSnap.recentBalls.length > 0 && (
              <div className="mt-2 flex items-center gap-1.5 overflow-x-auto border-t border-slate-100 pt-2">
                {activeSnap.recentBalls.slice(-6).map((c) => (
                  <BallChipPill key={c.seq} chip={c} />
                ))}
              </div>
            )}
          </div>
        )}

        {/* Giant One-Tap Scoring Keypad */}
        <div className="grid grid-cols-3 gap-2.5">
          {[0, 1, 2, 3, 4, 6].map((runs) => (
            <button
              key={runs}
              disabled={activeSnap.needsOpeners}
              onClick={() => sendEvent({ kind: 'ball', runsOffBat: runs, penaltyType: 'none', byeType: 'none' })}
              className={`min-h-[60px] rounded-xl text-2xl font-black tabular-nums shadow-xs active:scale-95 disabled:opacity-40 ${
                runs === 4
                  ? 'bg-blue-600 text-white'
                  : runs === 6
                  ? 'bg-purple-600 text-white'
                  : runs === 0
                  ? 'bg-white text-slate-800 border border-slate-300'
                  : 'bg-emerald-600 text-white'
              }`}
            >
              {runs}
            </button>
          ))}
        </div>

        {/* Extras + Wicket Row */}
        <div className="grid grid-cols-5 gap-2">
          {(['wd', 'nb', 'bye', 'lb'] as const).map((ex) => (
            <button
              key={ex}
              disabled={activeSnap.needsOpeners}
              onClick={() => setExtraModal(ex)}
              className="min-h-[52px] rounded-xl bg-amber-500 text-xs font-black uppercase text-white shadow-xs active:scale-95 disabled:opacity-40"
            >
              {ex}
            </button>
          ))}
          <button
            disabled={activeSnap.needsOpeners}
            onClick={() => {
              setWDismissed(striker?.playerId || '');
              setWType(activeSnap.isFreeHit ? 'run_out' : 'caught');
              setWNextBatter(availableBatters[0] || '');
              setWicketModal(true);
            }}
            className="min-h-[52px] rounded-xl bg-red-600 text-xs font-black uppercase text-white shadow-xs active:scale-95 disabled:opacity-40"
          >
            OUT
          </button>
        </div>

        {/* Utility Row */}
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <button
            onClick={handleUndo}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800"
          >
            ↶ Undo Ball
          </button>
          <button
            onClick={() => sendEvent({ kind: 'strike_swap' })}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800"
          >
            ⇄ Swap Strike
          </button>
          <button
            onClick={() => setBowlerModal(true)}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800"
          >
            Change Bowler
          </button>
          <button
            onClick={() => {
              if (activeSnap.currentInnings === 1) {
                sendEvent({ kind: 'innings_end' });
                setLocalSnap(null);
                setOpenersModal(true);
              }
            }}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800"
          >
            End Innings
          </button>
          <button
            onClick={() => {
              setRetireBatter(striker?.playerId || '');
              setRetireNext(availableBatters[0] || '');
              setRevOvers(activeSnap.oversLimit);
              setRevTarget(activeSnap.target || 0);
              setMoreModal(true);
            }}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-slate-900 text-xs font-bold text-white sm:col-span-4"
          >
            More Actions (Retired Hurt • +5 Penalty • Rain/DLS • Super Over)
          </button>
        </div>
      </main>

      {/* Openers Modal */}
      {openersModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[85vh] w-full max-w-md space-y-3 overflow-y-auto rounded-2xl bg-white p-4">
            <h2 className="text-base font-extrabold">Select Striker, Non-Striker & Bowler</h2>
            <div className="space-y-2">
              <label className="text-xs font-bold text-slate-600">Striker</label>
              <select
                value={selStriker}
                onChange={(e) => setSelStriker(e.target.value)}
                className="w-full rounded-lg border border-slate-300 p-2 text-sm"
              >
                <option value="">-- Pick Striker --</option>
                {availableBatters.map((id) => (
                  <option key={id} value={id}>
                    {playersMap[id]?.name || id}
                  </option>
                ))}
              </select>

              <label className="text-xs font-bold text-slate-600">Non-Striker</label>
              <select
                value={selNonStriker}
                onChange={(e) => setSelNonStriker(e.target.value)}
                className="w-full rounded-lg border border-slate-300 p-2 text-sm"
              >
                <option value="">-- Pick Non-Striker --</option>
                {availableBatters
                  .filter((id) => id !== selStriker)
                  .map((id) => (
                    <option key={id} value={id}>
                      {playersMap[id]?.name || id}
                    </option>
                  ))}
              </select>

              <label className="text-xs font-bold text-slate-600">Opening Bowler</label>
              <select
                value={selBowler}
                onChange={(e) => setSelBowler(e.target.value)}
                className="w-full rounded-lg border border-slate-300 p-2 text-sm"
              >
                <option value="">-- Pick Bowler --</option>
                {availableBowlers.map((id) => (
                  <option key={id} value={id}>
                    {playersMap[id]?.name || id}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex gap-2 pt-2">
              <button
                onClick={() => setOpenersModal(false)}
                className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold"
              >
                Cancel
              </button>
              <button
                disabled={!selStriker || !selNonStriker || !selBowler}
                onClick={async () => {
                  await sendEvent({
                    kind: 'openers_set',
                    innings: activeSnap.status === 'INNINGS_BREAK' ? 2 : activeSnap.currentInnings,
                    strikerId: selStriker,
                    nonStrikerId: selNonStriker,
                    bowlerId: selBowler,
                  });
                  setOpenersModal(false);
                }}
                className="flex-1 rounded-lg bg-[#009270] py-2.5 text-xs font-bold text-white disabled:opacity-40"
              >
                Start Play
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Extras Modifier Modal */}
      {extraModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="w-full max-w-sm space-y-3 rounded-2xl bg-white p-4">
            <h2 className="text-base font-extrabold uppercase">Extra: {extraModal}</h2>
            <div className="grid grid-cols-3 gap-2">
              {(extraModal === 'bye' || extraModal === 'lb' ? [1, 2, 3, 4] : [0, 1, 2, 4, 6]).map((r) => (
                <button
                  key={r}
                  onClick={() => {
                    if (extraModal === 'wd') {
                      sendEvent({ kind: 'ball', penaltyType: 'wd', penaltyRuns: 1 + r, byeType: 'none' });
                    } else if (extraModal === 'nb') {
                      sendEvent({ kind: 'ball', penaltyType: 'nb', penaltyRuns: 1, runsOffBat: r, byeType: 'none' });
                    } else {
                      sendEvent({ kind: 'ball', penaltyType: 'none', byeType: extraModal, byeRuns: r });
                    }
                    setExtraModal(null);
                  }}
                  className="min-h-[52px] rounded-xl bg-amber-500 text-lg font-black text-white"
                >
                  {extraModal === 'wd' ? `WD + ${r}` : extraModal === 'nb' ? `NB + ${r}` : `${r}`}
                </button>
              ))}
            </div>
            <button
              onClick={() => setExtraModal(null)}
              className="w-full rounded-lg border border-slate-300 py-2 text-xs font-bold"
            >
              Cancel
            </button>
          </div>
        </div>
      )}

      {/* 2-Tap Wicket Modal */}
      {wicketModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[85vh] w-full max-w-md space-y-3 overflow-y-auto rounded-2xl bg-white p-4">
            <h2 className="text-base font-extrabold text-red-600">Record Wicket</h2>
            <div className="grid grid-cols-3 gap-1.5">
              {['caught', 'bowled', 'lbw', 'run_out', 'stumped', 'hit_wicket'].map((wt) => {
                const blocked = activeSnap.isFreeHit && FREE_HIT_ILLEGAL.has(wt);
                return (
                  <button
                    key={wt}
                    disabled={blocked}
                    onClick={() => setWType(wt)}
                    className={`rounded-lg py-2 text-xs font-bold capitalize ${
                      wType === wt ? 'bg-red-600 text-white' : 'bg-slate-100 text-slate-700'
                    } disabled:opacity-30`}
                  >
                    {wt.replace('_', ' ')}
                  </button>
                );
              })}
            </div>

            {wType === 'run_out' && (
              <div>
                <label className="text-xs font-bold text-slate-600">Dismissed Batter</label>
                <div className="mt-1 flex gap-2">
                  {[striker, nonStriker].filter(Boolean).map((b) => (
                    <button
                      key={b!.playerId}
                      onClick={() => setWDismissed(b!.playerId)}
                      className={`flex-1 rounded-lg py-2 text-xs font-bold ${
                        wDismissed === b!.playerId ? 'bg-red-600 text-white' : 'bg-slate-100'
                      }`}
                    >
                      {b!.name}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {(wType === 'caught' || wType === 'run_out' || wType === 'stumped') && (
              <div>
                <label className="text-xs font-bold text-slate-600">Fielder</label>
                <select
                  value={wFielder}
                  onChange={(e) => setWFielder(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
                >
                  <option value="">-- Optional Fielder --</option>
                  {availableBowlers.map((id) => (
                    <option key={id} value={id}>
                      {playersMap[id]?.name || id}
                    </option>
                  ))}
                </select>
              </div>
            )}

            <div>
              <label className="text-xs font-bold text-slate-600">Next Batter</label>
              <select
                value={wNextBatter}
                onChange={(e) => setWNextBatter(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
              >
                <option value="">-- None (All Out) --</option>
                {availableBatters.map((id) => (
                  <option key={id} value={id}>
                    {playersMap[id]?.name || id}
                  </option>
                ))}
              </select>
            </div>

            {wType === 'run_out' && (
              <div className="flex gap-2">
                {(['striker', 'non_striker'] as const).map((end) => (
                  <button
                    key={end}
                    onClick={() => setWNextEnd(end)}
                    className={`flex-1 rounded-lg py-2 text-xs font-bold ${
                      wNextEnd === end ? 'bg-slate-900 text-white' : 'bg-slate-100'
                    }`}
                  >
                    New Batter at {end.replace('_', '-')}
                  </button>
                ))}
              </div>
            )}

            <div className="flex gap-2 pt-2">
              <button
                onClick={() => setWicketModal(false)}
                className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold"
              >
                Cancel
              </button>
              <button
                onClick={() => {
                  sendEvent({
                    kind: 'ball',
                    penaltyType: 'none',
                    byeType: 'none',
                    isWicket: true,
                    wicketType: wType,
                    dismissedPlayerId: wDismissed || striker?.playerId,
                    fielderId: wFielder,
                    nextBatterId: wNextBatter,
                    nextBatterEnd: wNextEnd,
                  });
                  setWicketModal(false);
                }}
                className="flex-1 rounded-lg bg-red-600 py-2.5 text-xs font-bold text-white"
              >
                Confirm Out
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Next Bowler Modal */}
      {bowlerModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[85vh] w-full max-w-md space-y-3 overflow-y-auto rounded-2xl bg-white p-4">
            <h2 className="text-base font-extrabold">Select Bowler</h2>
            <div className="grid grid-cols-2 gap-2">
              {availableBowlers.map((id) => {
                const disabled = id === activeSnap.lastCompletedOverBowlerId;
                const p = playersMap[id];
                return (
                  <button
                    key={id}
                    disabled={disabled}
                    onClick={async () => {
                      await sendEvent({ kind: 'bowler_change', bowlerId: id });
                      setBowlerModal(false);
                    }}
                    className="flex items-center gap-2 rounded-lg border border-slate-200 p-2 text-left text-xs font-bold hover:border-[#009270] disabled:opacity-35"
                  >
                    <Avatar src={p?.photoSmUrl} name={p?.name || id} size={28} />
                    <span className="truncate">{p?.name || id}</span>
                  </button>
                );
              })}
            </div>
            <button
              onClick={() => setBowlerModal(false)}
              className="w-full rounded-lg border border-slate-300 py-2 text-xs font-bold"
            >
              Close
            </button>
          </div>
        </div>
      )}

      {/* More Actions Drawer */}
      {moreModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="max-h-[85vh] w-full max-w-md space-y-4 overflow-y-auto rounded-2xl bg-white p-4">
            <h2 className="text-base font-extrabold">More Scorer Actions</h2>

            {/* +5 Penalty & Super Over */}
            <div className="grid grid-cols-2 gap-2">
              <button
                onClick={() => {
                  sendEvent({ kind: 'penalty_runs', penaltyRuns: 5 });
                  setMoreModal(false);
                }}
                className="rounded-lg bg-amber-500 py-2.5 text-xs font-extrabold text-white"
              >
                +5 Penalty Runs
              </button>
              <button
                onClick={() => {
                  sendEvent({ kind: 'super_over_start', isSuperOver: true });
                  setMoreModal(false);
                  setOpenersModal(true);
                }}
                className="rounded-lg bg-purple-700 py-2.5 text-xs font-extrabold text-white"
              >
                Start Super Over
              </button>
            </div>

            {/* Retired Hurt */}
            <div className="space-y-2 rounded-lg border border-slate-200 p-3">
              <div className="text-xs font-extrabold text-slate-700">Retired Hurt</div>
              <div className="grid grid-cols-2 gap-2">
                <select
                  value={retireBatter}
                  onChange={(e) => setRetireBatter(e.target.value)}
                  className="rounded border p-1.5 text-xs"
                >
                  {[striker, nonStriker].filter(Boolean).map((b) => (
                    <option key={b!.playerId} value={b!.playerId}>
                      {b!.name}
                    </option>
                  ))}
                </select>
                <select
                  value={retireNext}
                  onChange={(e) => setRetireNext(e.target.value)}
                  className="rounded border p-1.5 text-xs"
                >
                  {availableBatters.map((id) => (
                    <option key={id} value={id}>
                      {playersMap[id]?.name || id}
                    </option>
                  ))}
                </select>
              </div>
              <button
                disabled={!retireBatter || !retireNext}
                onClick={() => {
                  sendEvent({ kind: 'retired_hurt', dismissedPlayerId: retireBatter, nextBatterId: retireNext });
                  setMoreModal(false);
                }}
                className="w-full rounded bg-slate-800 py-2 text-xs font-bold text-white disabled:opacity-40"
              >
                Confirm Retired Hurt
              </button>
            </div>

            {/* Batter Return */}
            {activeSnap.retiredHurtIds && activeSnap.retiredHurtIds.length > 0 && (
              <div className="space-y-2 rounded-lg border border-emerald-200 bg-emerald-50 p-3">
                <div className="text-xs font-extrabold text-emerald-800">Return Retired Hurt Batter</div>
                <div className="flex flex-wrap gap-2">
                  {activeSnap.retiredHurtIds.map((id) => (
                    <button
                      key={id}
                      onClick={() => {
                        sendEvent({ kind: 'batter_return', nextBatterId: id, nextBatterEnd: 'striker' });
                        setMoreModal(false);
                      }}
                      className="rounded bg-[#009270] px-3 py-1.5 text-xs font-bold text-white"
                    >
                      Return {playersMap[id]?.name || id}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Revise Overs / Target (Rain / DLS) */}
            <div className="space-y-2 rounded-lg border border-slate-200 p-3">
              <div className="text-xs font-extrabold text-slate-700">Revise Overs / Target (Rain / DLS)</div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="text-[11px] text-slate-500">Overs</label>
                  <input
                    type="number"
                    min={1}
                    value={revOvers}
                    onChange={(e) => setRevOvers(Number(e.target.value))}
                    className="w-full rounded border p-1.5 text-xs"
                  />
                </div>
                <div>
                  <label className="text-[11px] text-slate-500">Target (0 = keep)</label>
                  <input
                    type="number"
                    min={0}
                    value={revTarget}
                    onChange={(e) => setRevTarget(Number(e.target.value))}
                    className="w-full rounded border p-1.5 text-xs"
                  />
                </div>
              </div>
              <button
                onClick={() => {
                  sendEvent({
                    kind: 'target_revised',
                    payloadJson: JSON.stringify({ allocatedOvers: revOvers, target: revTarget }),
                  });
                  setMoreModal(false);
                }}
                className="w-full rounded bg-blue-600 py-2 text-xs font-bold text-white"
              >
                Apply Revised Target
              </button>
            </div>

            <button
              onClick={() => setMoreModal(false)}
              className="w-full rounded-lg border border-slate-300 py-2 text-xs font-bold"
            >
              Close
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
