import { Suspense, lazy, useEffect } from 'react';
import { BrowserRouter, Route, Routes, useLocation } from 'react-router-dom';
import { Footer } from './components/Footer';
import { HomePage } from './pages/HomePage';
import { MatchCenterPage } from './pages/MatchCenterPage';
import { PointsTablePage } from './pages/PointsTablePage';
import { SchedulePage } from './pages/SchedulePage';
import { TeamsPage } from './pages/TeamsPage';

const StatsPage = lazy(() => import('./pages/StatsPage'));
const PlayerPage = lazy(() => import('./pages/PlayerPage'));
const AdminPage = lazy(() => import('./pages/AdminPage'));
const ScorerPage = lazy(() => import('./pages/ScorerPage'));
const OverlayPage = lazy(() => import('./pages/OverlayPage'));

declare global {
  interface Window {
    gtag?: (...args: unknown[]) => void;
  }
}

function AppShell() {
  const { pathname, search } = useLocation();
  const isOverlay = pathname.startsWith('/overlay/');

  useEffect(() => {
    const host = window.location.hostname;
    if (host === 'localhost' || host === '127.0.0.1') return;
    if (pathname.startsWith('/admin') || pathname.startsWith('/scorer/') || pathname.startsWith('/overlay/')) {
      return;
    }
    window.gtag?.('event', 'page_view', {
      page_path: pathname + search,
      page_location: window.location.href,
      page_title: document.title,
    });
  }, [pathname, search]);

  return (
    <div className="flex min-h-screen flex-col">
      <div className="flex-1">
        <Suspense fallback={<div className="p-6 text-center text-sm text-slate-500">Loading…</div>}>
          <Routes>
            <Route path="/" element={<HomePage />} />
            <Route path="/match/:id" element={<MatchCenterPage />} />
            <Route path="/points-table" element={<PointsTablePage />} />
            <Route path="/schedule" element={<SchedulePage />} />
            <Route path="/teams" element={<TeamsPage />} />
            <Route path="/teams/:id" element={<TeamsPage />} />
            <Route path="/stats" element={<StatsPage />} />
            <Route path="/players/:id" element={<PlayerPage />} />
            <Route path="/admin" element={<AdminPage />} />
            <Route path="/scorer/:matchId" element={<ScorerPage />} />
            <Route path="/overlay/:matchId" element={<OverlayPage />} />
          </Routes>
        </Suspense>
      </div>
      {!isOverlay && <Footer />}
    </div>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AppShell />
    </BrowserRouter>
  );
}
