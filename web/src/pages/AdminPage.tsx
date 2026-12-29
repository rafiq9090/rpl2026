import { useEffect, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { API_BASE, apiFetch, mediaUrl } from '../lib/api';
import type { AuthUser, MatchLiveSnapshot, PlayerInfo, Sponsor, TeamSummary, TickerItem } from '../types/rpl';
import { AdminTeamsPanel } from '../components/AdminTeamsPanel';
import { Avatar } from '../components/Avatar';
import { Navbar } from '../components/Navbar';

function toLocalInputValue(epochSec: number): string {
  const d = new Date(epochSec * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export default function AdminPage() {
  const navigate = useNavigate();
  const [user, setUser] = useState<AuthUser | null>(null);
  const [authChecked, setAuthChecked] = useState(false);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [authErr, setAuthErr] = useState('');

  const [teams, setTeams] = useState<TeamSummary[]>([]);
  const [matches, setMatches] = useState<TickerItem[]>([]);
  const [msg, setMsg] = useState('');
  const [msgIsError, setMsgIsError] = useState(false);

  const showSuccess = (text: string) => {
    setMsgIsError(false);
    setMsg(text);
  };
  const showError = (err: unknown, fallback: string) => {
    setMsgIsError(true);
    setMsg(err instanceof Error ? err.message : fallback);
  };

  // Create Match form
  const [teamAId, setTeamAId] = useState('');
  const [teamBId, setTeamBId] = useState('');
  const [oversLimit, setOversLimit] = useState(14);
  const [maxBowler, setMaxBowler] = useState(3);
  const [venue, setVenue] = useState('Ramchandrapur Field');
  const [scheduledStr, setScheduledStr] = useState(() => toLocalInputValue(Math.floor(Date.now() / 1000) + 3600));

  // Playing XI & Toss Setup
  const [setupMatch, setSetupMatch] = useState<MatchLiveSnapshot | null>(null);
  const [squadA, setSquadA] = useState<PlayerInfo[]>([]);
  const [squadB, setSquadB] = useState<PlayerInfo[]>([]);
  const [xiA, setXiA] = useState<string[]>([]);
  const [xiB, setXiB] = useState<string[]>([]);
  const [tossWinner, setTossWinner] = useState('');
  const [tossDecision, setTossDecision] = useState<'BAT' | 'BOWL'>('BAT');
  const [savingSetup, setSavingSetup] = useState(false);

  // Reschedule modal
  const [editMatch, setEditMatch] = useState<TickerItem | null>(null);
  const [editTimeStr, setEditTimeStr] = useState('');
  const [editVenue, setEditVenue] = useState('');

  // Complete / POTM modal
  const [completeMatch, setCompleteMatch] = useState<MatchLiveSnapshot | null>(null);
  const [completePlayers, setCompletePlayers] = useState<PlayerInfo[]>([]);
  const [potmId, setPotmId] = useState('');
  const [completeStatus, setCompleteStatus] = useState<'COMPLETED' | 'ABANDONED'>('COMPLETED');
  const [completeSummary, setCompleteSummary] = useState('');

  // Sponsor Ads control
  const [sponsors, setSponsors] = useState<Sponsor[]>([]);
  const [spName, setSpName] = useState('');
  const [spTagline, setSpTagline] = useState('');
  const [spLink, setSpLink] = useState('');
  const [spMediaType, setSpMediaType] = useState<'IMAGE' | 'VIDEO'>('IMAGE');
  const [spImageUrl, setSpImageUrl] = useState('');
  const [spPosterUrl, setSpPosterUrl] = useState('');
  const [spPlacement, setSpPlacement] = useState<'ALL' | 'HOME' | 'SIDEBAR' | 'MATCH' | 'OVERLAY'>('ALL');
  const [spUploading, setSpUploading] = useState(false);

  const { hash } = useLocation();
  const activeTab = hash === '#sponsors' ? 'sponsors' : hash === '#teams' ? 'teams' : 'matches';

  useEffect(() => {
    apiFetch<{ user: AuthUser }>('/api/auth/me')
      .then((res) => setUser(res.user))
      .catch(() => setUser(null))
      .finally(() => setAuthChecked(true));
  }, []);

  const refreshData = () => {
    apiFetch<{ teams: TeamSummary[] }>('/api/teams').then((r) => {
      setTeams(r.teams || []);
      if (!teamAId && r.teams?.length >= 2) {
        setTeamAId(r.teams[0].id);
        setTeamBId(r.teams[1].id);
      }
    });
    apiFetch<{ matches: TickerItem[] }>('/api/matches').then((r) => setMatches(r.matches || []));
    apiFetch<{ sponsors: Sponsor[] }>('/api/admin/sponsors').then((r) => setSponsors(r.sponsors || [])).catch(() => {});
  };

  useEffect(() => {
    if (user) refreshData();
  }, [user]);

  useEffect(() => {
    if (!setupMatch && !editMatch && !completeMatch) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setSetupMatch(null);
        setEditMatch(null);
        setCompleteMatch(null);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [setupMatch, editMatch, completeMatch]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthErr('');
    try {
      const res = await apiFetch<{ user: AuthUser }>('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username: username.trim(), password }),
      });
      setUser(res.user);
    } catch (err: unknown) {
      setAuthErr(err instanceof Error ? err.message : 'Login failed');
    }
  };

  const handleLogout = async () => {
    await apiFetch('/api/auth/logout', { method: 'POST' });
    setUser(null);
  };

  const scheduledEpoch = () => Math.floor(new Date(scheduledStr).getTime() / 1000) || Math.floor(Date.now() / 1000);

  const handleCreateMatch = async () => {
    setMsg('');
    try {
      const snap = await apiFetch<MatchLiveSnapshot>('/api/admin/matches', {
        method: 'POST',
        body: JSON.stringify({
          teamAId,
          teamBId,
          oversLimit,
          maxOversPerBowler: maxBowler,
          venue,
          stage: 'GROUP',
          scheduledAt: scheduledEpoch(),
        }),
      });
      showSuccess(`Match #${snap.matchNumber} created!`);
      refreshData();
      openSetup(snap.matchId);
    } catch (err: unknown) {
      showError(err, 'Failed');
    }
  };

  const handleGenerateSchedule = async (formatType: 'GROUPS_2' | 'ROUND_ROBIN') => {
    setMsg('');
    try {
      const res = await apiFetch<{ created: number }>('/api/admin/schedule/generate', {
        method: 'POST',
        body: JSON.stringify({ formatType, oversLimit, maxOversPerBowler: maxBowler, venue, startTime: scheduledEpoch() }),
      });
      showSuccess(`Generated ${res.created} fixtures!`);
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed');
    }
  };

  const handleGenerateKnockouts = async () => {
    setMsg('');
    try {
      const res = await apiFetch<{ created: number }>('/api/admin/schedule/knockouts', {
        method: 'POST',
        body: JSON.stringify({ oversLimit, maxOversPerBowler: maxBowler, venue, startTime: scheduledEpoch() }),
      });
      showSuccess(`Generated ${res.created} Semi-Final fixtures!`);
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed');
    }
  };

  const handleDeleteMatch = async (m: TickerItem) => {
    if (!confirm(`Delete Match #${m.matchNumber} (${m.teamA.shortName} vs ${m.teamB.shortName})?`)) return;
    try {
      await apiFetch(`/api/admin/matches/${m.matchId}`, { method: 'DELETE' });
      showSuccess(`Deleted Match #${m.matchNumber}`);
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to delete match');
    }
  };

  const saveReschedule = async () => {
    if (!editMatch) return;
    try {
      const epoch = Math.floor(new Date(editTimeStr).getTime() / 1000);
      await apiFetch(`/api/admin/matches/${editMatch.matchId}`, {
        method: 'PATCH',
        body: JSON.stringify({ scheduledAt: epoch, venue: editVenue }),
      });
      showSuccess(`Match #${editMatch.matchNumber} updated`);
      setEditMatch(null);
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to reschedule match');
    }
  };

  const openCompleteModal = async (matchId: string) => {
    try {
      const snap = await apiFetch<MatchLiveSnapshot>(`/api/matches/${matchId}`);
      const [ta, tb] = await Promise.all([
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamA.id}`),
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamB.id}`),
      ]);
      setCompleteMatch(snap);
      setCompletePlayers([...(ta.players || []), ...(tb.players || [])]);
      setPotmId(snap.potmPlayerId || '');
      setCompleteStatus(snap.status === 'ABANDONED' ? 'ABANDONED' : 'COMPLETED');
      setCompleteSummary(snap.resultSummary || '');
    } catch (err: unknown) {
      showError(err, 'Failed to load match details');
    }
  };

  const saveCompleteMatch = async () => {
    if (!completeMatch) return;
    try {
      await apiFetch(`/api/admin/matches/${completeMatch.matchId}/complete`, {
        method: 'POST',
        body: JSON.stringify({
          status: completeStatus,
          winnerTeamId: completeMatch.winnerTeamId || '',
          resultSummary: completeStatus === 'ABANDONED' && !completeSummary ? 'Match Abandoned (No Result)' : completeSummary,
          potmPlayerId: potmId,
        }),
      });
      showSuccess(`Match #${completeMatch.matchNumber} finalized`);
      setCompleteMatch(null);
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to finalize match');
    }
  };

  const handleUploadSponsorImg = async (file: File) => {
    setSpUploading(true);
    try {
      const fd = new FormData();
      fd.append('placement', spPlacement);
      fd.append('file', file);
      const res = await fetch(`${API_BASE}/api/admin/sponsors/upload`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'X-RPL-Requested-With': '1' },
        body: fd,
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || 'Upload failed');
      setSpImageUrl(data.url);
      if (data.mediaType === 'VIDEO') {
        setSpMediaType('VIDEO');
      } else {
        setSpMediaType('IMAGE');
      }
    } catch (err: unknown) {
      showError(err, 'Upload failed');
    } finally {
      setSpUploading(false);
    }
  };

  const handleCreateSponsor = async () => {
    if (!spName.trim() && !spImageUrl.trim()) return;
    try {
      await apiFetch('/api/admin/sponsors', {
        method: 'POST',
        body: JSON.stringify({
          name: spName,
          tagline: spTagline,
          mediaType: spMediaType,
          imageUrl: spImageUrl,
          posterUrl: spPosterUrl,
          linkUrl: spLink,
          placement: spPlacement,
          isActive: true,
        }),
      });
      setSpName('');
      setSpTagline('');
      setSpLink('');
      setSpImageUrl('');
      setSpPosterUrl('');
      showSuccess('Sponsor ad added & live!');
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to add sponsor ad');
    }
  };

  const handleToggleSponsor = async (sp: Sponsor) => {
    try {
      await apiFetch(`/api/admin/sponsors/${sp.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ isActive: !sp.isActive }),
      });
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to toggle sponsor');
    }
  };

  const handleDeleteSponsor = async (id: string) => {
    try {
      await apiFetch(`/api/admin/sponsors/${id}`, { method: 'DELETE' });
      showSuccess('Sponsor ad deleted');
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to delete sponsor');
    }
  };

  const handleChangeSponsorPlacement = async (sp: Sponsor, placement: Sponsor['placement']) => {
    try {
      await apiFetch(`/api/admin/sponsors/${sp.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ placement }),
      });
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to update sponsor placement');
    }
  };

  const handleMoveSponsorOrder = async (sp: Sponsor, delta: number) => {
    try {
      await apiFetch(`/api/admin/sponsors/${sp.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ sortOrder: Math.max(0, (sp.sortOrder || 0) + delta) }),
      });
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to reorder sponsor');
    }
  };

  const handleToggleGroupSponsors = async (items: Sponsor[], activate: boolean) => {
    try {
      await Promise.all(
        items.map((sp) =>
          apiFetch(`/api/admin/sponsors/${sp.id}`, {
            method: 'PATCH',
            body: JSON.stringify({ isActive: activate }),
          }),
        ),
      );
      refreshData();
    } catch (err: unknown) {
      showError(err, 'Failed to update sponsor group');
    }
  };

  const openSetup = async (matchId: string) => {
    try {
      const snap = await apiFetch<MatchLiveSnapshot>(`/api/matches/${matchId}`);
      const [ta, tb] = await Promise.all([
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamA.id}`),
        apiFetch<{ players: PlayerInfo[] }>(`/api/teams/${snap.teamB.id}`),
      ]);
      setSetupMatch(snap);
      setSquadA(ta.players || []);
      setSquadB(tb.players || []);
      setXiA(snap.teamAXi?.length ? snap.teamAXi : (ta.players || []).slice(0, 11).map((p) => p.id));
      setXiB(snap.teamBXi?.length ? snap.teamBXi : (tb.players || []).slice(0, 11).map((p) => p.id));
      const summary = (snap.tossSummary || '').toLowerCase();
      setTossWinner(summary.startsWith(snap.teamB.name.toLowerCase()) ? snap.teamB.id : snap.teamA.id);
      setTossDecision(summary.includes('elected to bowl') ? 'BOWL' : 'BAT');
    } catch (err: unknown) {
      showError(err, 'Failed to open match setup');
    }
  };

  const toggleXI = (list: string[], setList: (v: string[]) => void, id: string) => {
    if (list.includes(id)) {
      setList(list.filter((x) => x !== id));
    } else if (list.length < 11) {
      setList([...list, id]);
    }
  };

  const saveSetup = async (openScorer = false) => {
    if (!setupMatch) return;
    setSavingSetup(true);
    try {
      const targetId = setupMatch.matchId;
      const targetNum = setupMatch.matchNumber;
      await apiFetch(`/api/admin/matches/${targetId}/setup`, {
        method: 'PUT',
        body: JSON.stringify({
          teamAXi: xiA,
          teamBXi: xiB,
          tossWinnerId: tossWinner,
          tossDecision,
          status: 'LIVE',
        }),
      });
      setSetupMatch(null);
      showSuccess(`Match #${targetNum} XI & Toss saved — ready for scoring!`);
      refreshData();
      if (openScorer) {
        navigate(`/scorer/${targetId}`);
      }
    } catch (err: unknown) {
      showError(err, 'Failed to save Playing XI & Toss');
    } finally {
      setSavingSetup(false);
    }
  };

  if (!authChecked) {
    return (
      <div className="min-h-screen bg-[#F3F5F7]">
        <Navbar />
        <div className="p-6 text-center text-sm text-slate-500">Checking session…</div>
      </div>
    );
  }

  if (!user) {
    return (
      <div className="min-h-screen bg-[#F3F5F7]">
        <Navbar />
        <main className="mx-auto max-w-md px-4 py-10">
          <form onSubmit={handleLogin} className="space-y-4 rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
            <h1 className="text-lg font-extrabold text-slate-900">RPL Scorer / Admin Login</h1>
            {authErr && <div className="rounded bg-red-50 p-2.5 text-xs font-semibold text-red-700">{authErr}</div>}
            <div>
              <label className="block text-xs font-bold text-slate-600">Username</label>
              <input
                type="text"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="admin or scorer1"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label className="block text-xs font-bold text-slate-600">Password</label>
              <input
                type="password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <button
              type="submit"
              className="w-full rounded-lg bg-[#009270] py-2.5 text-sm font-bold text-white hover:bg-[#007a5e]"
            >
              Sign In
            </button>
          </form>
        </main>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[#F3F5F7]">
      <Navbar />

      <main className="mx-auto max-w-6xl space-y-5 px-3 py-4 sm:px-4">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-4">
          <div>
            <h1 className="text-lg font-extrabold text-slate-900">Admin & Match Setup</h1>
            <p className="text-xs text-slate-500">
              Signed in as <strong>{user.displayName}</strong> ({user.role})
            </p>
          </div>
          <button
            onClick={handleLogout}
            className="rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
          >
            Sign Out
          </button>
        </div>

        {msg && (
          <div
            className={`rounded-lg border p-3 text-sm font-semibold ${
              msgIsError
                ? 'border-red-200 bg-red-50 text-red-800'
                : 'border-emerald-200 bg-emerald-50 text-emerald-800'
            }`}
          >
            {msg}
          </div>
        )}

        {activeTab === 'matches' && user.role === 'ADMIN' && (
          <div className="grid gap-4 lg:grid-cols-2">
            {/* 30-Second Match Creator */}
            <div className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <h2 className="text-sm font-extrabold uppercase tracking-wide text-[#009270]">30-Second Match Creator</h2>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="text-xs font-bold text-slate-600">Team A</label>
                  <select
                    value={teamAId}
                    onChange={(e) => setTeamAId(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-sm"
                  >
                    {teams.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Team B</label>
                  <select
                    value={teamBId}
                    onChange={(e) => setTeamBId(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-sm"
                  >
                    {teams.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div>
                <label className="text-xs font-bold text-slate-600">Overs Preset</label>
                <div className="mt-1 flex flex-wrap gap-1.5">
                  {[6, 8, 10, 12, 14, 16, 20].map((ov) => (
                    <button
                      key={ov}
                      type="button"
                      onClick={() => {
                        setOversLimit(ov);
                        setMaxBowler(Math.max(1, Math.ceil(ov / 4)));
                      }}
                      className={`rounded-lg px-3 py-1.5 text-xs font-bold ${
                        oversLimit === ov ? 'bg-[#009270] text-white' : 'bg-slate-100 text-slate-700'
                      }`}
                    >
                      {ov} ov
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="text-xs font-bold text-slate-600">Date & Time</label>
                  <input
                    type="datetime-local"
                    value={scheduledStr}
                    onChange={(e) => setScheduledStr(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                  />
                </div>
                <div>
                  <label className="text-xs font-bold text-slate-600">Venue</label>
                  <input
                    type="text"
                    value={venue}
                    onChange={(e) => setVenue(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                  />
                </div>
              </div>

              <button
                onClick={handleCreateMatch}
                className="w-full rounded-lg bg-[#009270] py-2.5 text-sm font-bold text-white hover:bg-[#007a5e]"
              >
                Create Match & Pick Playing XI →
              </button>
            </div>

            {/* One-Tap Fixture Generator */}
            <div className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
              <h2 className="text-sm font-extrabold uppercase tracking-wide text-[#009270]">One-Tap Schedule Generator</h2>
              <p className="text-xs text-slate-600">
                Automatically generate group or knockout fixtures starting from the selected Date & Time.
              </p>
              <div className="flex flex-wrap gap-2">
                <button
                  onClick={() => handleGenerateSchedule('GROUPS_2')}
                  className="rounded-lg bg-slate-900 px-4 py-2.5 text-xs font-bold text-white hover:bg-slate-800"
                >
                  Generate 2-Group Fixtures (12)
                </button>
                <button
                  onClick={() => handleGenerateSchedule('ROUND_ROBIN')}
                  className="rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
                >
                  Full Round-Robin (28)
                </button>
                <button
                  onClick={handleGenerateKnockouts}
                  className="rounded-lg bg-purple-700 px-4 py-2.5 text-xs font-bold text-white hover:bg-purple-800"
                >
                  Generate Semi-Finals (A1 vs B2, B1 vs A2)
                </button>
              </div>
            </div>
          </div>
        )}

        {/* Matches List */}
        {activeTab === 'matches' && (
        <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          <h2 className="mb-3 text-sm font-extrabold text-slate-900">Matches — Manage, Setup XI, POTM or Score</h2>
          <div className="grid gap-2.5 sm:grid-cols-2">
            {matches.map((m) => (
              <div key={m.matchId} className="flex flex-col justify-between gap-2.5 rounded-lg border border-slate-200 p-3">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="text-xs font-bold text-slate-500">
                      Match #{m.matchNumber} • {m.stage} • {m.status}
                    </div>
                    <div className="text-sm font-bold text-slate-900">
                      {m.teamA.shortName} vs {m.teamB.shortName}
                    </div>
                  </div>
                  {m.scheduledAt > 0 && (
                    <span className="shrink-0 text-[11px] font-medium text-slate-500">
                      {new Intl.DateTimeFormat('en-GB', {
                        day: 'numeric',
                        month: 'short',
                        hour: 'numeric',
                        minute: '2-digit',
                        hour12: true,
                        timeZone: 'Asia/Dhaka',
                      }).format(new Date(m.scheduledAt * 1000))}
                    </span>
                  )}
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <button
                    onClick={() => openSetup(m.matchId)}
                    className="rounded bg-slate-100 px-2 py-1 text-xs font-bold text-slate-700 hover:bg-slate-200"
                  >
                    XI & Toss
                  </button>
                  {user.role === 'ADMIN' && (
                    <>
                      <button
                        onClick={() => {
                          setEditMatch(m);
                          setEditTimeStr(toLocalInputValue(m.scheduledAt || Math.floor(Date.now() / 1000)));
                          setEditVenue(m.venue);
                        }}
                        className="rounded bg-slate-100 px-2 py-1 text-xs font-bold text-slate-700 hover:bg-slate-200"
                      >
                        Time
                      </button>
                      <button
                        onClick={() => openCompleteModal(m.matchId)}
                        className="rounded bg-amber-100 px-2 py-1 text-xs font-bold text-amber-800 hover:bg-amber-200"
                      >
                        POTM / End
                      </button>
                      <button
                        onClick={() => handleDeleteMatch(m)}
                        className="rounded bg-red-50 px-2 py-1 text-xs font-bold text-red-700 hover:bg-red-100"
                      >
                        Del
                      </button>
                    </>
                  )}
                  <Link
                    to={`/scorer/${m.matchId}`}
                    className="rounded bg-[#009270] px-2.5 py-1 text-xs font-bold text-white hover:bg-[#007a5e]"
                  >
                    Score →
                  </Link>
                </div>
              </div>
            ))}
          </div>
        </div>
        )}

        {/* Teams & Players Manager */}
        {activeTab === 'teams' && user.role === 'ADMIN' && (
          <AdminTeamsPanel
            teams={teams}
            onRefresh={refreshData}
            onSuccess={showSuccess}
            onError={showError}
          />
        )}

        {/* Sponsor Ads Control */}
        {activeTab === 'sponsors' && user.role === 'ADMIN' && (
          <div id="sponsors" className="space-y-4 rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
            <h2 className="text-sm font-extrabold uppercase tracking-wide text-[#009270]">Sponsor Ads Control</h2>
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div>
                <label className="text-xs font-bold text-slate-600">Sponsor Name (Optional)</label>
                <input
                  type="text"
                  value={spName}
                  onChange={(e) => setSpName(e.target.value)}
                  placeholder="e.g. Polluxium"
                  className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                />
              </div>
              <div>
                <label className="text-xs font-bold text-slate-600">Tagline / Offer (Optional)</label>
                <input
                  type="text"
                  value={spTagline}
                  onChange={(e) => setSpTagline(e.target.value)}
                  placeholder="Official RPL Partner"
                  className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                />
              </div>
              <div>
                <label className="text-xs font-bold text-slate-600">Click Link (Optional)</label>
                <input
                  type="url"
                  value={spLink}
                  onChange={(e) => setSpLink(e.target.value)}
                  placeholder="https://..."
                  className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                />
              </div>
              <div>
                <label className="text-xs font-bold text-slate-600">Ad Type</label>
                <select
                  value={spMediaType}
                  onChange={(e) => setSpMediaType(e.target.value as 'IMAGE' | 'VIDEO')}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                >
                  <option value="IMAGE">Image Banner</option>
                  <option value="VIDEO">Video Ad (.mp4 / .webm)</option>
                </select>
              </div>
              <div>
                <label className="text-xs font-bold text-slate-600">Placement</label>
                <select
                  value={spPlacement}
                  onChange={(e) => setSpPlacement(e.target.value as 'ALL' | 'HOME' | 'SIDEBAR' | 'MATCH' | 'OVERLAY')}
                  className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                >
                  <option value="ALL">All Pages + Overlay</option>
                  <option value="HOME">Home Banner Only</option>
                  <option value="SIDEBAR">Home Sidebar Card</option>
                  <option value="MATCH">Match Center Only</option>
                  <option value="OVERLAY">Broadcast Overlay Only</option>
                </select>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <div className="flex-1 min-w-[220px]">
                <label className="text-xs font-bold text-slate-600">
                  {spMediaType === 'VIDEO' ? (
                    <>
                      Video (.mp4 / .webm, max 15 MB){' '}
                      <span className="font-normal text-[#009270]">
                        • Recommended: {spPlacement === 'SIDEBAR' ? '600×600 (1:1)' : '1280×720 (16:9)'}
                      </span>
                    </>
                  ) : (
                    <>
                      Image (Upload or URL){' '}
                      <span className="font-normal text-[#009270]">
                        • Recommended:{' '}
                        {spPlacement === 'SIDEBAR'
                          ? '300×250 px (or 600×500 px)'
                          : spPlacement === 'OVERLAY'
                          ? '240×60 px (transparent PNG)'
                          : '1200×180 px or 728×90 px (Wide Banner)'}
                      </span>
                    </>
                  )}
                </label>
                <div className="mt-1 flex gap-2">
                  <input
                    type="text"
                    value={spImageUrl}
                    onChange={(e) => setSpImageUrl(e.target.value)}
                    placeholder="/media/sponsors/... or https://..."
                    className="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                  />
                  <label className="cursor-pointer rounded-lg border border-slate-300 bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-100">
                    {spUploading ? 'Uploading…' : 'Upload File'}
                    <input
                      type="file"
                      accept="image/*,video/mp4,video/webm"
                      className="hidden"
                      onChange={(e) => {
                        const f = e.target.files?.[0];
                        if (f) handleUploadSponsorImg(f);
                      }}
                    />
                  </label>
                </div>
              </div>
              {spMediaType === 'VIDEO' && (
                <div className="min-w-[200px] flex-1">
                  <label className="text-xs font-bold text-slate-600">Poster Thumbnail URL (Optional)</label>
                  <input
                    type="text"
                    value={spPosterUrl}
                    onChange={(e) => setSpPosterUrl(e.target.value)}
                    placeholder="/media/sponsors/poster.png"
                    className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm"
                  />
                </div>
              )}
              <button
                onClick={handleCreateSponsor}
                disabled={!spName.trim() && !spImageUrl.trim()}
                className="mt-5 rounded-lg bg-[#009270] px-5 py-2 text-xs font-extrabold text-white hover:bg-[#007a5e] disabled:opacity-40"
              >
                + Add Sponsor Ad
              </button>
            </div>

            {sponsors.length > 0 && (
              <div className="space-y-3">
                {(
                  [
                    { key: 'ALL', label: 'All Pages + Overlay' },
                    { key: 'HOME', label: 'Home Banner' },
                    { key: 'SIDEBAR', label: 'Home Sidebar Card' },
                    { key: 'MATCH', label: 'Match Center' },
                    { key: 'OVERLAY', label: 'Broadcast Overlay' },
                  ] as const
                ).map((grp) => {
                  const grpItems = sponsors.filter((sp) => sp.placement === grp.key);
                  if (grpItems.length === 0) return null;
                  const activeCount = grpItems.filter((s) => s.isActive).length;
                  return (
                    <div key={grp.key} className="overflow-hidden rounded-lg border border-slate-200">
                      <div className="flex flex-wrap items-center justify-between gap-2 bg-slate-50 px-3 py-2">
                        <div className="flex items-center gap-2">
                          <span className="text-xs font-extrabold uppercase tracking-wide text-slate-700">
                            {grp.label}
                          </span>
                          <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                            {activeCount} active {activeCount > 1 ? '(looping)' : ''}
                          </span>
                        </div>
                        <div className="flex gap-1.5">
                          <button
                            onClick={() => handleToggleGroupSponsors(grpItems, true)}
                            className="rounded bg-white px-2 py-1 text-[11px] font-bold text-emerald-700 border border-slate-200 hover:bg-emerald-50"
                          >
                            Activate All
                          </button>
                          <button
                            onClick={() => handleToggleGroupSponsors(grpItems, false)}
                            className="rounded bg-white px-2 py-1 text-[11px] font-bold text-slate-600 border border-slate-200 hover:bg-slate-100"
                          >
                            Pause All
                          </button>
                        </div>
                      </div>

                      <div className="divide-y divide-slate-100 bg-white">
                        {grpItems.map((sp) => (
                          <div key={sp.id} className="flex flex-wrap items-center justify-between gap-2 p-3">
                            <div className="flex items-center gap-3">
                              {sp.imageUrl && (
                                sp.mediaType === 'VIDEO' ? (
                                  <span className="rounded bg-slate-900 px-2 py-1 text-[10px] font-bold text-white">VIDEO</span>
                                ) : (
                                  <img src={mediaUrl(sp.imageUrl)} alt={sp.name || 'Ad'} className="h-9 w-auto rounded bg-slate-50 p-0.5" />
                                )
                              )}
                              <div>
                                <div className="text-sm font-bold text-slate-900">{sp.name || 'Banner Ad'}</div>
                                {sp.tagline && <div className="text-xs text-slate-500">{sp.tagline}</div>}
                              </div>
                            </div>
                            <div className="flex flex-wrap items-center gap-1.5">
                              <select
                                value={sp.placement}
                                onChange={(e) => handleChangeSponsorPlacement(sp, e.target.value as Sponsor['placement'])}
                                className="rounded border border-slate-200 bg-slate-50 px-2 py-1 text-xs font-semibold text-slate-700"
                              >
                                <option value="ALL">All Pages</option>
                                <option value="HOME">Home Banner</option>
                                <option value="SIDEBAR">Sidebar Card</option>
                                <option value="MATCH">Match Center</option>
                                <option value="OVERLAY">Overlay</option>
                              </select>
                              <button
                                onClick={() => handleMoveSponsorOrder(sp, -1)}
                                title="Move earlier in loop"
                                className="rounded border border-slate-200 px-2 py-1 text-xs font-bold text-slate-600 hover:bg-slate-50"
                              >
                                ↑
                              </button>
                              <button
                                onClick={() => handleMoveSponsorOrder(sp, 1)}
                                title="Move later in loop"
                                className="rounded border border-slate-200 px-2 py-1 text-xs font-bold text-slate-600 hover:bg-slate-50"
                              >
                                ↓
                              </button>
                              <button
                                onClick={() => handleToggleSponsor(sp)}
                                className={`rounded-lg px-3 py-1 text-xs font-bold ${
                                  sp.isActive ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-600'
                                }`}
                              >
                                {sp.isActive ? '● Active' : 'Paused'}
                              </button>
                              <button
                                onClick={() => handleDeleteSponsor(sp.id)}
                                className="rounded-lg bg-red-50 px-2.5 py-1 text-xs font-bold text-red-700 hover:bg-red-100"
                              >
                                Delete
                              </button>
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </main>

      {/* XI & Toss Setup Modal */}
      {setupMatch && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-3 backdrop-blur-[2px] sm:p-5"
          onClick={() => setSetupMatch(null)}
        >
          <div
            className="flex max-h-[92vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            {/* Sticky Modal Header */}
            <div className="flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-900 px-5 py-4 text-white">
              <div>
                <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-emerald-300">
                  <span>Match #{setupMatch.matchNumber}</span>
                  <span>•</span>
                  <span>{setupMatch.stage}</span>
                  <span>•</span>
                  <span>{setupMatch.oversLimit} Overs</span>
                </div>
                <div className="mt-1 flex items-center gap-2.5 text-base font-extrabold sm:text-lg">
                  <Avatar src={setupMatch.teamA.logoUrl} name={setupMatch.teamA.shortName} size={28} />
                  <span>{setupMatch.teamA.name}</span>
                  <span className="text-xs font-semibold text-slate-400">vs</span>
                  <Avatar src={setupMatch.teamB.logoUrl} name={setupMatch.teamB.shortName} size={28} />
                  <span>{setupMatch.teamB.name}</span>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setSetupMatch(null)}
                aria-label="Close setup modal"
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-white/10 text-lg font-bold text-white transition hover:bg-white/20"
              >
                ×
              </button>
            </div>

            {/* Scrollable Modal Body */}
            <div className="flex-1 space-y-5 overflow-y-auto p-4 sm:p-5">
              {/* Toss Section */}
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5">
                <div className="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label className="text-[11px] font-extrabold uppercase tracking-wider text-slate-500">
                      Toss Winner
                    </label>
                    <div className="mt-1.5 flex gap-2">
                      {[setupMatch.teamA, setupMatch.teamB].map((t) => (
                        <button
                          key={t.id}
                          type="button"
                          onClick={() => setTossWinner(t.id)}
                          className={`flex flex-1 items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-xs font-extrabold transition ${
                            tossWinner === t.id
                              ? 'border-[#009270] bg-[#009270] text-white shadow-xs'
                              : 'border-slate-200 bg-white text-slate-700 hover:border-[#009270]/50'
                          }`}
                        >
                          <Avatar src={t.logoUrl} name={t.shortName} size={20} />
                          <span>{t.shortName}</span>
                        </button>
                      ))}
                    </div>
                  </div>
                  <div>
                    <label className="text-[11px] font-extrabold uppercase tracking-wider text-slate-500">
                      Decision
                    </label>
                    <div className="mt-1.5 flex gap-2">
                      {(['BAT', 'BOWL'] as const).map((d) => (
                        <button
                          key={d}
                          type="button"
                          onClick={() => setTossDecision(d)}
                          className={`flex-1 rounded-lg border py-2.5 text-xs font-extrabold transition ${
                            tossDecision === d
                              ? 'border-[#009270] bg-[#009270] text-white shadow-xs'
                              : 'border-slate-200 bg-white text-slate-700 hover:border-[#009270]/50'
                          }`}
                        >
                          {d === 'BAT' ? 'Bat First' : 'Bowl First'}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
                <div className="mt-2.5 flex items-center gap-2 border-t border-slate-200/80 pt-2 text-xs font-semibold text-emerald-800">
                  <span className="h-1.5 w-1.5 rounded-full bg-[#009270]" />
                  <span>
                    {(tossWinner === setupMatch.teamB.id ? setupMatch.teamB.name : setupMatch.teamA.name)} won the toss
                    and elected to {tossDecision === 'BOWL' ? 'bowl' : 'bat'} first.
                  </span>
                </div>
              </div>

              {/* Playing XI Pickers */}
              <div className="grid gap-5 md:grid-cols-2">
                {[
                  { team: setupMatch.teamA, list: squadA, xi: xiA, setXi: setXiA },
                  { team: setupMatch.teamB, list: squadB, xi: xiB, setXi: setXiB },
                ].map((side) => {
                  const full = side.xi.length === 11;
                  return (
                    <div key={side.team.id} className="space-y-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2">
                        <div className="flex items-center gap-2">
                          <Avatar src={side.team.logoUrl} name={side.team.shortName} size={24} />
                          <h3 className="text-xs font-extrabold uppercase tracking-wide text-slate-800">
                            {side.team.name}
                          </h3>
                        </div>
                        <div className="flex items-center gap-1.5">
                          <span
                            className={`rounded-full px-2 py-0.5 text-[10px] font-extrabold tabular-nums ${
                              full ? 'bg-emerald-100 text-emerald-800' : 'bg-amber-100 text-amber-800'
                            }`}
                          >
                            {side.xi.length}/11
                          </span>
                          <button
                            type="button"
                            onClick={() => side.setXi(side.list.slice(0, 11).map((p) => p.id))}
                            className="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-bold text-slate-600 hover:bg-slate-100"
                          >
                            Top 11
                          </button>
                          <button
                            type="button"
                            onClick={() => side.setXi([])}
                            className="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-bold text-slate-600 hover:bg-slate-100"
                          >
                            Clear
                          </button>
                        </div>
                      </div>

                      <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                        {side.list.map((p) => {
                          const active = side.xi.includes(p.id);
                          const disabled = !active && side.xi.length >= 11;
                          const shortRole =
                            p.role === 'ALL_ROUNDER'
                              ? 'AR'
                              : p.role === 'WK_BATTER'
                              ? 'WK'
                              : p.role === 'BOWLER'
                              ? 'BOWL'
                              : 'BAT';
                          return (
                            <button
                              key={p.id}
                              type="button"
                              disabled={disabled}
                              onClick={() => toggleXI(side.xi, side.setXi, p.id)}
                              className={`flex items-center justify-between gap-2 rounded-xl border p-2 text-left transition ${
                                active
                                  ? 'border-[#009270] bg-emerald-50/90 shadow-xs'
                                  : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300 disabled:opacity-45'
                              }`}
                            >
                              <div className="flex min-w-0 items-center gap-2">
                                <Avatar src={p.photoSmUrl} name={p.name} size={30} />
                                <div className="min-w-0">
                                  <div className={`truncate text-xs ${active ? 'font-extrabold text-slate-900' : 'font-semibold text-slate-700'}`}>
                                    {p.name}
                                  </div>
                                  <div className="text-[10px] font-semibold uppercase tracking-wide text-slate-400">
                                    {shortRole}{p.category ? ` • ${p.category}` : ''}
                                  </div>
                                </div>
                              </div>
                              <span
                                className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[10px] font-black ${
                                  active ? 'bg-[#009270] text-white' : 'border border-slate-300 bg-slate-50 text-transparent'
                                }`}
                              >
                                ✓
                              </span>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            {/* Sticky Modal Footer */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-slate-50 px-5 py-3">
              <div className="text-xs font-semibold">
                {xiA.length < 11 || xiB.length < 11 ? (
                  <span className="text-amber-700">
                    Heads up: fewer than 11 players selected ({xiA.length} vs {xiB.length}).
                  </span>
                ) : (
                  <span className="text-emerald-700">Both Playing XIs are complete (11 vs 11).</span>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setSetupMatch(null)}
                  className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-bold text-slate-700 hover:bg-slate-100"
                >
                  Cancel
                </button>
                <button
                  type="button"
                  disabled={savingSetup || xiA.length < 2 || xiB.length < 2}
                  onClick={() => saveSetup(false)}
                  className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-extrabold text-white hover:bg-slate-800 disabled:opacity-40"
                >
                  {savingSetup ? 'Saving…' : 'Save XI & Toss'}
                </button>
                <button
                  type="button"
                  disabled={savingSetup || xiA.length < 2 || xiB.length < 2}
                  onClick={() => saveSetup(true)}
                  className="rounded-lg bg-[#009270] px-4 py-2 text-xs font-extrabold text-white hover:bg-[#007a5e] disabled:opacity-40"
                >
                  {savingSetup ? 'Saving…' : 'Save & Open Scorer →'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Reschedule Modal */}
      {editMatch && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="w-full max-w-sm space-y-3 rounded-2xl bg-white p-4">
            <h3 className="text-base font-extrabold">Reschedule Match #{editMatch.matchNumber}</h3>
            <div>
              <label className="text-xs font-bold text-slate-600">Date & Time</label>
              <input
                type="datetime-local"
                value={editTimeStr}
                onChange={(e) => setEditTimeStr(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
              />
            </div>
            <div>
              <label className="text-xs font-bold text-slate-600">Venue</label>
              <input
                type="text"
                value={editVenue}
                onChange={(e) => setEditVenue(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
              />
            </div>
            <div className="flex gap-2">
              <button onClick={() => setEditMatch(null)} className="flex-1 rounded-lg border py-2 text-xs font-bold">
                Cancel
              </button>
              <button onClick={saveReschedule} className="flex-1 rounded-lg bg-[#009270] py-2 text-xs font-bold text-white">
                Save
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Complete / POTM Modal */}
      {completeMatch && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="w-full max-w-md space-y-3 rounded-2xl bg-white p-4">
            <h3 className="text-base font-extrabold">Finalize Match #{completeMatch.matchNumber}</h3>
            <div className="flex gap-2">
              {(['COMPLETED', 'ABANDONED'] as const).map((st) => (
                <button
                  key={st}
                  onClick={() => setCompleteStatus(st)}
                  className={`flex-1 rounded-lg py-2 text-xs font-bold ${
                    completeStatus === st ? 'bg-[#009270] text-white' : 'bg-slate-100'
                  }`}
                >
                  {st}
                </button>
              ))}
            </div>
            <div>
              <label className="text-xs font-bold text-slate-600">Player of the Match (POTM)</label>
              <select
                value={potmId}
                onChange={(e) => setPotmId(e.target.value)}
                className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
              >
                <option value="">-- Optional POTM --</option>
                {completePlayers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="text-xs font-bold text-slate-600">Result Summary</label>
              <input
                type="text"
                value={completeSummary}
                onChange={(e) => setCompleteSummary(e.target.value)}
                placeholder="e.g. Bokshi Strikers won by 15 runs"
                className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm"
              />
            </div>
            <div className="flex gap-2">
              <button onClick={() => setCompleteMatch(null)} className="flex-1 rounded-lg border py-2 text-xs font-bold">
                Cancel
              </button>
              <button onClick={saveCompleteMatch} className="flex-1 rounded-lg bg-[#009270] py-2 text-xs font-bold text-white">
                Save Result
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
