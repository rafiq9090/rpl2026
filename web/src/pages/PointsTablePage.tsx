import { useEffect, useState } from 'react';
import { apiFetch } from '../lib/api';
import { useTournamentStream } from '../lib/sse';
import type { StandingRow } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

export function PointsTablePage() {
  const [rows, setRows] = useState<StandingRow[]>([]);

  useEffect(() => {
    apiFetch<{ standings: StandingRow[] }>('/api/points-table').then((res) => setRows(res.standings || []));
  }, []);

  const sseStatus = useTournamentStream(() => {}, (updated) => setRows(updated));

  const groups = Array.from(new Set(rows.map((r) => r.groupName))).sort();

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar sseStatus={sseStatus} />

      <main className="mx-auto max-w-5xl space-y-5 px-3 py-4 sm:px-4">
        <h1 className="text-lg font-extrabold text-slate-900">RPL 2026–27 Points Table</h1>

        {groups.map((grp) => {
          const grpRows = rows.filter((r) => r.groupName === grp);
          return (
            <div key={grp} className="overflow-x-auto rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <h2 className="mb-3 text-sm font-extrabold uppercase tracking-wide text-[#009270]">
                {grp === 'ALL' ? 'League Standings' : `Group ${grp}`}
              </h2>
              <table className="w-full text-left text-xs sm:text-sm">
                <thead>
                  <tr className="border-b border-slate-200 text-slate-500">
                    <th className="py-2">#</th>
                    <th className="py-2">Team</th>
                    <th className="py-2 text-right">Mat</th>
                    <th className="py-2 text-right">W</th>
                    <th className="py-2 text-right">L</th>
                    <th className="py-2 text-right">T/NR</th>
                    <th className="py-2 text-right">Pts</th>
                    <th className="py-2 text-right">NRR</th>
                    <th className="py-2 text-right">Form</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {grpRows.map((r, idx) => (
                    <tr key={r.teamId} className={idx < 2 ? 'bg-emerald-50/40' : ''}>
                      <td className="py-2.5 font-bold tabular-nums text-slate-500">{idx + 1}</td>
                      <td className="py-2.5 font-bold text-slate-900">
                        <div className="flex items-center gap-2">
                          <Avatar src={r.team.logoUrl} name={r.team.shortName} size={26} />
                          <span>{r.team.name}</span>
                        </div>
                      </td>
                      <td className="py-2.5 text-right tabular-nums">{r.played}</td>
                      <td className="py-2.5 text-right tabular-nums">{r.won}</td>
                      <td className="py-2.5 text-right tabular-nums">{r.lost}</td>
                      <td className="py-2.5 text-right tabular-nums">{r.tied + r.noResult}</td>
                      <td className="py-2.5 text-right font-extrabold tabular-nums text-slate-900">{r.points}</td>
                      <td
                        className={`py-2.5 text-right font-bold tabular-nums ${
                          r.nrr >= 0 ? 'text-emerald-700' : 'text-red-600'
                        }`}
                      >
                        {r.nrrDisplay}
                      </td>
                      <td className="py-2.5 text-right">
                        <div className="inline-flex gap-1">
                          {(r.form || []).map((f, i) => (
                            <span
                              key={i}
                              className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                                f === 'W'
                                  ? 'bg-emerald-600 text-white'
                                  : f === 'L'
                                  ? 'bg-red-500 text-white'
                                  : 'bg-slate-300 text-slate-800'
                              }`}
                            >
                              {f}
                            </span>
                          ))}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          );
        })}
      </main>
    </div>
  );
}
