import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ApiError, apiFetch } from '../lib/api';
import { enqueueBallEvent, listQueuedEvents, removeQueuedEvents } from '../lib/offlineQueue';
import { useMatchStream } from '../lib/sse';
import type { AuthUser, MatchLiveSnapshot, PlayerInfo } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { RecentBallsStrip } from '../components/RecentBallsStrip';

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
  const [endInningsModal, setEndInningsModal] = useState(false);
  const [endInningsReason, setEndInningsReason] = useState<'OVERS_COMPLETED' | 'ALL_OUT' | 'DECLARED' | 'ENDED_EARLY'>('OVERS_COMPLETED');
  const [endingInnings, setEndingInnings] = useState(false);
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

  const curInnCard = activeSnap.innings.find((i) => i.inningsNumber === activeSnap.currentInnings);
  const isInningsBreak = activeSnap.status === 'INNINGS_BREAK' || (Boolean(curInnCard?.isCompleted) && activeSnap.currentInnings % 2 === 1);
  const isMatchTied = activeSnap.resultType === 'TIE' || activeSnap.resultSummary === 'Match Tied' || activeSnap.resultSummary === 'Super Over Tied';
  const isMatchCompleted = activeSnap.status === 'COMPLETED';
  const nextInningsNum = isInningsBreak ? activeSnap.currentInnings + 1 : activeSnap.currentInnings;
  const nextBattingTeam = isInningsBreak ? activeSnap.bowlingTeam : activeSnap.battingTeam;
  const nextBowlingTeam = isInningsBreak ? activeSnap.battingTeam : activeSnap.bowlingTeam;
  const nextBatXI = nextBattingTeam.id === activeSnap.teamA.id ? activeSnap.teamAXi : activeSnap.teamBXi;
  const nextBowlXI = nextBowlingTeam.id === activeSnap.teamA.id ? activeSnap.teamAXi : activeSnap.teamBXi;

  const outIds = isInningsBreak
    ? new Set<string>()
    : new Set((curInnCard?.batters || []).filter((b) => b.status === 'OUT').map((b) => b.playerId));
  const activeIds = isInningsBreak ? new Set<string>() : new Set(activeSnap.batters.map((b) => b.playerId));
  const availableBatters = (nextBatXI?.length ? nextBatXI : Object.keys(playersMap).filter((id) => playersMap[id].teamId === nextBattingTeam.id))
    .filter((id) => !outIds.has(id) && !activeIds.has(id));
  const availableBowlers = nextBowlXI?.length
    ? nextBowlXI
    : Object.keys(playersMap).filter((id) => playersMap[id].teamId === nextBowlingTeam.id);

  const inningsLabel = (n: number) => (n === 1 ? '1st Innings' : n === 2 ? '2nd Innings' : `Super Over ${n >= 3 ? Math.ceil((n - 2) / 2) : ''}`.trim());
  const controlsLocked = activeSnap.needsOpeners || isInningsBreak || isMatchCompleted;
  const needsNewBowler = activeSnap.needsBowler && !controlsLocked;
  const ballControlsLocked = controlsLocked || needsNewBowler;
  const bowlerBallsMap: Record<string, { balls: number; overs: string; wickets: number; runs: number }> = {};
  for (const bw of curInnCard?.bowlers || []) {
    bowlerBallsMap[bw.playerId] = { balls: bw.balls, overs: bw.overs, wickets: bw.wickets, runs: bw.runs };
  }
  const maxBowlerBalls = activeSnap.currentInnings >= 3 ? 6 : activeSnap.maxOversPerBowler * 6;

  const striker = activeSnap.batters.find((b) => b.onStrike) || activeSnap.batters[0];
  const nonStriker = activeSnap.batters.find((b) => !b.onStrike) || activeSnap.batters[1];

  return (
    <div className="min-h-screen bg-slate-100 pb-[max(2.5rem,env(safe-area-inset-bottom))]">
      {/* Top Status Bar */}
      <header className="sticky top-0 z-30 bg-[#009270] px-3 pb-2.5 pt-[max(0.625rem,env(safe-area-inset-top))] text-white shadow">
        <div className="mx-auto flex max-w-xl items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="truncate text-xs font-bold text-emerald-100">
              {activeSnap.battingTeam.shortName} vs {activeSnap.bowlingTeam.shortName} • Inn {activeSnap.currentInnings}
            </div>
            <div className="flex items-baseline gap-2">
              <span className="text-2xl font-black tabular-nums">
                {activeSnap.score.runs}/{activeSnap.score.wickets}
              </span>
              <span className="text-sm font-bold tabular-nums">({activeSnap.score.overs || '0.0'} ov)</span>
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

        {/* Match Completed / Tied / Innings Break / Needs Openers Banner */}
        {isMatchCompleted ? (
          <div className="space-y-3 rounded-2xl border border-emerald-200 bg-white p-5 text-center shadow-sm">
            <div className="inline-flex rounded-full bg-emerald-100 px-3 py-1 text-[11px] font-extrabold uppercase tracking-wider text-emerald-800">
              Match Completed
            </div>
            <div className="text-base font-extrabold text-slate-900">
              {activeSnap.resultSummary || 'Result Recorded'}
            </div>
            <div className="flex flex-wrap justify-center gap-2 pt-1">
              <Link
                to={`/match/${activeSnap.matchId}`}
                className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-bold text-white hover:bg-slate-800"
              >
                View Full Scorecard ↗
              </Link>
              <Link
                to="/admin"
                className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-bold text-slate-700 hover:bg-slate-50"
              >
                Set POTM in Admin
              </Link>
            </div>
          </div>
        ) : isMatchTied && curInnCard?.isCompleted ? (
          <div className="space-y-3 rounded-2xl border border-purple-200 bg-purple-50 p-5 text-center shadow-sm">
            <div className="inline-flex rounded-full bg-purple-200 px-3 py-1 text-[11px] font-extrabold uppercase tracking-wider text-purple-900">
              {activeSnap.resultSummary}
            </div>
            <p className="text-xs font-medium text-purple-800">
              Both teams finished level. Start a Super Over or finalize the match as Tied in Admin.
            </p>
            <div className="flex flex-wrap justify-center gap-2">
              <button
                onClick={async () => {
                  await sendEvent({ kind: 'super_over_start', isSuperOver: true });
                  setSelStriker('');
                  setSelNonStriker('');
                  setSelBowler('');
                  setOpenersModal(true);
                }}
                className="rounded-lg bg-purple-700 px-4 py-2.5 text-xs font-extrabold text-white hover:bg-purple-800"
              >
                Start Super Over →
              </button>
              <Link
                to="/admin"
                className="rounded-lg border border-purple-300 bg-white px-4 py-2.5 text-xs font-bold text-purple-900"
              >
                Finalize as Tied
              </Link>
            </div>
          </div>
        ) : isInningsBreak ? (
          <div className="space-y-3 rounded-2xl border-2 border-[#009270] bg-white p-5 shadow-sm">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="rounded-full bg-amber-100 px-3 py-1 text-[11px] font-extrabold uppercase tracking-wider text-amber-800">
                Innings Break
              </span>
              <span className="text-xs font-bold text-slate-500">
                {inningsLabel(activeSnap.currentInnings)} Complete
              </span>
            </div>
            <div className="flex items-center justify-between rounded-xl bg-slate-50 p-3">
              <div className="flex items-center gap-2.5">
                <Avatar src={activeSnap.battingTeam.logoUrl} name={activeSnap.battingTeam.shortName} size={34} />
                <div>
                  <div className="text-xs font-bold text-slate-500">{activeSnap.battingTeam.name}</div>
                  <div className="text-xl font-black tabular-nums text-slate-900">
                    {activeSnap.score.runs}/{activeSnap.score.wickets}{' '}
                    <span className="text-xs font-semibold text-slate-500">({activeSnap.score.overs} ov)</span>
                  </div>
                </div>
              </div>
              <div className="text-right">
                <div className="text-[10px] font-extrabold uppercase tracking-wider text-slate-400">Target</div>
                <div className="text-2xl font-black tabular-nums text-[#009270]">{activeSnap.score.runs + 1}</div>
                <div className="text-[11px] font-semibold text-slate-500">for {nextBattingTeam.shortName}</div>
              </div>
            </div>
            <button
              onClick={() => {
                setSelStriker('');
                setSelNonStriker('');
                setSelBowler('');
                setOpenersModal(true);
              }}
              className="w-full rounded-xl bg-[#009270] py-3.5 text-sm font-extrabold text-white shadow hover:bg-[#007a5e]"
            >
              Start {inningsLabel(nextInningsNum)} — Pick Openers & Bowler →
            </button>
          </div>
        ) : (
          activeSnap.needsOpeners && (
            <button
              onClick={() => {
                setSelStriker('');
                setSelNonStriker('');
                setSelBowler('');
                setOpenersModal(true);
              }}
              className="w-full rounded-xl bg-slate-900 py-4 text-sm font-extrabold text-white shadow hover:bg-slate-800"
            >
              Start {inningsLabel(nextInningsNum)} — Select Openers & Bowler
            </button>
          )
        )}

        {/* Over Complete Banner */}
        {needsNewBowler && (
          <button
            onClick={() => setBowlerModal(true)}
            className="flex w-full items-center justify-between rounded-xl border-2 border-amber-400 bg-amber-50 px-4 py-3 text-left shadow-sm transition hover:bg-amber-100"
          >
            <div>
              <div className="text-xs font-extrabold uppercase tracking-wide text-amber-800">
                Over Complete ({activeSnap.score.overs} ov)
              </div>
              <div className="text-sm font-bold text-slate-900">
                Tap to select next bowler{activeSnap.bowler ? ` (not ${activeSnap.bowler.name})` : ''}
              </div>
            </div>
            <span className="rounded-lg bg-amber-500 px-3 py-1.5 text-xs font-black text-white">
              Pick →
            </span>
          </button>
        )}

        {/* Current Crease Card */}
        {!activeSnap.needsOpeners && !isInningsBreak && (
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
              <div className="mt-2 border-t border-slate-100 pt-2">
                <RecentBallsStrip balls={activeSnap.recentBalls} limit={12} showOverLabels />
              </div>
            )}
          </div>
        )}

        {/* Giant One-Tap Scoring Keypad */}
        <div className="grid grid-cols-3 gap-2.5">
          {[0, 1, 2, 3, 4, 6].map((runs) => (
            <button
              key={runs}
              disabled={ballControlsLocked}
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
              disabled={ballControlsLocked}
              onClick={() => setExtraModal(ex)}
              className="min-h-[52px] rounded-xl bg-amber-500 text-xs font-black uppercase text-white shadow-xs active:scale-95 disabled:opacity-40"
            >
              {ex}
            </button>
          ))}
          <button
            disabled={ballControlsLocked}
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
            disabled={activeSnap.lastSeq === 0}
            onClick={handleUndo}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800 active:scale-95 disabled:opacity-40"
          >
            ↶ Undo Ball
          </button>
          <button
            disabled={controlsLocked}
            onClick={() => sendEvent({ kind: 'strike_swap' })}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800 disabled:opacity-40"
          >
            ⇄ Swap Strike
          </button>
          <button
            disabled={controlsLocked}
            onClick={() => setBowlerModal(true)}
            className="min-h-[48px] rounded-xl border border-slate-300 bg-white text-xs font-bold text-slate-800 disabled:opacity-40"
          >
            Change Bowler
          </button>
          <button
            disabled={isInningsBreak || isMatchCompleted || activeSnap.needsOpeners}
            onClick={() => {
              const oversDone = activeSnap.score.balls >= activeSnap.oversLimit * 6;
              setEndInningsReason(oversDone ? 'OVERS_COMPLETED' : 'ENDED_EARLY');
              setEndInningsModal(true);
            }}
            className="min-h-[48px] rounded-xl border border-red-200 bg-red-50 text-xs font-bold text-red-700 hover:bg-red-100 disabled:opacity-40"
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
            className="col-span-2 flex min-h-[50px] w-full flex-col items-center justify-center rounded-xl bg-slate-900 px-3 py-2 text-center text-white shadow-xs active:scale-[0.99] sm:col-span-4"
          >
            <span className="text-xs font-extrabold tracking-wide">More Actions</span>
            <span className="text-[10px] font-medium text-slate-300">
              Retired Hurt • +5 Penalty • Rain/DLS • Super Over
            </span>
          </button>
        </div>
      </main>

      {/* End Innings Confirmation Modal */}
      {endInningsModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
          onClick={() => !endingInnings && setEndInningsModal(false)}
        >
          <div
            className="w-full max-w-md overflow-hidden rounded-2xl bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-slate-200 bg-slate-900 px-5 py-3.5 text-white">
              <div>
                <div className="text-[10px] font-extrabold uppercase tracking-wider text-amber-300">
                  Confirm Innings Transition
                </div>
                <h2 className="text-base font-extrabold">End {inningsLabel(activeSnap.currentInnings)}?</h2>
              </div>
              <button
                type="button"
                disabled={endingInnings}
                onClick={() => setEndInningsModal(false)}
                className="flex h-8 w-8 items-center justify-center rounded-lg bg-white/10 text-lg font-bold text-white hover:bg-white/20 disabled:opacity-40"
              >
                ×
              </button>
            </div>

            <div className="space-y-4 p-5">
              <div className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50 p-3.5">
                <div className="flex items-center gap-2.5">
                  <Avatar src={activeSnap.battingTeam.logoUrl} name={activeSnap.battingTeam.shortName} size={36} />
                  <div>
                    <div className="text-xs font-bold text-slate-500">{activeSnap.battingTeam.name}</div>
                    <div className="text-2xl font-black tabular-nums text-slate-900">
                      {activeSnap.score.runs}/{activeSnap.score.wickets}
                    </div>
                  </div>
                </div>
                <div className="text-right text-xs">
                  <div className="font-extrabold tabular-nums text-slate-800">{activeSnap.score.overs} ov</div>
                  <div className="text-slate-500">CRR {activeSnap.crr}</div>
                </div>
              </div>

              <div>
                <label className="text-[11px] font-extrabold uppercase tracking-wider text-slate-500">
                  Reason for Ending Innings
                </label>
                <div className="mt-1.5 grid grid-cols-2 gap-2">
                  {(
                    [
                      { key: 'OVERS_COMPLETED', label: 'Overs Completed' },
                      { key: 'ALL_OUT', label: 'All Out' },
                      { key: 'DECLARED', label: 'Declared' },
                      { key: 'ENDED_EARLY', label: 'Ended Early' },
                    ] as const
                  ).map((r) => (
                    <button
                      key={r.key}
                      type="button"
                      onClick={() => setEndInningsReason(r.key)}
                      className={`rounded-lg border px-3 py-2 text-xs font-bold transition ${
                        endInningsReason === r.key
                          ? 'border-[#009270] bg-emerald-50 text-emerald-900'
                          : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                      }`}
                    >
                      {r.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-xs font-semibold text-emerald-900">
                {activeSnap.currentInnings % 2 === 1 ? (
                  <>
                    Target for <strong>{activeSnap.bowlingTeam.name}</strong>:{' '}
                    <strong className="tabular-nums">{activeSnap.score.runs + 1} runs</strong> in{' '}
                    {activeSnap.currentInnings >= 3 ? '1 over (Super Over)' : `${activeSnap.oversLimit} overs`}.
                  </>
                ) : activeSnap.target && activeSnap.score.runs >= activeSnap.target ? (
                  <>
                    Match Result: <strong>{activeSnap.battingTeam.name}</strong> wins the chase!
                  </>
                ) : activeSnap.target && activeSnap.score.runs === activeSnap.target - 1 ? (
                  <>Scores are level — match will be marked <strong>Tied</strong> (Super Over available).</>
                ) : activeSnap.target ? (
                  <>
                    Match Result: <strong>{activeSnap.bowlingTeam.name}</strong> wins by{' '}
                    <strong className="tabular-nums">{activeSnap.target - 1 - activeSnap.score.runs} runs</strong>.
                  </>
                ) : (
                  <>This will mark the innings complete. You can Undo anytime if tapped by mistake.</>
                )}
              </div>

              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={endingInnings}
                  onClick={() => setEndInningsModal(false)}
                  className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-50 disabled:opacity-40"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={endingInnings}
                  onClick={async () => {
                    setEndingInnings(true);
                    const reasonLabel = endInningsReason.replace('_', ' ').toLowerCase();
                    await sendEvent({
                      kind: 'innings_end',
                      innings: activeSnap.currentInnings,
                      customNote: `Innings ended (${reasonLabel})`,
                    });
                    setEndingInnings(false);
                    setEndInningsModal(false);
                  }}
                  className="flex-1 rounded-lg bg-red-600 py-2.5 text-xs font-extrabold text-white hover:bg-red-700 disabled:opacity-40"
                >
                  {endingInnings ? 'Ending…' : 'Confirm End Innings'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Openers Modal */}
      {openersModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
          onClick={() => setOpenersModal(false)}
        >
          <div
            className="max-h-[88vh] w-full max-w-md overflow-hidden rounded-2xl bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between bg-slate-900 px-5 py-3.5 text-white">
              <div>
                <div className="text-[10px] font-extrabold uppercase tracking-wider text-emerald-300">
                  {nextBattingTeam.shortName} batting • {nextBowlingTeam.shortName} bowling
                </div>
                <h2 className="text-base font-extrabold">Start {inningsLabel(nextInningsNum)}</h2>
              </div>
              <button
                type="button"
                onClick={() => setOpenersModal(false)}
                className="flex h-8 w-8 items-center justify-center rounded-lg bg-white/10 text-lg font-bold text-white hover:bg-white/20"
              >
                ×
              </button>
            </div>
            <div className="space-y-3 overflow-y-auto p-5">
              <div className="space-y-2.5">
                <div>
                  <label className="text-xs font-bold text-slate-600">Striker ({nextBattingTeam.shortName})</label>
                  <select
                    value={selStriker}
                    onChange={(e) => setSelStriker(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 p-2.5 text-sm"
                  >
                    <option value="">-- Pick Striker --</option>
                    {availableBatters.map((id) => (
                      <option key={id} value={id}>
                        {playersMap[id]?.name || id}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="text-xs font-bold text-slate-600">Non-Striker ({nextBattingTeam.shortName})</label>
                  <select
                    value={selNonStriker}
                    onChange={(e) => setSelNonStriker(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 p-2.5 text-sm"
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
                </div>

                <div>
                  <label className="text-xs font-bold text-slate-600">Opening Bowler ({nextBowlingTeam.shortName})</label>
                  <select
                    value={selBowler}
                    onChange={(e) => setSelBowler(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 p-2.5 text-sm"
                  >
                    <option value="">-- Pick Bowler --</option>
                    {availableBowlers.map((id) => (
                      <option key={id} value={id}>
                        {playersMap[id]?.name || id}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div className="flex gap-2 pt-2">
                <button
                  onClick={() => setOpenersModal(false)}
                  className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold text-slate-700"
                >
                  Cancel
                </button>
                <button
                  disabled={!selStriker || !selNonStriker || !selBowler}
                  onClick={async () => {
                    await sendEvent({
                      kind: 'openers_set',
                      innings: nextInningsNum,
                      isSuperOver: nextInningsNum >= 3,
                      strikerId: selStriker,
                      nonStrikerId: selNonStriker,
                      bowlerId: selBowler,
                    });
                    setSelStriker('');
                    setSelNonStriker('');
                    setSelBowler('');
                    setOpenersModal(false);
                  }}
                  className="flex-1 rounded-lg bg-[#009270] py-2.5 text-xs font-extrabold text-white hover:bg-[#007a5e] disabled:opacity-40"
                >
                  Start {inningsLabel(nextInningsNum)}
                </button>
              </div>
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
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
          onClick={() => setBowlerModal(false)}
        >
          <div
            className="max-h-[85vh] w-full max-w-md space-y-3 overflow-y-auto rounded-2xl bg-white p-4 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div>
              <h2 className="text-base font-extrabold text-slate-900">Select Next Bowler</h2>
              <p className="text-[11px] text-slate-500">
                Max {activeSnap.currentInnings >= 3 ? 1 : activeSnap.maxOversPerBowler} overs per bowler • No consecutive overs
              </p>
            </div>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {availableBowlers.map((id) => {
                const stat = bowlerBallsMap[id];
                const isLastBowler = id === activeSnap.lastCompletedOverBowlerId;
                const quotaFull = maxBowlerBalls > 0 && (stat?.balls || 0) >= maxBowlerBalls;
                const disabled = isLastBowler || quotaFull;
                const p = playersMap[id];
                return (
                  <button
                    key={id}
                    disabled={disabled}
                    onClick={async () => {
                      await sendEvent({ kind: 'bowler_change', bowlerId: id });
                      setBowlerModal(false);
                    }}
                    className="flex items-center justify-between gap-2 rounded-xl border border-slate-200 p-2.5 text-left transition hover:border-[#009270] hover:bg-emerald-50/40 disabled:bg-slate-50 disabled:opacity-45"
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <Avatar src={p?.photoSmUrl} name={p?.name || id} size={30} />
                      <div className="min-w-0">
                        <div className="truncate text-xs font-bold text-slate-900">{p?.name || id}</div>
                        <div className="text-[10px] font-medium text-slate-500">
                          {isLastBowler
                            ? 'Just bowled'
                            : quotaFull
                            ? 'Max overs reached'
                            : stat
                            ? `${stat.wickets}-${stat.runs} (${stat.overs} ov)`
                            : '0.0 ov bowled'}
                        </div>
                      </div>
                    </div>
                  </button>
                );
              })}
            </div>
            <button
              onClick={() => setBowlerModal(false)}
              className="w-full rounded-lg border border-slate-300 py-2 text-xs font-bold text-slate-700"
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
