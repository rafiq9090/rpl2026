import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import type { LeaderboardEntry, PlayerInfo, TeamSummary } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

export default function PlayerPage() {
  const { id } = useParams<{ id: string }>();
  const [data, setData] = useState<{ player: PlayerInfo; team: TeamSummary; stats: LeaderboardEntry | null } | null>(null);

  useEffect(() => {
    if (!id) return;
    apiFetch<{ player: PlayerInfo; team: TeamSummary; stats: LeaderboardEntry | null }>(`/api/players/${id}`).then(setData);
  }, [id]);

  if (!data) {
    return (
      <div className="min-h-screen bg-[#F3F5F7]">
        <Navbar />
        <div className="mx-auto max-w-4xl p-6 text-sm text-slate-500">Loading player profile…</div>
      </div>
    );
  }

  const { player, team, stats } = data;

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar />

      <main className="mx-auto max-w-4xl space-y-4 px-3 py-4 sm:px-4">
        <div className="flex flex-wrap items-center gap-4 rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <Avatar src={player.photoMdUrl || player.photoSmUrl} name={player.name} size={88} />
          <div>
            <h1 className="text-2xl font-extrabold text-slate-900">{player.name}</h1>
            <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-slate-600">
              <Link to={`/teams/${team.id}`} className="font-bold text-[#009270] hover:underline">
                {team.name}
              </Link>
              <span>•</span>
              <span>{player.role.replace('_', ' ')}</span>
              {player.category && (
                <>
                  <span>•</span>
                  <span className="rounded bg-slate-100 px-2 py-0.5 font-semibold">{player.category}</span>
                </>
              )}
            </div>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            { label: 'Matches', val: stats?.matches ?? 0 },
            { label: 'Runs', val: stats?.runs ?? 0 },
            { label: 'Strike Rate', val: stats?.sr ?? '0.00' },
            { label: 'Wickets', val: stats?.wickets ?? 0 },
            { label: 'Overs Bowled', val: stats?.overs ?? '0.0' },
            { label: 'Economy', val: stats?.econ ?? '0.00' },
            { label: '4s / 6s', val: `${stats?.fours ?? 0} / ${stats?.sixes ?? 0}` },
            { label: 'Best Bowling', val: stats?.bestBowl ?? '-' },
          ].map((item) => (
            <div key={item.label} className="rounded-xl border border-slate-200 bg-white p-3.5 shadow-xs">
              <div className="text-xs font-semibold text-slate-500">{item.label}</div>
              <div className="mt-1 text-xl font-extrabold tabular-nums text-slate-900">{item.val}</div>
            </div>
          ))}
        </div>
      </main>
    </div>
  );
}
