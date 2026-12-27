import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import { useTournamentStream } from '../lib/sse';
import type { LeaderboardEntry, Leaderboards } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

type BoardKey = keyof Leaderboards;

const tabs: { key: BoardKey; label: string; statLabel: string; valueFn: (e: LeaderboardEntry) => string | number }[] = [
  { key: 'mostRuns', label: 'Most Runs', statLabel: 'Runs', valueFn: (e) => e.runs },
  { key: 'mostWickets', label: 'Most Wickets', statLabel: 'Wkts', valueFn: (e) => e.wickets },
  { key: 'bestStrikeRate', label: 'Best SR', statLabel: 'SR', valueFn: (e) => e.sr },
  { key: 'bestEconomy', label: 'Best Econ', statLabel: 'Econ', valueFn: (e) => e.econ },
  { key: 'mostSixes', label: 'Most Sixes', statLabel: '6s', valueFn: (e) => e.sixes },
  { key: 'mostFours', label: 'Most Fours', statLabel: '4s', valueFn: (e) => e.fours },
  { key: 'highestScore', label: 'Highest Score', statLabel: 'HS', valueFn: (e) => e.highest },
];

export default function StatsPage() {
  const [lb, setLb] = useState<Leaderboards | null>(null);
  const [activeTab, setActiveTab] = useState<BoardKey>('mostRuns');

  useEffect(() => {
    apiFetch<Leaderboards>('/api/stats').then(setLb);
  }, []);

  const sseStatus = useTournamentStream(() => {}, undefined, (updated) => setLb(updated));

  const currentTab = tabs.find((t) => t.key === activeTab) || tabs[0];
  const entries = lb?.[activeTab] || [];

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar sseStatus={sseStatus} />

      <main className="mx-auto max-w-5xl space-y-4 px-3 py-4 sm:px-4">
        <h1 className="text-lg font-extrabold text-slate-900">RPL 2026–27 Leaderboards</h1>

        <div className="flex gap-1.5 overflow-x-auto pb-1">
          {tabs.map((t) => (
            <button
              key={t.key}
              onClick={() => setActiveTab(t.key)}
              className={`whitespace-nowrap rounded-full px-3.5 py-1.5 text-xs font-bold ${
                activeTab === t.key ? 'bg-[#009270] text-white' : 'border border-slate-200 bg-white text-slate-600'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>

        <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          {entries.length === 0 ? (
            <div className="py-8 text-center text-sm text-slate-500">No qualifying stats recorded yet.</div>
          ) : (
            <table className="w-full text-left text-xs sm:text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-slate-500">
                  <th className="py-2">#</th>
                  <th className="py-2">Player</th>
                  <th className="py-2">Team</th>
                  <th className="py-2 text-right">Mat</th>
                  <th className="py-2 text-right">{currentTab.statLabel}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {entries.map((e, i) => (
                  <tr key={e.playerId}>
                    <td className="py-2.5 font-bold tabular-nums text-slate-500">{i + 1}</td>
                    <td className="py-2.5">
                      <Link to={`/players/${e.playerId}`} className="flex items-center gap-2.5 hover:text-[#009270]">
                        <Avatar src={e.photoUrl} name={e.name} size={32} />
                        <div>
                          <div className="font-bold text-slate-900">{e.name}</div>
                        </div>
                      </Link>
                    </td>
                    <td className="py-2.5 font-semibold text-slate-600">{e.team?.shortName}</td>
                    <td className="py-2.5 text-right tabular-nums">{e.matches}</td>
                    <td className="py-2.5 text-right text-base font-extrabold tabular-nums text-[#009270]">
                      {currentTab.valueFn(e)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </main>
    </div>
  );
}
