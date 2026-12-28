import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import { useMatchStream, useTournamentStream } from '../lib/sse';
import type { MatchLiveSnapshot, PlayerInfo, Sponsor } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { BallChipPill } from '../components/BallChipPill';
import { Navbar } from '../components/Navbar';
import { SponsorBanner } from '../components/SponsorBanner';

type Tab = 'live' | 'scorecard' | 'commentary' | 'overs' | 'squads';

export function MatchCenterPage() {
  const { id } = useParams<{ id: string }>();
  const [initial, setInitial] = useState<MatchLiveSnapshot | null>(null);
  const [tab, setTab] = useState<Tab>('live');
  const [commFilter, setCommFilter] = useState<'all' | 'wickets' | 'boundaries'>('all');
  const [squads, setSquads] = useState<{ a: PlayerInfo[]; b: PlayerInfo[] }>({ a: [], b: [] });
  const [sponsors, setSponsors] = useState<Sponsor[]>([]);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    apiFetch<{ sponsors: Sponsor[] }>('/api/sponsors').then((r) => setSponsors(r.sponsors || [])).catch(() => {});
  }, []);

  useTournamentStream(() => {}, undefined, undefined, (sp) => setSponsors(sp));

  useEffect(() => {
    if (!id) return;
    apiFetch<MatchLiveSnapshot>(`/api/matches/${id}`)
      .then((snap) => {
        setInitial(snap);
        Promise.all([
          apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamA.id}`),
          apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamB.id}`),
        ])
          .then(([ta, tb]) => setSquads({ a: ta.players || [], b: tb.players || [] }))
          .catch(() => {});
      })
      .catch((e) => setError(e.message));
  }, [id]);

  const { snapshot, status: sseStatus } = useMatchStream(id, initial);

  if (error) {
    return (
      <div className="min-h-screen bg-[#F3F5F7]">
        <Navbar sseStatus={sseStatus} />
        <div className="mx-auto max-w-4xl p-4 text-red-700">{error}</div>
      </div>
    );
  }

  if (!snapshot) {
    return (
      <div className="min-h-screen bg-[#F3F5F7]">
        <Navbar sseStatus={sseStatus} />
        <div className="mx-auto max-w-4xl p-6 text-sm text-slate-500">Loading Match Center…</div>
      </div>
    );
  }

  const filteredComm = (snapshot.recentCommentary || []).filter((c) => {
    if (commFilter === 'wickets') return c.kind === 'wicket' || c.badges?.includes('WICKET');
    if (commFilter === 'boundaries') return c.kind === 'four' || c.kind === 'six';
    return true;
  });

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar sseStatus={sseStatus} />

      <main className="mx-auto max-w-5xl space-y-4 px-3 py-4 sm:px-4">
        {/* Sticky Cricbuzz Score Header */}
        <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
            <span className="font-semibold">
              Match #{snapshot.matchNumber} • {snapshot.stage} • {snapshot.venue}
            </span>
            <div className="flex items-center gap-2">
              <button
                onClick={() => {
                  const url = window.location.href;
                  if (navigator.share) {
                    navigator.share({ title: `${snapshot.teamA.shortName} vs ${snapshot.teamB.shortName} — RPL 2026–27`, url }).catch(() => {});
                  } else {
                    navigator.clipboard?.writeText(url);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 2000);
                  }
                }}
                className="rounded border border-slate-200 px-2 py-0.5 text-[11px] font-semibold text-slate-600 hover:bg-slate-50"
              >
                {copied ? 'Copied!' : 'Share'}
              </button>
              <Link
                to={`/overlay/${snapshot.matchId}`}
                className="rounded border border-slate-200 px-2 py-0.5 text-[11px] font-semibold text-slate-600 hover:bg-slate-50"
              >
                Overlay
              </Link>
              <Link
                to={`/scorer/${snapshot.matchId}`}
                className="rounded bg-[#009270] px-2.5 py-0.5 text-[11px] font-semibold text-white hover:bg-[#007a5e]"
              >
                Scorer Pad
              </Link>
            </div>
          </div>

          <div className="mt-3 flex flex-wrap items-end justify-between gap-4">
            <div className="flex items-center gap-3">
              <Avatar src={snapshot.battingTeam.logoUrl} name={snapshot.battingTeam.name} size={48} />
              <div>
                <div className="flex items-center gap-2">
                  <h1 className="text-lg font-extrabold text-slate-900 sm:text-xl">{snapshot.battingTeam.name}</h1>
                  {snapshot.isFreeHit && (
                    <span className="animate-pulse rounded bg-amber-500 px-2 py-0.5 text-[11px] font-extrabold text-white">
                      FREE HIT
                    </span>
                  )}
                </div>
                <div className="flex items-baseline gap-2.5">
                  <span className="text-3xl font-black tabular-nums text-slate-900">
                    {snapshot.score.runs}/{snapshot.score.wickets}
                  </span>
                  <span className="text-base font-bold tabular-nums text-slate-600">({snapshot.score.overs} ov)</span>
                </div>
              </div>
            </div>

            <div className="flex gap-4 text-xs tabular-nums">
              <div>
                <div className="text-slate-400">CRR</div>
                <div className="text-sm font-bold text-slate-800">{snapshot.crr}</div>
              </div>
              {snapshot.rrr && (
                <div>
                  <div className="text-slate-400">RRR</div>
                  <div className="text-sm font-bold text-red-600">{snapshot.rrr}</div>
                </div>
              )}
              {snapshot.target && (
                <div>
                  <div className="text-slate-400">Target</div>
                  <div className="text-sm font-bold text-slate-800">{snapshot.target}</div>
                </div>
              )}
            </div>
          </div>

          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2.5">
            <div className="text-sm font-semibold text-[#009270]">
              {snapshot.resultSummary ||
                snapshot.equation ||
                snapshot.tossSummary ||
                (snapshot.status === 'UPCOMING' && snapshot.scheduledAt > 0
                  ? `Starts ${new Intl.DateTimeFormat('en-GB', {
                      day: 'numeric',
                      month: 'short',
                      hour: 'numeric',
                      minute: '2-digit',
                      hour12: true,
                      timeZone: 'Asia/Dhaka',
                    }).format(new Date(snapshot.scheduledAt * 1000))} • Overs limit: ${snapshot.oversLimit}`
                  : `Overs limit: ${snapshot.oversLimit}`)}
            </div>
            {snapshot.recentBalls && snapshot.recentBalls.length > 0 && (
              <div className="flex items-center gap-1.5 overflow-x-auto">
                {snapshot.recentBalls.slice(-8).map((c) => (
                  <BallChipPill key={c.seq} chip={c} />
                ))}
              </div>
            )}
          </div>
          {snapshot.potmPlayerId && (() => {
            const potm = [...squads.a, ...squads.b].find((p) => p.id === snapshot.potmPlayerId);
            if (!potm) return null;
            return (
              <Link
                to={`/players/${potm.id}`}
                className="mt-2.5 flex items-center gap-2.5 rounded-lg bg-amber-50 px-3 py-2 text-xs font-bold text-amber-900"
              >
                <Avatar src={potm.photoSmUrl} name={potm.name} size={28} />
                <span>Player of the Match: {potm.name}</span>
              </Link>
            );
          })()}
        </section>

        <SponsorBanner sponsors={sponsors} placement="MATCH" />

        {/* 5-Tab Bar */}
        <div className="flex gap-1 overflow-x-auto rounded-lg border border-slate-200 bg-white p-1">
          {(['live', 'scorecard', 'commentary', 'overs', 'squads'] as Tab[]).map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              className={`flex-1 whitespace-nowrap rounded-md px-3 py-2 text-xs font-bold uppercase tracking-wide transition sm:text-sm ${
                tab === t ? 'bg-[#009270] text-white' : 'text-slate-600 hover:bg-slate-100'
              }`}
            >
              {t}
            </button>
          ))}
        </div>

        {/* Tab 1: Live */}
        {tab === 'live' && (
          <div className="space-y-4">
            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-slate-100 text-xs text-slate-500">
                    <th className="py-2 font-semibold">Batter</th>
                    <th className="py-2 text-right font-semibold">R</th>
                    <th className="py-2 text-right font-semibold">B</th>
                    <th className="py-2 text-right font-semibold">4s</th>
                    <th className="py-2 text-right font-semibold">6s</th>
                    <th className="py-2 text-right font-semibold">SR</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {snapshot.batters.map((b) => (
                    <tr key={b.playerId}>
                      <td className="py-2.5 font-semibold text-slate-900">
                        <Link to={`/players/${b.playerId}`} className="flex items-center gap-2 hover:text-[#009270]">
                          <Avatar src={b.photoUrl} name={b.name} size={28} />
                          <span>
                            {b.name} {b.onStrike && <span className="text-[#009270]">*</span>}
                          </span>
                        </Link>
                      </td>
                      <td className="py-2.5 text-right font-bold tabular-nums">{b.runs}</td>
                      <td className="py-2.5 text-right tabular-nums text-slate-600">{b.balls}</td>
                      <td className="py-2.5 text-right tabular-nums text-slate-600">{b.fours}</td>
                      <td className="py-2.5 text-right tabular-nums text-slate-600">{b.sixes}</td>
                      <td className="py-2.5 text-right tabular-nums text-slate-600">{b.sr}</td>
                    </tr>
                  ))}
                </tbody>
              </table>

              {snapshot.bowler && (
                <table className="mt-4 w-full border-t border-slate-200 text-left text-sm">
                  <thead>
                    <tr className="border-b border-slate-100 text-xs text-slate-500">
                      <th className="py-2 font-semibold">Bowler</th>
                      <th className="py-2 text-right font-semibold">O</th>
                      <th className="py-2 text-right font-semibold">M</th>
                      <th className="py-2 text-right font-semibold">R</th>
                      <th className="py-2 text-right font-semibold">W</th>
                      <th className="py-2 text-right font-semibold">ECON</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td className="py-2.5 font-semibold text-slate-900">
                        <Link to={`/players/${snapshot.bowler.playerId}`} className="flex items-center gap-2 hover:text-[#009270]">
                          <Avatar src={snapshot.bowler.photoUrl} name={snapshot.bowler.name} size={28} />
                          <span>{snapshot.bowler.name}</span>
                        </Link>
                      </td>
                      <td className="py-2.5 text-right tabular-nums">{snapshot.bowler.overs}</td>
                      <td className="py-2.5 text-right tabular-nums">{snapshot.bowler.maidens}</td>
                      <td className="py-2.5 text-right tabular-nums">{snapshot.bowler.runs}</td>
                      <td className="py-2.5 text-right font-bold tabular-nums">{snapshot.bowler.wickets}</td>
                      <td className="py-2.5 text-right tabular-nums">{snapshot.bowler.econ}</td>
                    </tr>
                  </tbody>
                </table>
              )}

              <div className="mt-3 flex flex-wrap gap-4 border-t border-slate-100 pt-2.5 text-xs text-slate-600">
                {snapshot.partnership && (
                  <span>
                    <strong>Partnership:</strong> {snapshot.partnership.runs} ({snapshot.partnership.balls})
                  </span>
                )}
                {snapshot.lastWicket && (
                  <span>
                    <strong>Last Wicket:</strong> {snapshot.lastWicket.name}{' '}
                    {snapshot.lastWicket.runs}({snapshot.lastWicket.balls}) — {snapshot.lastWicket.howOut} (
                    {snapshot.lastWicket.scoreAtFall})
                  </span>
                )}
              </div>
            </div>

            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <h3 className="mb-3 text-sm font-bold text-slate-900">Live Commentary</h3>
              <div className="space-y-2.5">
                {snapshot.recentCommentary.slice(0, 8).map((c) => (
                  <div key={c.seq} className="flex items-start gap-3 border-b border-slate-100 pb-2 last:border-0">
                    <span className="mt-0.5 rounded bg-slate-100 px-2 py-0.5 text-xs font-bold tabular-nums text-slate-700">
                      {c.overLabel}
                    </span>
                    <div className="text-sm text-slate-800 font-bn">
                      {c.text}
                      {c.customNote && <div className="mt-0.5 text-xs italic text-slate-500">{c.customNote}</div>}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* Tab 2: Scorecard */}
        {tab === 'scorecard' && (
          <div className="space-y-4">
            {snapshot.innings.map((inn) => (
              <div key={inn.inningsNumber} className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
                <div className="mb-3 flex items-center justify-between border-b border-slate-100 pb-2">
                  <h3 className="text-sm font-extrabold text-slate-900">
                    {inn.battingTeam.name} {inn.isSuperOver ? '(Super Over)' : `Innings ${inn.inningsNumber}`}
                  </h3>
                  <span className="text-base font-extrabold tabular-nums text-[#009270]">
                    {inn.runs}/{inn.wickets} ({inn.overs} ov)
                  </span>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs sm:text-sm">
                    <thead>
                      <tr className="border-b border-slate-100 text-slate-500">
                        <th className="py-2">Batter</th>
                        <th className="py-2">Dismissal</th>
                        <th className="py-2 text-right">R</th>
                        <th className="py-2 text-right">B</th>
                        <th className="py-2 text-right">4s</th>
                        <th className="py-2 text-right">6s</th>
                        <th className="py-2 text-right">SR</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {(inn.batters || []).map((b) => (
                        <tr key={b.playerId}>
                          <td className="py-2 font-semibold text-slate-900">
                            <Link to={`/players/${b.playerId}`} className="hover:text-[#009270]">
                              {b.name}
                            </Link>
                          </td>
                          <td className="py-2 text-xs text-slate-500">{b.howOut}</td>
                          <td className="py-2 text-right font-bold tabular-nums">{b.runs}</td>
                          <td className="py-2 text-right tabular-nums">{b.balls}</td>
                          <td className="py-2 text-right tabular-nums">{b.fours}</td>
                          <td className="py-2 text-right tabular-nums">{b.sixes}</td>
                          <td className="py-2 text-right tabular-nums">{b.sr}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div className="mt-2 flex flex-wrap justify-between gap-2 bg-slate-50 px-3 py-2 text-xs">
                  <span>
                    <strong>Extras:</strong> {inn.extras.total} (b {inn.extras.byes}, lb {inn.extras.legByes}, w{' '}
                    {inn.extras.wides}, nb {inn.extras.noBalls}, p {inn.extras.penalty})
                  </span>
                  <span className="font-bold tabular-nums">
                    Total: {inn.runs}/{inn.wickets} ({inn.overs} Overs)
                  </span>
                </div>

                {inn.didNotBat && inn.didNotBat.length > 0 && (
                  <div className="mt-2 text-xs text-slate-600">
                    <strong>Did not bat:</strong> {inn.didNotBat.map((p) => p.name).join(', ')}
                  </div>
                )}

                {inn.fallOfWickets && inn.fallOfWickets.length > 0 && (
                  <div className="mt-2 text-xs text-slate-600">
                    <strong>Fall of Wickets:</strong>{' '}
                    {inn.fallOfWickets.map((f) => `${f.score}-${f.wicketNum} (${f.name}, ${f.over})`).join(', ')}
                  </div>
                )}

                <div className="mt-4 overflow-x-auto border-t border-slate-200 pt-3">
                  <table className="w-full text-left text-xs sm:text-sm">
                    <thead>
                      <tr className="border-b border-slate-100 text-slate-500">
                        <th className="py-2">Bowler</th>
                        <th className="py-2 text-right">O</th>
                        <th className="py-2 text-right">M</th>
                        <th className="py-2 text-right">R</th>
                        <th className="py-2 text-right">W</th>
                        <th className="py-2 text-right">NB</th>
                        <th className="py-2 text-right">WD</th>
                        <th className="py-2 text-right">ECON</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {(inn.bowlers || []).map((bw) => (
                        <tr key={bw.playerId}>
                          <td className="py-2 font-semibold text-slate-900">{bw.name}</td>
                          <td className="py-2 text-right tabular-nums">{bw.overs}</td>
                          <td className="py-2 text-right tabular-nums">{bw.maidens}</td>
                          <td className="py-2 text-right tabular-nums">{bw.runs}</td>
                          <td className="py-2 text-right font-bold tabular-nums">{bw.wickets}</td>
                          <td className="py-2 text-right tabular-nums">{bw.noBalls}</td>
                          <td className="py-2 text-right tabular-nums">{bw.wides}</td>
                          <td className="py-2 text-right tabular-nums">{bw.econ}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            ))}
          </div>
        )}

        {/* Tab 3: Commentary */}
        {tab === 'commentary' && (
          <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
            <div className="mb-3 flex gap-2">
              {(['all', 'wickets', 'boundaries'] as const).map((f) => (
                <button
                  key={f}
                  onClick={() => setCommFilter(f)}
                  className={`rounded-full px-3 py-1 text-xs font-semibold capitalize ${
                    commFilter === f ? 'bg-[#009270] text-white' : 'bg-slate-100 text-slate-600'
                  }`}
                >
                  {f}
                </button>
              ))}
            </div>
            <div className="space-y-3">
              {filteredComm.map((c) => (
                <div key={c.seq} className="flex items-start gap-3 border-b border-slate-100 pb-2.5 last:border-0">
                  <span className="rounded bg-slate-100 px-2 py-0.5 text-xs font-bold tabular-nums text-slate-700">
                    {c.overLabel}
                  </span>
                  <div className="flex-1 text-sm text-slate-800 font-bn">
                    {c.text}
                    {c.badges && c.badges.length > 0 && (
                      <span className="ml-2 inline-flex gap-1">
                        {c.badges.map((b) => (
                          <span key={b} className="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-bold text-emerald-800">
                            {b}
                          </span>
                        ))}
                      </span>
                    )}
                    {c.customNote && <div className="mt-0.5 text-xs italic text-slate-500">{c.customNote}</div>}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Tab 4: Overs + Manhattan Chart */}
        {tab === 'overs' && (
          <div className="space-y-4">
            {(snapshot.oversGrid || []).length > 0 && (
              <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
                <h3 className="mb-3 text-xs font-extrabold uppercase tracking-wide text-slate-500">
                  Runs Per Over (Manhattan)
                </h3>
                <div className="flex h-36 items-end gap-1.5 overflow-x-auto border-b border-slate-200 pb-1">
                  {(() => {
                    const maxRuns = Math.max(12, ...(snapshot.oversGrid || []).map((o) => o.runsInOver));
                    return (snapshot.oversGrid || []).map((ov) => {
                      const pct = Math.max(8, Math.round((ov.runsInOver / maxRuns) * 100));
                      return (
                        <div key={`bar-${ov.innings}-${ov.overNumber}`} className="flex min-w-[26px] flex-col items-center gap-1">
                          <span className="text-[10px] font-bold tabular-nums text-slate-600">{ov.runsInOver}</span>
                          <div
                            style={{ height: `${pct}%` }}
                            className={`w-5 rounded-t ${ov.innings === 1 ? 'bg-[#009270]' : 'bg-blue-600'} relative`}
                          >
                            {ov.wickets > 0 && (
                              <span className="absolute -top-2 left-1/2 h-2 w-2 -translate-x-1/2 rounded-full bg-red-600" />
                            )}
                          </div>
                          <span className="text-[10px] tabular-nums text-slate-400">
                            {ov.innings}.{ov.overNumber}
                          </span>
                        </div>
                      );
                    });
                  })()}
                </div>
              </div>
            )}
            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <div className="space-y-2.5">
                {(snapshot.oversGrid || []).map((ov) => (
                  <div
                    key={`${ov.innings}-${ov.overNumber}`}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-100 bg-slate-50 p-2.5"
                  >
                    <div className="text-xs font-bold text-slate-700">
                      Inn {ov.innings} • Ov {ov.overNumber} ({ov.bowlerName}) —{' '}
                      <span className="text-[#009270] tabular-nums">{ov.runsInOver} runs</span>
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {ov.balls.map((b) => (
                        <BallChipPill key={b.seq} chip={b} />
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* Tab 5: Squads */}
        {tab === 'squads' && (
          <div className="grid gap-4 sm:grid-cols-2">
            {[
              { team: snapshot.teamA, players: squads.a, xi: snapshot.teamAXi },
              { team: snapshot.teamB, players: squads.b, xi: snapshot.teamBXi },
            ].map((side) => (
              <div key={side.team.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
                <div className="mb-3 flex items-center gap-2.5 border-b border-slate-100 pb-2">
                  <Avatar src={side.team.logoUrl} name={side.team.name} size={32} />
                  <h3 className="text-sm font-extrabold text-slate-900">{side.team.name}</h3>
                </div>
                <div className="space-y-2">
                  {side.players.map((p) => {
                    const inXI = side.xi?.includes(p.id);
                    return (
                      <Link
                        key={p.id}
                        to={`/players/${p.id}`}
                        className="flex items-center justify-between rounded-lg p-1.5 hover:bg-slate-50"
                      >
                        <div className="flex items-center gap-2.5">
                          <Avatar src={p.photoSmUrl} name={p.name} size={32} />
                          <div>
                            <div className="text-sm font-semibold text-slate-900">{p.name}</div>
                            <div className="text-[11px] text-slate-500">{p.role.replace('_', ' ')}</div>
                          </div>
                        </div>
                        {inXI && (
                          <span className="rounded bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                            Playing XI
                          </span>
                        )}
                      </Link>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        )}
      </main>
    </div>
  );
}
