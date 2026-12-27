import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import { useTournamentStream } from '../lib/sse';
import type { TickerItem } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

export function SchedulePage() {
  const [matches, setMatches] = useState<TickerItem[]>([]);
  const [statusFilter, setStatusFilter] = useState<'ALL' | 'LIVE' | 'UPCOMING' | 'COMPLETED'>('ALL');

  useEffect(() => {
    apiFetch<{ matches: TickerItem[] }>('/api/matches').then((res) => setMatches(res.matches || []));
  }, []);

  const sseStatus = useTournamentStream((items) => setMatches(items));

  const visible = matches.filter((m) => statusFilter === 'ALL' || m.status === statusFilter);

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar sseStatus={sseStatus} />

      <main className="mx-auto max-w-5xl space-y-4 px-3 py-4 sm:px-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h1 className="text-lg font-extrabold text-slate-900">Match Schedule & Results</h1>
          <div className="flex gap-1.5">
            {(['ALL', 'LIVE', 'UPCOMING', 'COMPLETED'] as const).map((st) => (
              <button
                key={st}
                onClick={() => setStatusFilter(st)}
                className={`rounded-full px-3 py-1 text-xs font-bold ${
                  statusFilter === st ? 'bg-[#009270] text-white' : 'bg-white text-slate-600 border border-slate-200'
                }`}
              >
                {st}
              </button>
            ))}
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          {visible.map((m) => (
            <Link
              key={m.matchId}
              to={`/match/${m.matchId}`}
              className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs transition hover:border-[#009270]"
            >
              <div className="mb-2 flex items-center justify-between text-xs text-slate-500">
                <span className="font-semibold">
                  Match #{m.matchNumber} • {m.stage} • {m.venue}
                </span>
                <span className="font-bold text-[#009270]">{m.status}</span>
              </div>
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Avatar src={m.teamA.logoUrl} name={m.teamA.shortName} size={28} />
                    <span className="font-bold text-slate-900">{m.teamA.name}</span>
                  </div>
                  <span className="font-bold tabular-nums">{m.teamAScore || '-'}</span>
                </div>
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Avatar src={m.teamB.logoUrl} name={m.teamB.shortName} size={28} />
                    <span className="font-bold text-slate-900">{m.teamB.name}</span>
                  </div>
                  <span className="font-bold tabular-nums">{m.teamBScore || '-'}</span>
                </div>
              </div>
              <div className="mt-2.5 border-t border-slate-100 pt-2 text-xs font-medium text-slate-600">
                {new Intl.DateTimeFormat('en-GB', {
                  dateStyle: 'medium',
                  timeStyle: 'short',
                  timeZone: 'Asia/Dhaka',
                }).format(new Date(m.scheduledAt * 1000))}{' '}
                • <span className="text-[#009270]">{m.statusLine}</span>
              </div>
            </Link>
          ))}
        </div>
      </main>
    </div>
  );
}
