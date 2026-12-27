import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { apiFetch } from '../lib/api';
import type { PlayerInfo, TeamSummary } from '../types/rpl';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

export function TeamsPage() {
  const { id } = useParams<{ id: string }>();
  const [teams, setTeams] = useState<TeamSummary[]>([]);
  const [selected, setSelected] = useState<{ team: TeamSummary; players: PlayerInfo[] } | null>(null);

  useEffect(() => {
    apiFetch<{ teams: TeamSummary[] }>('/api/teams').then((res) => setTeams(res.teams || []));
  }, []);

  useEffect(() => {
    if (!id) {
      setSelected(null);
      return;
    }
    apiFetch<{ team: TeamSummary; players: PlayerInfo[] }>(`/api/teams/${id}`).then(setSelected);
  }, [id]);

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar />

      <main className="mx-auto max-w-6xl space-y-5 px-3 py-4 sm:px-4">
        <h1 className="text-lg font-extrabold text-slate-900">RPL 2026–27 Teams & Squads</h1>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {teams.map((t) => (
            <Link
              key={t.id}
              to={`/teams/${t.id}`}
              className={`flex items-center gap-3 rounded-xl border p-3 shadow-xs transition ${
                id === t.id ? 'border-[#009270] bg-emerald-50/40' : 'border-slate-200 bg-white hover:border-[#009270]'
              }`}
            >
              <Avatar src={t.logoUrl} name={t.shortName} size={40} />
              <div className="min-w-0">
                <div className="truncate text-sm font-bold text-slate-900">{t.name}</div>
                <div className="truncate text-xs text-slate-500">Group {t.groupName}</div>
              </div>
            </Link>
          ))}
        </div>

        {selected && (
          <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
            <div className="mb-4 flex items-center gap-3 border-b border-slate-100 pb-3">
              <Avatar src={selected.team.logoUrl} name={selected.team.name} size={48} />
              <div>
                <h2 className="text-lg font-extrabold text-slate-900">{selected.team.name}</h2>
                <div className="text-xs text-slate-500">
                  Group {selected.team.groupName} • {selected.players.length} Players
                </div>
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {selected.players.map((p) => (
                <Link
                  key={p.id}
                  to={`/players/${p.id}`}
                  className="flex items-center gap-3 rounded-lg border border-slate-100 bg-slate-50 p-2.5 transition hover:border-[#009270] hover:bg-white"
                >
                  <Avatar src={p.photoSmUrl} name={p.name} size={44} />
                  <div className="min-w-0">
                    <div className="truncate text-sm font-bold text-slate-900">{p.name}</div>
                    <div className="text-xs text-slate-600">
                      {p.role.replace('_', ' ')} • {p.category}
                    </div>
                  </div>
                </Link>
              ))}
            </div>
          </section>
        )}
      </main>
    </div>
  );
}
