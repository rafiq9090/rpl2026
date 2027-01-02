import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import { useTournamentStream } from '../lib/sse';
import type { BootstrapData, Leaderboards, Sponsor, StandingRow, TickerItem } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { BallChipPill } from '../components/BallChipPill';
import { Navbar } from '../components/Navbar';
import { SponsorBanner } from '../components/SponsorBanner';

const formatMatchDate = (epochSec: number) =>
  new Intl.DateTimeFormat('en-GB', {
    day: 'numeric',
    month: 'short',
    hour: 'numeric',
    minute: '2-digit',
    hour12: true,
    timeZone: 'Asia/Dhaka',
  }).format(new Date(epochSec * 1000));

export function HomePage() {
  const [data, setData] = useState<BootstrapData | null>(null);
  const [ticker, setTicker] = useState<TickerItem[]>([]);
  const [standings, setStandings] = useState<StandingRow[]>([]);
  const [leaderboards, setLeaderboards] = useState<Leaderboards | null>(null);
  const [sponsors, setSponsors] = useState<Sponsor[]>([]);
  const [error, setError] = useState('');
  const prevScoresRef = useRef<Record<string, string> | null>(null);
  const [pulsingIds, setPulsingIds] = useState<Record<string, number>>({});

  useEffect(() => {
    if (ticker.length === 0) return;
    const nextMap: Record<string, string> = {};
    const changed: string[] = [];
    for (const m of ticker) {
      const sig = `${m.teamAScore}|${m.teamAOvers}|${m.teamBScore}|${m.teamBOvers}`;
      nextMap[m.matchId] = sig;
      const lastChipKind = m.recentChips?.[m.recentChips.length - 1]?.kind;
      const isBigEvent = lastChipKind === 'four' || lastChipKind === 'six' || lastChipKind === 'wicket';
      if (isBigEvent && prevScoresRef.current && prevScoresRef.current[m.matchId] && prevScoresRef.current[m.matchId] !== sig) {
        changed.push(m.matchId);
      }
    }
    prevScoresRef.current = nextMap;
    if (changed.length === 0) return;
    const stamp = Date.now();
    setPulsingIds((prev) => {
      const copy = { ...prev };
      for (const id of changed) copy[id] = stamp;
      return copy;
    });
    const t = setTimeout(() => {
      setPulsingIds((prev) => {
        const copy = { ...prev };
        for (const id of changed) {
          if (copy[id] === stamp) delete copy[id];
        }
        return copy;
      });
    }, 800);
    return () => clearTimeout(t);
  }, [ticker]);

  useEffect(() => {
    let cancelled = false;
    let retryTimer: ReturnType<typeof setTimeout> | undefined;

    const loadBootstrap = (attempt: number) => {
      apiFetch<BootstrapData>('/api/bootstrap')
        .then((res) => {
          if (cancelled) return;
          setError('');
          setData(res);
          setTicker(res.ticker || []);
          setStandings(res.standings || []);
          setLeaderboards(res.leaderboards || null);
          setSponsors(res.sponsors || []);
        })
        .catch((e) => {
          if (cancelled) return;
          if (attempt < 2) {
            retryTimer = setTimeout(() => loadBootstrap(attempt + 1), 3000);
          }
          setError(e.message);
        });
    };

    loadBootstrap(0);
    return () => {
      cancelled = true;
      if (retryTimer) clearTimeout(retryTimer);
    };
  }, []);

  const sseStatus = useTournamentStream(
    (items) => {
      setTicker(items);
      setError('');
    },
    (rows) => setStandings(rows),
    (lb) => setLeaderboards(lb),
    (sp) => setSponsors(sp),
  );

  const featured =
    ticker.find((m) => m.status === 'LIVE' || m.status === 'INNINGS_BREAK') ||
    ticker[0];

  const orangeCap = leaderboards?.mostRuns?.[0];
  const purpleCap = leaderboards?.mostWickets?.[0];

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar sseStatus={sseStatus} />

      <main className="mx-auto max-w-6xl space-y-5 px-3 py-4 sm:px-4">
        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700">{error}</div>
        )}

        {/* Top Horizontal Match Ticker */}
        <section>
          <div className="mb-2 flex items-center justify-between">
            <h2 className="text-xs font-bold uppercase tracking-wider text-slate-500">Matches</h2>
            <Link to="/schedule" className="text-xs font-semibold text-[#009270] hover:underline">
              Full Schedule →
            </Link>
          </div>
          {ticker.length === 0 ? (
            <div className="rounded-lg border border-slate-200 bg-white p-6 text-center text-sm text-slate-500">
              No matches scheduled yet. Check back soon for the RPL 2026–27 fixtures.
            </div>
          ) : (
            <div className="flex gap-3 overflow-x-auto pb-2">
              {ticker.map((m) => (
                <Link
                  key={`${m.matchId}-${pulsingIds[m.matchId] || 0}`}
                  to={`/match/${m.matchId}`}
                  className={`min-w-[270px] max-w-[290px] shrink-0 rounded-lg border border-slate-200 bg-white p-3 shadow-xs transition hover:border-[#009270] ${
                    pulsingIds[m.matchId] ? 'rpl-card-tick' : ''
                  }`}
                >
                  <div className="mb-2 flex items-center justify-between text-[11px] font-semibold">
                    <span className="text-slate-500">
                      Match #{m.matchNumber} • {m.stage}
                    </span>
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-bold uppercase ${
                        m.status === 'LIVE'
                          ? 'bg-red-100 text-red-700'
                          : m.status === 'COMPLETED'
                          ? 'bg-slate-100 text-slate-600'
                          : 'bg-emerald-50 text-emerald-700'
                      }`}
                    >
                      {m.status === 'LIVE' ? '● LIVE' : m.status.replace('_', ' ')}
                    </span>
                  </div>

                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 truncate">
                        <Avatar src={m.teamA.logoUrl} name={m.teamA.shortName} size={22} />
                        <span className="truncate text-sm font-bold text-slate-900">{m.teamA.shortName}</span>
                      </div>
                      <span className="text-sm font-bold tabular-nums text-slate-900">
                        {m.teamAScore || '-'} {m.teamAOvers && <span className="text-xs font-normal text-slate-500">({m.teamAOvers})</span>}
                      </span>
                    </div>

                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 truncate">
                        <Avatar src={m.teamB.logoUrl} name={m.teamB.shortName} size={22} />
                        <span className="truncate text-sm font-bold text-slate-900">{m.teamB.shortName}</span>
                      </div>
                      <span className="text-sm font-bold tabular-nums text-slate-900">
                        {m.teamBScore || '-'} {m.teamBOvers && <span className="text-xs font-normal text-slate-500">({m.teamBOvers})</span>}
                      </span>
                    </div>
                  </div>

                  <p className="mt-2 truncate border-t border-slate-100 pt-1.5 text-xs font-medium text-[#009270]">
                    {m.status === 'UPCOMING' && m.scheduledAt > 0
                      ? `${formatMatchDate(m.scheduledAt)} • ${m.venue}`
                      : m.statusLine}
                  </p>
                </Link>
              ))}
            </div>
          )}
        </section>

        {/* Featured Match Hero + Side Widgets */}
        <SponsorBanner sponsors={sponsors} placement="HOME" />
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            {featured && (
              <Link
                key={`feat-${featured.matchId}-${pulsingIds[featured.matchId] || 0}`}
                to={`/match/${featured.matchId}`}
                className={`block rounded-xl border border-slate-200 bg-white p-4 shadow-xs transition hover:border-[#009270] ${
                  pulsingIds[featured.matchId] ? 'rpl-card-tick' : ''
                }`}
              >
                <div className="mb-3 flex items-center justify-between">
                  <span className="text-xs font-bold uppercase tracking-wide text-slate-500">
                    Featured • Match #{featured.matchNumber} • {featured.venue}
                  </span>
                  <span className="rounded-full bg-[#009270]/10 px-2.5 py-0.5 text-xs font-bold text-[#009270]">
                    {featured.status}
                  </span>
                </div>

                <div className="grid grid-cols-2 gap-4 py-2">
                  <div className="flex items-center gap-3">
                    <Avatar src={featured.teamA.logoUrl} name={featured.teamA.name} size={44} />
                    <div>
                      <div className="text-sm font-bold text-slate-900">{featured.teamA.name}</div>
                      <div className="text-xl font-extrabold tabular-nums text-slate-900">
                        {featured.teamAScore || 'Yet to bat'}
                      </div>
                      {featured.teamAOvers && <div className="text-xs text-slate-500">{featured.teamAOvers}</div>}
                    </div>
                  </div>

                  <div className="flex items-center gap-3">
                    <Avatar src={featured.teamB.logoUrl} name={featured.teamB.name} size={44} />
                    <div>
                      <div className="text-sm font-bold text-slate-900">{featured.teamB.name}</div>
                      <div className="text-xl font-extrabold tabular-nums text-slate-900">
                        {featured.teamBScore || 'Yet to bat'}
                      </div>
                      {featured.teamBOvers && <div className="text-xs text-slate-500">{featured.teamBOvers}</div>}
                    </div>
                  </div>
                </div>

                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3">
                  <span className="text-sm font-semibold text-[#009270]">
                    {featured.status === 'UPCOMING' && featured.scheduledAt > 0
                      ? `Starts ${formatMatchDate(featured.scheduledAt)} • ${featured.venue}`
                      : featured.statusLine}
                  </span>
                  {featured.recentChips && featured.recentChips.length > 0 && (
                    <div className="flex items-center gap-1.5">
                      <span className="text-[11px] font-semibold text-slate-400">Recent:</span>
                      {featured.recentChips.slice(-6).map((c) => (
                        <BallChipPill key={c.seq} chip={c} />
                      ))}
                    </div>
                  )}
                </div>
              </Link>
            )}

            {/* Teams Quick Strip */}
            {data?.teams && (
              <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="text-sm font-bold text-slate-900">RPL 2026–27 Teams</h3>
                  <Link to="/teams" className="text-xs font-semibold text-[#009270] hover:underline">
                    All Squads →
                  </Link>
                </div>
                <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                  {data.teams.map((t) => (
                    <Link
                      key={t.id}
                      to={`/teams/${t.id}`}
                      className="flex items-center gap-2 rounded-lg border border-slate-100 bg-slate-50 p-2 hover:border-[#009270] hover:bg-white"
                    >
                      <Avatar src={t.logoUrl} name={t.shortName} size={28} />
                      <div className="min-w-0">
                        <div className="truncate text-xs font-bold text-slate-900">{t.shortName}</div>
                        <div className="truncate text-[11px] text-slate-500">Grp {t.groupName}</div>
                      </div>
                    </Link>
                  ))}
                </div>
              </div>
            )}
          </div>

          {/* Right Column: Top Performers + Mini Points Table */}
          <div className="space-y-4">
            <SponsorBanner sponsors={sponsors} placement="SIDEBAR" />
            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <div className="mb-3 flex items-center justify-between">
                <h3 className="text-sm font-bold text-slate-900">Tournament Leaders</h3>
                <Link to="/stats" className="text-xs font-semibold text-[#009270] hover:underline">
                  Full Stats →
                </Link>
              </div>
              <div className="space-y-2.5">
                {orangeCap ? (
                  <Link
                    to={`/players/${orangeCap.playerId}`}
                    className="flex items-center justify-between rounded-lg bg-orange-50 p-2.5"
                  >
                    <div className="flex items-center gap-2.5">
                      <Avatar src={orangeCap.photoUrl} name={orangeCap.name} size={36} />
                      <div>
                        <div className="text-[10px] font-bold uppercase text-orange-700">Orange Cap • Most Runs</div>
                        <div className="text-sm font-bold text-slate-900">{orangeCap.name}</div>
                        <div className="text-[11px] text-slate-500">{orangeCap.team?.shortName}</div>
                      </div>
                    </div>
                    <div className="text-right">
                      <div className="text-lg font-extrabold tabular-nums text-orange-700">{orangeCap.runs}</div>
                      <div className="text-[11px] tabular-nums text-slate-500">SR {orangeCap.sr}</div>
                    </div>
                  </Link>
                ) : (
                  <div className="text-xs text-slate-500">Orange Cap updates once play begins.</div>
                )}

                {purpleCap && (
                  <Link
                    to={`/players/${purpleCap.playerId}`}
                    className="flex items-center justify-between rounded-lg bg-purple-50 p-2.5"
                  >
                    <div className="flex items-center gap-2.5">
                      <Avatar src={purpleCap.photoUrl} name={purpleCap.name} size={36} />
                      <div>
                        <div className="text-[10px] font-bold uppercase text-purple-700">Purple Cap • Most Wickets</div>
                        <div className="text-sm font-bold text-slate-900">{purpleCap.name}</div>
                        <div className="text-[11px] text-slate-500">{purpleCap.team?.shortName}</div>
                      </div>
                    </div>
                    <div className="text-right">
                      <div className="text-lg font-extrabold tabular-nums text-purple-700">{purpleCap.wickets}</div>
                      <div className="text-[11px] tabular-nums text-slate-500">Econ {purpleCap.econ}</div>
                    </div>
                  </Link>
                )}
              </div>
            </div>

            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <div className="mb-3 flex items-center justify-between">
                <h3 className="text-sm font-bold text-slate-900">Points Table</h3>
                <Link to="/points-table" className="text-xs font-semibold text-[#009270] hover:underline">
                  Full Table →
                </Link>
              </div>
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-100 text-slate-500">
                    <th className="py-1.5 font-semibold">Team</th>
                    <th className="py-1.5 text-right font-semibold">M</th>
                    <th className="py-1.5 text-right font-semibold">Pts</th>
                    <th className="py-1.5 text-right font-semibold">NRR</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {standings.slice(0, 6).map((row) => (
                    <tr key={row.teamId}>
                      <td className="py-2 font-semibold text-slate-800">
                        <div className="flex items-center gap-1.5">
                          <Avatar src={row.team.logoUrl} name={row.team.shortName} size={20} />
                          <span>{row.team.shortName}</span>
                        </div>
                      </td>
                      <td className="py-2 text-right tabular-nums">{row.played}</td>
                      <td className="py-2 text-right font-bold tabular-nums">{row.points}</td>
                      <td
                        className={`py-2 text-right font-semibold tabular-nums ${
                          row.nrr >= 0 ? 'text-emerald-700' : 'text-red-600'
                        }`}
                      >
                        {row.nrrDisplay}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </main>
    </div>
  );
}
