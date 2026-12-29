import { useEffect, useRef, useState } from 'react';
import type { Leaderboards, MatchLiveSnapshot, Sponsor, StandingRow, TickerItem } from '../types/rpl';
import { API_BASE } from './api';

export type ConnectionStatus = 'connected' | 'reconnecting';

export function useMatchStream(matchId: string | undefined, initial: MatchLiveSnapshot | null) {
  const [snapshot, setSnapshot] = useState<MatchLiveSnapshot | null>(initial);
  const [status, setStatus] = useState<ConnectionStatus>('reconnecting');
  const revRef = useRef<number>(initial?.revision ?? -1);
  const prevMatchIdRef = useRef<string | undefined>(matchId);

  useEffect(() => {
    if (prevMatchIdRef.current !== matchId) {
      prevMatchIdRef.current = matchId;
      revRef.current = initial && initial.matchId === matchId ? initial.revision : -1;
      setSnapshot(initial && initial.matchId === matchId ? initial : null);
      return;
    }
    if (initial && initial.matchId === matchId && initial.revision > revRef.current) {
      revRef.current = initial.revision;
      setSnapshot(initial);
    }
  }, [matchId, initial]);

  useEffect(() => {
    if (!matchId) return;
    let es: EventSource | null = null;
    let closed = false;

    const connect = () => {
      if (closed) return;
      es?.close();
      setStatus('reconnecting');
      es = new EventSource(`${API_BASE}/api/matches/${encodeURIComponent(matchId)}/stream`);
      es.onopen = () => setStatus('connected');
      es.addEventListener('match_state', (e: MessageEvent) => {
        try {
          const next = JSON.parse(e.data) as MatchLiveSnapshot;
          // Compare strictly by monotonic revision (NEVER lastSeq, because Undo lowers lastSeq)
          if (next.revision > revRef.current) {
            revRef.current = next.revision;
            setSnapshot(next);
          }
          setStatus('connected');
        } catch {
          // ignore malformed packet
        }
      });
      es.onerror = () => {
        setStatus('reconnecting');
      };
    };

    connect();

    const onVis = () => {
      if (document.visibilityState === 'visible' && (!es || es.readyState === EventSource.CLOSED)) {
        connect();
      }
    };
    document.addEventListener('visibilitychange', onVis);

    return () => {
      closed = true;
      document.removeEventListener('visibilitychange', onVis);
      es?.close();
    };
  }, [matchId]);

  return { snapshot, status };
}

export function useTournamentStream(
  onTicker: (items: TickerItem[]) => void,
  onStandings?: (rows: StandingRow[]) => void,
  onLeaderboards?: (lb: Leaderboards) => void,
  onSponsors?: (sponsors: Sponsor[]) => void,
) {
  const [status, setStatus] = useState<ConnectionStatus>('reconnecting');
  const cbRef = useRef({ onTicker, onStandings, onLeaderboards, onSponsors });
  cbRef.current = { onTicker, onStandings, onLeaderboards, onSponsors };

  useEffect(() => {
    let es: EventSource | null = null;
    let closed = false;

    const connect = () => {
      if (closed) return;
      es?.close();
      setStatus('reconnecting');
      es = new EventSource(`${API_BASE}/api/tournament/stream`);
      es.onopen = () => setStatus('connected');
      es.addEventListener('ticker', (e: MessageEvent) => {
        try {
          cbRef.current.onTicker(JSON.parse(e.data) as TickerItem[]);
          setStatus('connected');
        } catch {
          // ignore
        }
      });
      es.addEventListener('standings', (e: MessageEvent) => {
        try {
          cbRef.current.onStandings?.(JSON.parse(e.data) as StandingRow[]);
        } catch {
          // ignore
        }
      });
      es.addEventListener('leaderboards', (e: MessageEvent) => {
        try {
          cbRef.current.onLeaderboards?.(JSON.parse(e.data) as Leaderboards);
        } catch {
          // ignore
        }
      });
      es.addEventListener('sponsors', (e: MessageEvent) => {
        try {
          cbRef.current.onSponsors?.(JSON.parse(e.data) as Sponsor[]);
        } catch {
          // ignore
        }
      });
      es.onerror = () => setStatus('reconnecting');
    };

    connect();

    const onVis = () => {
      if (document.visibilityState === 'visible' && (!es || es.readyState === EventSource.CLOSED)) {
        connect();
      }
    };
    document.addEventListener('visibilitychange', onVis);

    return () => {
      closed = true;
      document.removeEventListener('visibilitychange', onVis);
      es?.close();
    };
  }, []);

  return status;
}
