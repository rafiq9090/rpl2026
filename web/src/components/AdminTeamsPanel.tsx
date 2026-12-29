import { useEffect, useState } from 'react';
import { API_BASE, apiFetch, mediaUrl } from '../lib/api';
import type { PlayerInfo, TeamSummary } from '../types/rpl';
import { Avatar } from './Avatar';

interface Props {
  teams: TeamSummary[];
  onRefresh: () => void;
  onSuccess: (msg: string) => void;
  onError: (err: unknown, fallback: string) => void;
}

const ROLES = [
  { value: 'BATTER', label: 'Batter' },
  { value: 'BOWLER', label: 'Bowler' },
  { value: 'ALL_ROUNDER', label: 'All-Rounder' },
  { value: 'WK_BATTER', label: 'WK-Batter' },
] as const;

const CATEGORIES = ['Icon', 'A+', 'A', 'B', 'C'];

async function uploadMedia(kind: 'team_logo' | 'team_banner' | 'player_photo', file: File): Promise<string> {
  const fd = new FormData();
  fd.append('kind', kind);
  fd.append('file', file);
  const res = await fetch(`${API_BASE}/api/admin/media/upload`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'X-RPL-Requested-With': '1' },
    body: fd,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || 'Upload failed');
  return data.url as string;
}

export function AdminTeamsPanel({ teams, onRefresh, onSuccess, onError }: Props) {
  const [selectedTeamId, setSelectedTeamId] = useState<string>('');
  const [players, setPlayers] = useState<PlayerInfo[]>([]);
  const [loadingSquad, setLoadingSquad] = useState(false);

  // Team modal state
  const [teamModalOpen, setTeamModalOpen] = useState(false);
  const [editingTeam, setEditingTeam] = useState<TeamSummary | null>(null);
  const [tName, setTName] = useState('');
  const [tShort, setTShort] = useState('');
  const [tGroup, setTGroup] = useState<'A' | 'B' | 'ALL'>('A');
  const [tHex, setTHex] = useState('#009270');
  const [tLogo, setTLogo] = useState('');
  const [tBanner, setTBanner] = useState('');
  const [tUploading, setTUploading] = useState<'logo' | 'banner' | null>(null);
  const [tSaving, setTSaving] = useState(false);

  // Player modal state
  const [playerModalOpen, setPlayerModalOpen] = useState(false);
  const [editingPlayer, setEditingPlayer] = useState<PlayerInfo | null>(null);
  const [pTeamId, setPTeamId] = useState('');
  const [pName, setPName] = useState('');
  const [pRole, setPRole] = useState('ALL_ROUNDER');
  const [pCategory, setPCategory] = useState('');
  const [pHand, setPHand] = useState<'RHB' | 'LHB'>('RHB');
  const [pBowling, setPBowling] = useState('');
  const [pAddress, setPAddress] = useState('');
  const [pPhoto, setPPhoto] = useState('');
  const [pCaptain, setPCaptain] = useState(false);
  const [pWk, setPWk] = useState(false);
  const [pUploading, setPUploading] = useState(false);
  const [pSaving, setPSaving] = useState(false);

  useEffect(() => {
    if (!selectedTeamId && teams.length > 0) {
      setSelectedTeamId(teams[0].id);
    } else if (selectedTeamId && teams.length > 0 && !teams.some((t) => t.id === selectedTeamId)) {
      setSelectedTeamId(teams[0].id);
    }
  }, [teams, selectedTeamId]);

  const loadSquad = async (teamId: string) => {
    if (!teamId) {
      setPlayers([]);
      return;
    }
    setLoadingSquad(true);
    try {
      const res = await apiFetch<{ team: TeamSummary; players: PlayerInfo[] }>(`/api/teams/${teamId}`);
      setPlayers(res.players || []);
    } catch (err) {
      onError(err, 'Failed to load squad');
    } finally {
      setLoadingSquad(false);
    }
  };

  useEffect(() => {
    loadSquad(selectedTeamId);
  }, [selectedTeamId]);

  useEffect(() => {
    if (!teamModalOpen && !playerModalOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setTeamModalOpen(false);
        setPlayerModalOpen(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [teamModalOpen, playerModalOpen]);

  const selectedTeam = teams.find((t) => t.id === selectedTeamId) || null;

  // --- Team handlers ---
  const openAddTeam = () => {
    setEditingTeam(null);
    setTName('');
    setTShort('');
    setTGroup('A');
    setTHex('#009270');
    setTLogo('');
    setTBanner('');
    setTeamModalOpen(true);
  };

  const openEditTeam = (team: TeamSummary) => {
    setEditingTeam(team);
    setTName(team.name);
    setTShort(team.shortName);
    setTGroup(team.groupName === 'B' || team.groupName === 'ALL' ? team.groupName : 'A');
    setTHex(team.primaryHex || '#009270');
    setTLogo(team.logoUrl || '');
    setTBanner(team.bannerUrl || '');
    setTeamModalOpen(true);
  };

  const saveTeam = async () => {
    if (!tName.trim()) return;
    setTSaving(true);
    try {
      const payload = {
        name: tName.trim(),
        shortName: tShort.trim().toUpperCase(),
        groupName: tGroup,
        primaryHex: tHex,
        logoUrl: tLogo.trim(),
        bannerUrl: tBanner.trim(),
      };
      if (editingTeam) {
        await apiFetch(`/api/admin/teams/${editingTeam.id}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        });
        onSuccess(`Updated team "${payload.name}"`);
      } else {
        const res = await apiFetch<{ team: TeamSummary }>('/api/admin/teams', {
          method: 'POST',
          body: JSON.stringify(payload),
        });
        setSelectedTeamId(res.team.id);
        onSuccess(`Created team "${res.team.name}"`);
      }
      setTeamModalOpen(false);
      onRefresh();
    } catch (err) {
      onError(err, 'Failed to save team');
    } finally {
      setTSaving(false);
    }
  };

  const deleteTeam = async (team: TeamSummary) => {
    if (!confirm(`Delete team "${team.name}"? (Only allowed when it has no matches and no players.)`)) return;
    try {
      await apiFetch(`/api/admin/teams/${team.id}`, { method: 'DELETE' });
      onSuccess(`Deleted team "${team.name}"`);
      onRefresh();
    } catch (err) {
      onError(err, 'Failed to delete team');
    }
  };

  // --- Player handlers ---
  const openAddPlayer = () => {
    setEditingPlayer(null);
    setPTeamId(selectedTeamId || teams[0]?.id || '');
    setPName('');
    setPRole('ALL_ROUNDER');
    setPCategory('');
    setPHand('RHB');
    setPBowling('');
    setPAddress('');
    setPPhoto('');
    setPCaptain(false);
    setPWk(false);
    setPlayerModalOpen(true);
  };

  const openEditPlayer = (p: PlayerInfo) => {
    setEditingPlayer(p);
    setPTeamId(p.teamId);
    setPName(p.name);
    setPRole(p.role || 'ALL_ROUNDER');
    setPCategory(p.category || '');
    setPHand(p.battingHand === 'LHB' ? 'LHB' : 'RHB');
    setPBowling(p.bowlingStyle || '');
    setPAddress(p.address || '');
    setPPhoto(p.photoMdUrl || p.photoSmUrl || '');
    setPCaptain(Boolean(p.isCaptain));
    setPWk(Boolean(p.isWk));
    setPlayerModalOpen(true);
  };

  const savePlayer = async () => {
    if (!pName.trim() || !pTeamId) return;
    setPSaving(true);
    try {
      const payload = {
        teamId: pTeamId,
        name: pName.trim(),
        role: pRole,
        category: pCategory.trim(),
        battingHand: pHand,
        bowlingStyle: pBowling.trim(),
        address: pAddress.trim(),
        photoSmUrl: pPhoto.trim(),
        photoMdUrl: pPhoto.trim(),
        isCaptain: pCaptain,
        isWk: pWk,
      };
      if (editingPlayer) {
        await apiFetch(`/api/admin/players/${editingPlayer.id}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        });
        onSuccess(`Updated player "${payload.name}"`);
      } else {
        await apiFetch('/api/admin/players', {
          method: 'POST',
          body: JSON.stringify(payload),
        });
        onSuccess(`Added player "${payload.name}"`);
      }
      setPlayerModalOpen(false);
      await loadSquad(selectedTeamId);
      onRefresh();
    } catch (err) {
      onError(err, 'Failed to save player');
    } finally {
      setPSaving(false);
    }
  };

  const deletePlayer = async (p: PlayerInfo) => {
    if (!confirm(`Delete player "${p.name}"? (Blocked if already used in a match scorecard or XI.)`)) return;
    try {
      await apiFetch(`/api/admin/players/${p.id}`, { method: 'DELETE' });
      onSuccess(`Deleted player "${p.name}"`);
      await loadSquad(selectedTeamId);
    } catch (err) {
      onError(err, 'Failed to delete player');
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid gap-4 lg:grid-cols-3">
        {/* Teams List Column */}
        <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-extrabold uppercase tracking-wide text-[#009270]">Teams ({teams.length})</h2>
              <p className="text-[11px] text-slate-500">Select a team to manage its squad</p>
            </div>
            <button
              type="button"
              onClick={openAddTeam}
              className="rounded-lg bg-[#009270] px-3 py-1.5 text-xs font-extrabold text-white hover:bg-[#007a5e]"
            >
              + Add Team
            </button>
          </div>

          <div className="space-y-2">
            {teams.map((t) => {
              const active = t.id === selectedTeamId;
              return (
                <div
                  key={t.id}
                  onClick={() => setSelectedTeamId(t.id)}
                  className={`cursor-pointer rounded-xl border p-2.5 transition ${
                    active ? 'border-[#009270] bg-emerald-50/70' : 'border-slate-200 bg-white hover:border-slate-300'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <Avatar src={t.logoUrl} name={t.shortName} size={34} />
                      <div className="min-w-0">
                        <div className="truncate text-sm font-bold text-slate-900">{t.name}</div>
                        <div className="flex items-center gap-1.5 text-[11px] text-slate-500">
                          <span
                            className="inline-block h-2.5 w-2.5 rounded-full border border-black/10"
                            style={{ backgroundColor: t.primaryHex || '#009270' }}
                          />
                          <span>{t.shortName}</span>
                          <span>•</span>
                          <span>Grp {t.groupName}</span>
                          {t.bannerUrl && (
                            <span className="rounded bg-slate-200 px-1 text-[9px] font-bold text-slate-700">BANNER</span>
                          )}
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 gap-1" onClick={(e) => e.stopPropagation()}>
                      <button
                        type="button"
                        onClick={() => openEditTeam(t)}
                        className="rounded bg-slate-100 px-2 py-1 text-[11px] font-bold text-slate-700 hover:bg-slate-200"
                      >
                        Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => deleteTeam(t)}
                        className="rounded bg-red-50 px-2 py-1 text-[11px] font-bold text-red-700 hover:bg-red-100"
                      >
                        Del
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
            {teams.length === 0 && (
              <div className="rounded-lg border border-dashed border-slate-300 p-4 text-center text-xs text-slate-500">
                No teams yet. Click &ldquo;+ Add Team&rdquo; to create your first team.
              </div>
            )}
          </div>
        </section>

        {/* Selected Team Squad Column */}
        <section className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xs lg:col-span-2">
          {selectedTeam ? (
            <>
              {selectedTeam.bannerUrl && (
                <div className="h-28 w-full overflow-hidden bg-slate-900 sm:h-36">
                  <img
                    src={mediaUrl(selectedTeam.bannerUrl)}
                    alt={`${selectedTeam.name} banner`}
                    className="h-full w-full object-cover"
                  />
                </div>
              )}
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 p-4">
                <div className="flex items-center gap-3">
                  <Avatar src={selectedTeam.logoUrl} name={selectedTeam.shortName} size={44} />
                  <div>
                    <h2 className="text-base font-extrabold text-slate-900">{selectedTeam.name}</h2>
                    <div className="text-xs text-slate-500">
                      {selectedTeam.shortName} • Group {selectedTeam.groupName} • {players.length} Players
                    </div>
                  </div>
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => openEditTeam(selectedTeam)}
                    className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
                  >
                    Edit Team / Banner
                  </button>
                  <button
                    type="button"
                    onClick={openAddPlayer}
                    className="rounded-lg bg-[#009270] px-3 py-1.5 text-xs font-extrabold text-white hover:bg-[#007a5e]"
                  >
                    + Add Player
                  </button>
                </div>
              </div>

              <div className="p-4">
                {loadingSquad ? (
                  <div className="py-8 text-center text-xs text-slate-500">Loading players…</div>
                ) : players.length === 0 ? (
                  <div className="rounded-lg border border-dashed border-slate-300 p-8 text-center text-xs text-slate-500">
                    No players in {selectedTeam.name} yet. Click &ldquo;+ Add Player&rdquo; to build the squad.
                  </div>
                ) : (
                  <div className="grid gap-2.5 sm:grid-cols-2">
                    {players.map((p) => (
                      <div
                        key={p.id}
                        className="flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-2.5"
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <Avatar src={p.photoSmUrl} name={p.name} size={40} />
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1">
                              <span className="truncate text-sm font-bold text-slate-900">{p.name}</span>
                              {p.isCaptain && (
                                <span className="rounded bg-amber-400 px-1 py-0.5 text-[9px] font-black text-slate-950">C</span>
                              )}
                              {p.isWk && (
                                <span className="rounded bg-blue-600 px-1 py-0.5 text-[9px] font-black text-white">WK</span>
                              )}
                            </div>
                            <div className="text-[11px] text-slate-600">
                              {p.role.replace('_', ' ')}
                              {p.category ? ` • ${p.category}` : ''}
                              {p.battingHand ? ` • ${p.battingHand}` : ''}
                            </div>
                          </div>
                        </div>
                        <div className="flex shrink-0 gap-1">
                          <button
                            type="button"
                            onClick={() => openEditPlayer(p)}
                            className="rounded border border-slate-200 bg-white px-2 py-1 text-[11px] font-bold text-slate-700 hover:bg-slate-100"
                          >
                            Edit
                          </button>
                          <button
                            type="button"
                            onClick={() => deletePlayer(p)}
                            className="rounded bg-red-50 px-2 py-1 text-[11px] font-bold text-red-700 hover:bg-red-100"
                          >
                            Del
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </>
          ) : (
            <div className="p-10 text-center text-sm text-slate-500">Select or create a team to manage players.</div>
          )}
        </section>
      </div>

      {/* Add / Edit Team Modal */}
      {teamModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
          onClick={() => setTeamModalOpen(false)}
        >
          <div
            className="max-h-[90vh] w-full max-w-lg overflow-hidden rounded-2xl bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between bg-slate-900 px-5 py-3.5 text-white">
              <h3 className="text-base font-extrabold">{editingTeam ? 'Edit Team' : 'Add New Team'}</h3>
              <button
                type="button"
                onClick={() => setTeamModalOpen(false)}
                className="flex h-8 w-8 items-center justify-center rounded-lg bg-white/10 text-lg font-bold hover:bg-white/20"
              >
                ×
              </button>
            </div>
            <div className="space-y-3 overflow-y-auto p-5">
              <div className="grid gap-3 sm:grid-cols-3">
                <div className="sm:col-span-2">
                  <label className="text-xs font-bold text-slate-600">Team Name</label>
                  <input
                    type="text"
                    value={tName}
                    onChange={(e) => setTName(e.target.value)}
                    placeholder="e.g. Rampur Warriors"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Short Name</label>
                  <input
                    type="text"
                    maxLength={6}
                    value={tShort}
                    onChange={(e) => setTShort(e.target.value.toUpperCase())}
                    placeholder="RMW"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm uppercase"
                  />
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="text-xs font-bold text-slate-600">Group</label>
                  <select
                    value={tGroup}
                    onChange={(e) => setTGroup(e.target.value as 'A' | 'B' | 'ALL')}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  >
                    <option value="A">Group A</option>
                    <option value="B">Group B</option>
                    <option value="ALL">All / League</option>
                  </select>
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Brand Color</label>
                  <div className="mt-1 flex items-center gap-2">
                    <input
                      type="color"
                      value={tHex}
                      onChange={(e) => setTHex(e.target.value)}
                      className="h-9 w-12 cursor-pointer rounded border border-slate-300"
                    />
                    <input
                      type="text"
                      value={tHex}
                      onChange={(e) => setTHex(e.target.value)}
                      className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm font-mono"
                    />
                  </div>
                </div>
              </div>

              {/* Team Logo Upload */}
              <div>
                <label className="text-xs font-bold text-slate-600">
                  Team Logo <span className="font-normal text-[#009270]">• Auto-resized 256×256 PNG</span>
                </label>
                <div className="mt-1 flex items-center gap-2">
                  {tLogo && <Avatar src={tLogo} name={tShort || 'T'} size={40} />}
                  <input
                    type="text"
                    value={tLogo}
                    onChange={(e) => setTLogo(e.target.value)}
                    placeholder="https://... or upload"
                    className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs"
                  />
                  <label className="cursor-pointer rounded-lg border border-slate-300 bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-100">
                    {tUploading === 'logo' ? 'Uploading…' : 'Upload'}
                    <input
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      className="hidden"
                      onChange={async (e) => {
                        const f = e.target.files?.[0];
                        if (!f) return;
                        setTUploading('logo');
                        try {
                          setTLogo(await uploadMedia('team_logo', f));
                        } catch (err) {
                          onError(err, 'Logo upload failed');
                        } finally {
                          setTUploading(null);
                        }
                      }}
                    />
                  </label>
                </div>
              </div>

              {/* Team Banner Upload */}
              <div>
                <label className="text-xs font-bold text-slate-600">
                  Team Banner (Optional) <span className="font-normal text-[#009270]">• Auto-resized 1200×320 PNG</span>
                </label>
                {tBanner && (
                  <div className="mt-1 overflow-hidden rounded-lg border border-slate-200">
                    <img src={mediaUrl(tBanner)} alt="Banner preview" className="h-20 w-full object-cover" />
                  </div>
                )}
                <div className="mt-1 flex items-center gap-2">
                  <input
                    type="text"
                    value={tBanner}
                    onChange={(e) => setTBanner(e.target.value)}
                    placeholder="https://... or upload"
                    className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs"
                  />
                  <label className="cursor-pointer rounded-lg border border-slate-300 bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-100">
                    {tUploading === 'banner' ? 'Uploading…' : 'Upload'}
                    <input
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      className="hidden"
                      onChange={async (e) => {
                        const f = e.target.files?.[0];
                        if (!f) return;
                        setTUploading('banner');
                        try {
                          setTBanner(await uploadMedia('team_banner', f));
                        } catch (err) {
                          onError(err, 'Banner upload failed');
                        } finally {
                          setTUploading(null);
                        }
                      }}
                    />
                  </label>
                </div>
              </div>

              <div className="flex gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setTeamModalOpen(false)}
                  className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold text-slate-700"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={tSaving || !tName.trim() || tUploading !== null}
                  onClick={saveTeam}
                  className="flex-1 rounded-lg bg-[#009270] py-2.5 text-xs font-extrabold text-white hover:bg-[#007a5e] disabled:opacity-40"
                >
                  {tSaving ? 'Saving…' : editingTeam ? 'Save Team Changes' : 'Create Team'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Add / Edit Player Modal */}
      {playerModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-[2px]"
          onClick={() => setPlayerModalOpen(false)}
        >
          <div
            className="max-h-[90vh] w-full max-w-lg overflow-hidden rounded-2xl bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between bg-slate-900 px-5 py-3.5 text-white">
              <h3 className="text-base font-extrabold">{editingPlayer ? 'Edit Player' : 'Add New Player'}</h3>
              <button
                type="button"
                onClick={() => setPlayerModalOpen(false)}
                className="flex h-8 w-8 items-center justify-center rounded-lg bg-white/10 text-lg font-bold hover:bg-white/20"
              >
                ×
              </button>
            </div>
            <div className="space-y-3 overflow-y-auto p-5">
              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="text-xs font-bold text-slate-600">Player Name</label>
                  <input
                    type="text"
                    value={pName}
                    onChange={(e) => setPName(e.target.value)}
                    placeholder="e.g. Rahim"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Team</label>
                  <select
                    value={pTeamId}
                    onChange={(e) => setPTeamId(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  >
                    {teams.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name} ({t.shortName})
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <div>
                  <label className="text-xs font-bold text-slate-600">Role</label>
                  <select
                    value={pRole}
                    onChange={(e) => setPRole(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-sm"
                  >
                    {ROLES.map((r) => (
                      <option key={r.value} value={r.value}>
                        {r.label}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Category</label>
                  <input
                    list="rpl-player-categories"
                    value={pCategory}
                    onChange={(e) => setPCategory(e.target.value)}
                    placeholder="Icon / A+"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-sm"
                  />
                  <datalist id="rpl-player-categories">
                    {CATEGORIES.map((c) => (
                      <option key={c} value={c} />
                    ))}
                  </datalist>
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Batting Hand</label>
                  <select
                    value={pHand}
                    onChange={(e) => setPHand(e.target.value as 'RHB' | 'LHB')}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-sm"
                  >
                    <option value="RHB">Right Hand (RHB)</option>
                    <option value="LHB">Left Hand (LHB)</option>
                  </select>
                </div>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="text-xs font-bold text-slate-600">Bowling Style (Optional)</label>
                  <input
                    type="text"
                    value={pBowling}
                    onChange={(e) => setPBowling(e.target.value)}
                    placeholder="e.g. Right-arm fast"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Address / Area (Optional)</label>
                  <input
                    type="text"
                    value={pAddress}
                    onChange={(e) => setPAddress(e.target.value)}
                    placeholder="e.g. Ramchandrapur"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  />
                </div>
              </div>

              {/* Player Photo Upload */}
              <div>
                <label className="text-xs font-bold text-slate-600">
                  Player Photo <span className="font-normal text-[#009270]">• Auto-resized 256×256 PNG</span>
                </label>
                <div className="mt-1 flex items-center gap-2">
                  {pPhoto && <Avatar src={pPhoto} name={pName || 'P'} size={44} />}
                  <input
                    type="text"
                    value={pPhoto}
                    onChange={(e) => setPPhoto(e.target.value)}
                    placeholder="https://... or upload"
                    className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs"
                  />
                  <label className="cursor-pointer rounded-lg border border-slate-300 bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-100">
                    {pUploading ? 'Uploading…' : 'Upload'}
                    <input
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      className="hidden"
                      onChange={async (e) => {
                        const f = e.target.files?.[0];
                        if (!f) return;
                        setPUploading(true);
                        try {
                          setPPhoto(await uploadMedia('player_photo', f));
                        } catch (err) {
                          onError(err, 'Photo upload failed');
                        } finally {
                          setPUploading(false);
                        }
                      }}
                    />
                  </label>
                </div>
              </div>

              <div className="flex flex-wrap gap-4 pt-1">
                <label className="flex cursor-pointer items-center gap-2 text-xs font-bold text-slate-700">
                  <input
                    type="checkbox"
                    checked={pCaptain}
                    onChange={(e) => setPCaptain(e.target.checked)}
                    className="h-4 w-4 accent-[#009270]"
                  />
                  Team Captain (C)
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-xs font-bold text-slate-700">
                  <input
                    type="checkbox"
                    checked={pWk}
                    onChange={(e) => setPWk(e.target.checked)}
                    className="h-4 w-4 accent-[#009270]"
                  />
                  Wicket-Keeper (WK)
                </label>
              </div>

              <div className="flex gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setPlayerModalOpen(false)}
                  className="flex-1 rounded-lg border border-slate-300 py-2.5 text-xs font-bold text-slate-700"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={pSaving || !pName.trim() || !pTeamId || pUploading}
                  onClick={savePlayer}
                  className="flex-1 rounded-lg bg-[#009270] py-2.5 text-xs font-extrabold text-white hover:bg-[#007a5e] disabled:opacity-40"
                >
                  {pSaving ? 'Saving…' : editingPlayer ? 'Save Player' : 'Add Player'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
