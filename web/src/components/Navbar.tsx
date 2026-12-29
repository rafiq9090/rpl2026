import { Link, useLocation } from 'react-router-dom';
import type { ConnectionStatus } from '../lib/sse';

interface Props {
  sseStatus?: ConnectionStatus;
}

const navLinks = [
  { to: '/', label: 'Live Scores' },
  { to: '/schedule', label: 'Schedule' },
  { to: '/points-table', label: 'Points Table' },
  { to: '/stats', label: 'Stats' },
  { to: '/teams', label: 'Teams' },
];

export function Navbar({ sseStatus }: Props) {
  const { pathname, hash } = useLocation();
  const isAdmin = pathname.startsWith('/admin');

  return (
    <header className="sticky top-0 z-40 shadow-sm">
      <div className="bg-[#009270] text-white">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-3 py-2.5 sm:px-4">
          <Link to="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-white/15 font-extrabold tracking-tight text-white">
              RPL
            </div>
            <div>
              <div className="text-base font-extrabold leading-tight tracking-tight">RPL 2026–27</div>
              <div className="text-[11px] font-medium text-emerald-100">Ramchandrapur Premier League</div>
            </div>
          </Link>

          <div className="flex items-center gap-2">
            {sseStatus && (
              <span
                className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                  sseStatus === 'connected' ? 'bg-emerald-950/35 text-emerald-50' : 'bg-amber-500 text-slate-950'
                }`}
              >
                <span
                  className={`h-2 w-2 rounded-full ${
                    sseStatus === 'connected' ? 'bg-emerald-300 animate-pulse' : 'bg-slate-900'
                  }`}
                />
                {sseStatus === 'connected' ? 'Live' : 'Reconnecting…'}
              </span>
            )}
          </div>
        </div>
      </div>

      <nav className="bg-[#222B32] text-slate-200">
        <div className="mx-auto flex max-w-6xl items-center gap-1 overflow-x-auto px-2 py-1.5 sm:px-4">
          {isAdmin ? (
            <>
              <Link
                to="/admin"
                className={`whitespace-nowrap rounded px-3 py-1.5 text-xs font-semibold transition sm:text-sm ${
                  hash !== '#sponsors' && hash !== '#teams' ? 'bg-[#009270] text-white' : 'text-slate-300 hover:bg-white/10 hover:text-white'
                }`}
              >
                Matches &amp; Setup
              </Link>
              <Link
                to="/admin#teams"
                className={`whitespace-nowrap rounded px-3 py-1.5 text-xs font-semibold transition sm:text-sm ${
                  hash === '#teams' ? 'bg-[#009270] text-white' : 'text-slate-300 hover:bg-white/10 hover:text-white'
                }`}
              >
                Teams &amp; Players
              </Link>
              <Link
                to="/admin#sponsors"
                className={`whitespace-nowrap rounded px-3 py-1.5 text-xs font-semibold transition sm:text-sm ${
                  hash === '#sponsors' ? 'bg-[#009270] text-white' : 'text-slate-300 hover:bg-white/10 hover:text-white'
                }`}
              >
                Sponsor Ads Control
              </Link>
              <Link
                to="/"
                className="ml-auto whitespace-nowrap rounded px-3 py-1.5 text-xs font-semibold text-emerald-300 hover:bg-white/10 hover:text-white sm:text-sm"
              >
                View Site ↗
              </Link>
            </>
          ) : (
            navLinks.map((item) => {
              const active = item.to === '/' ? pathname === '/' : pathname.startsWith(item.to);
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className={`whitespace-nowrap rounded px-3 py-1.5 text-xs font-semibold transition sm:text-sm ${
                    active ? 'bg-[#009270] text-white' : 'text-slate-300 hover:bg-white/10 hover:text-white'
                  }`}
                >
                  {item.label}
                </Link>
              );
            })
          )}
        </div>
      </nav>
    </header>
  );
}
