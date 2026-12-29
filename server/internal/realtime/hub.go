package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"rpl-live-score/internal/model"
)

type clientConn struct {
	ch chan []byte
	ip string
}

// Hub manages zero-copy SSE fan-out for per-match streams and the global tournament stream.
type Hub struct {
	mu             sync.RWMutex
	matchSubs      map[string]map[*clientConn]struct{}
	matchFrames    map[string][]byte
	matchSnapshots map[string]model.MatchLiveSnapshot

	tournSubs   map[*clientConn]struct{}
	tournFrames map[string][]byte // eventName -> latest pre-serialized frame

	ipCounts      map[string]int
	totalClients  int
	maxClients    int
	maxPerIP      int
	ctx           context.Context
}

func NewHub(ctx context.Context, maxClients, maxPerIP int) *Hub {
	if maxClients <= 0 {
		maxClients = 10000
	}
	if maxPerIP <= 0 {
		maxPerIP = 150
	}
	return &Hub{
		matchSubs:      map[string]map[*clientConn]struct{}{},
		matchFrames:    map[string][]byte{},
		matchSnapshots: map[string]model.MatchLiveSnapshot{},
		tournSubs:      map[*clientConn]struct{}{},
		tournFrames:    map[string][]byte{},
		ipCounts:       map[string]int{},
		maxClients:     maxClients,
		maxPerIP:       maxPerIP,
		ctx:            ctx,
	}
}

func buildSSEFrame(eventName, id string, payload any) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	sb.Grow(len(data) + 64)
	sb.WriteString("event: ")
	sb.WriteString(eventName)
	sb.WriteByte('\n')
	if id != "" {
		sb.WriteString("id: ")
		sb.WriteString(id)
		sb.WriteByte('\n')
	}
	sb.WriteString("data: ")
	sb.Write(data)
	sb.WriteString("\n\n")
	return []byte(sb.String()), nil
}

// PublishMatch marshals the MatchLiveSnapshot once and fans out the immutable []byte pointer.
func (h *Hub) PublishMatch(snap model.MatchLiveSnapshot) error {
	frame, err := buildSSEFrame("match_state", fmt.Sprintf("%d", snap.Revision), snap)
	if err != nil {
		return err
	}

	h.mu.Lock()
	h.matchSnapshots[snap.MatchID] = snap
	h.matchFrames[snap.MatchID] = frame
	subs := h.matchSubs[snap.MatchID]
	targets := make([]*clientConn, 0, len(subs))
	for c := range subs {
		targets = append(targets, c)
	}
	h.mu.Unlock()

	for _, c := range targets {
		sendDropOldest(c.ch, frame)
	}
	return nil
}

// GetCachedSnapshot returns a match snapshot from RAM in O(1) if present.
func (h *Hub) GetCachedSnapshot(matchID string) (model.MatchLiveSnapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	s, ok := h.matchSnapshots[matchID]
	return s, ok
}

// CacheMatchSnapshot stores a snapshot and serialized frame in RAM without pushing to subscribers.
func (h *Hub) CacheMatchSnapshot(snap model.MatchLiveSnapshot) ([]byte, error) {
	frame, err := buildSSEFrame("match_state", fmt.Sprintf("%d", snap.Revision), snap)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.matchSnapshots[snap.MatchID] = snap
	h.matchFrames[snap.MatchID] = frame
	h.mu.Unlock()
	return frame, nil
}

// DeleteMatch evicts a deleted match from RAM caches and drops its subscriber map.
func (h *Hub) DeleteMatch(matchID string) {
	h.mu.Lock()
	delete(h.matchSnapshots, matchID)
	delete(h.matchFrames, matchID)
	delete(h.matchSubs, matchID)
	h.mu.Unlock()
}

// PublishTournament marshals a tournament-wide event (ticker | standings | leaderboards) once.
func (h *Hub) PublishTournament(eventName string, payload any) error {
	frame, err := buildSSEFrame(eventName, "", payload)
	if err != nil {
		return err
	}

	h.mu.Lock()
	h.tournFrames[eventName] = frame
	targets := make([]*clientConn, 0, len(h.tournSubs))
	for c := range h.tournSubs {
		targets = append(targets, c)
	}
	h.mu.Unlock()

	for _, c := range targets {
		sendDropOldest(c.ch, frame)
	}
	return nil
}

func sendDropOldest(ch chan []byte, frame []byte) {
	select {
	case ch <- frame:
	default:
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- frame:
		default:
		}
	}
}

func (h *Hub) registerMatchClient(matchID, ip string) (*clientConn, []byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.totalClients >= h.maxClients || h.ipCounts[ip] >= h.maxPerIP {
		return nil, nil, false
	}
	c := &clientConn{ch: make(chan []byte, 1), ip: ip}
	if h.matchSubs[matchID] == nil {
		h.matchSubs[matchID] = map[*clientConn]struct{}{}
	}
	h.matchSubs[matchID][c] = struct{}{}
	h.ipCounts[ip]++
	h.totalClients++
	return c, h.matchFrames[matchID], true
}

func (h *Hub) unregisterMatchClient(matchID string, c *clientConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.matchSubs[matchID]; ok {
		if _, exists := subs[c]; exists {
			delete(subs, c)
			h.totalClients--
			h.ipCounts[c.ip]--
			if h.ipCounts[c.ip] <= 0 {
				delete(h.ipCounts, c.ip)
			}
		}
		if len(subs) == 0 {
			delete(h.matchSubs, matchID)
		}
	}
}

func (h *Hub) registerTournamentClient(ip string) (*clientConn, [][]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.totalClients >= h.maxClients || h.ipCounts[ip] >= h.maxPerIP {
		return nil, nil, false
	}
	c := &clientConn{ch: make(chan []byte, 4), ip: ip}
	h.tournSubs[c] = struct{}{}
	h.ipCounts[ip]++
	h.totalClients++
	var initial [][]byte
	for _, k := range []string{"ticker", "standings", "leaderboards", "sponsors"} {
		if f, ok := h.tournFrames[k]; ok {
			initial = append(initial, f)
		}
	}
	return c, initial, true
}

func (h *Hub) unregisterTournamentClient(c *clientConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, exists := h.tournSubs[c]; exists {
		delete(h.tournSubs, c)
		h.totalClients--
		h.ipCounts[c.ip]--
		if h.ipCounts[c.ip] <= 0 {
			delete(h.ipCounts, c.ip)
		}
	}
}

// ServeMatchStream serves GET /api/matches/{id}/stream.
func (h *Hub) ServeMatchStream(w http.ResponseWriter, r *http.Request, matchID string, fallbackLoader func() ([]byte, error)) {
	ip := ClientIP(r)
	c, initial, ok := h.registerMatchClient(matchID, ip)
	if !ok {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "too many live connections", http.StatusServiceUnavailable)
		return
	}
	defer h.unregisterMatchClient(matchID, c)

	if initial == nil && fallbackLoader != nil {
		if frame, err := fallbackLoader(); err == nil && len(frame) > 0 {
			initial = frame
		}
	}

	var initFrames [][]byte
	if len(initial) > 0 {
		initFrames = [][]byte{initial}
	}
	h.streamLoop(w, r, c, initFrames)
}

// ServeTournamentStream serves GET /api/tournament/stream.
func (h *Hub) ServeTournamentStream(w http.ResponseWriter, r *http.Request) {
	ip := ClientIP(r)
	c, initial, ok := h.registerTournamentClient(ip)
	if !ok {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "too many live connections", http.StatusServiceUnavailable)
		return
	}
	defer h.unregisterTournamentClient(c)
	h.streamLoop(w, r, c, initial)
}

func (h *Hub) streamLoop(w http.ResponseWriter, r *http.Request, c *clientConn, initial [][]byte) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	writeFrame := func(b []byte) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := w.Write(b)
		if err == nil {
			flusher.Flush()
		}
		_ = rc.SetWriteDeadline(time.Time{})
		return err == nil
	}

	if !writeFrame([]byte("retry: 2000\n\n")) {
		return
	}
	for _, f := range initial {
		if !writeFrame(f) {
			return
		}
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-h.ctx.Done():
			return
		case <-r.Context().Done():
			return
		case frame := <-c.ch:
			if !writeFrame(frame) {
				return
			}
		case <-ticker.C:
			if !writeFrame([]byte(": ping\n\n")) {
				return
			}
		}
	}
}

func BuildMatchSnapshotFrame(snap model.MatchLiveSnapshot) ([]byte, error) {
	return buildSSEFrame("match_state", fmt.Sprintf("%d", snap.Revision), snap)
}

func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
