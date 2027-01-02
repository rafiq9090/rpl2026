package httpapi

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"rpl-live-score/internal/auth"
	"rpl-live-score/internal/backup"
	"rpl-live-score/internal/config"
	"rpl-live-score/internal/db"
	"rpl-live-score/internal/engine"
	"rpl-live-score/internal/model"
	"rpl-live-score/internal/realtime"
	"rpl-live-score/internal/staticembed"
	"rpl-live-score/internal/store"
)

type Server struct {
	cfg       config.Config
	pools     *db.Pools
	store     *store.Store
	hub       *realtime.Hub
	backup    *backup.Manager
	staticFS  fs.FS
	ogPrefix  []byte
	ogSuffix  []byte
	loginLim  *rateLimiter
	scorerLim *rateLimiter
}

func New(cfg config.Config, pools *db.Pools, st *store.Store, hub *realtime.Hub, bkp *backup.Manager) *Server {
	prefix, suffix := staticembed.SplitIndexHTML()
	return &Server{
		cfg:       cfg,
		pools:     pools,
		store:     st,
		hub:       hub,
		backup:    bkp,
		staticFS:  staticembed.FS(),
		ogPrefix:  prefix,
		ogSuffix:  suffix,
		loginLim:  newRateLimiter(5, 15*time.Minute),
		scorerLim: newRateLimiter(30, 5*time.Second),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("GET /api/health", s.wrapREST(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().Unix()})
	}))

	// SSE Streams (NO http.TimeoutHandler!)
	mux.HandleFunc("GET /api/matches/{id}/stream", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		s.hub.ServeMatchStream(w, r, id, func() ([]byte, error) {
			snap, err := s.store.GetMatchSnapshot(r.Context(), id)
			if err != nil {
				return nil, err
			}
			return s.hub.CacheMatchSnapshot(snap)
		})
	})
	mux.HandleFunc("GET /api/tournament/stream", func(w http.ResponseWriter, r *http.Request) {
		s.hub.ServeTournamentStream(w, r)
	})

	// Public Reads
	mux.HandleFunc("GET /api/bootstrap", s.wrapREST(s.handleBootstrap))
	mux.HandleFunc("GET /api/matches", s.wrapREST(s.handleListMatches))
	mux.HandleFunc("GET /api/matches/{id}", s.wrapREST(s.handleGetMatch))
	mux.HandleFunc("GET /api/matches/{id}/commentary", s.wrapREST(s.handleGetCommentary))
	mux.HandleFunc("GET /api/points-table", s.wrapREST(s.handlePointsTable))
	mux.HandleFunc("GET /api/stats", s.wrapREST(s.handleStats))
	mux.HandleFunc("GET /api/teams", s.wrapREST(s.handleListTeams))
	mux.HandleFunc("GET /api/teams/{id}", s.wrapREST(s.handleGetTeam))
	mux.HandleFunc("GET /api/players/{id}", s.wrapREST(s.handleGetPlayer))
	mux.HandleFunc("GET /api/sponsors", s.wrapREST(s.handlePublicSponsors))

	// Auth
	mux.HandleFunc("POST /api/auth/login", s.wrapREST(s.handleLogin))
	mux.HandleFunc("POST /api/auth/logout", s.wrapREST(s.handleLogout))
	mux.HandleFunc("GET /api/auth/me", s.wrapREST(s.handleMe))

	// Admin
	mux.HandleFunc("POST /api/admin/matches", s.wrapREST(s.requireAdmin(s.handleCreateMatch)))
	mux.HandleFunc("PATCH /api/admin/matches/{id}", s.wrapREST(s.requireAdmin(s.handleUpdateMatchMeta)))
	mux.HandleFunc("DELETE /api/admin/matches/{id}", s.wrapREST(s.requireAdmin(s.handleDeleteMatch)))
	mux.HandleFunc("POST /api/admin/schedule/generate", s.wrapREST(s.requireAdmin(s.handleGenerateSchedule)))
	mux.HandleFunc("POST /api/admin/schedule/knockouts", s.wrapREST(s.requireAdmin(s.handleGenerateKnockouts)))
	mux.HandleFunc("PUT /api/admin/matches/{id}/setup", s.wrapREST(s.requireScorerOrAdmin(s.handleMatchSetup)))
	mux.HandleFunc("POST /api/admin/matches/{id}/complete", s.wrapREST(s.requireAdmin(s.handleCompleteMatch)))
	mux.HandleFunc("POST /api/admin/users", s.wrapREST(s.requireAdmin(s.handleCreateUser)))
	mux.HandleFunc("POST /api/admin/teams", s.wrapREST(s.requireAdmin(s.handleCreateTeam)))
	mux.HandleFunc("PATCH /api/admin/teams/{id}", s.wrapREST(s.requireAdmin(s.handleUpdateTeam)))
	mux.HandleFunc("DELETE /api/admin/teams/{id}", s.wrapREST(s.requireAdmin(s.handleDeleteTeam)))
	mux.HandleFunc("POST /api/admin/players", s.wrapREST(s.requireAdmin(s.handleCreatePlayer)))
	mux.HandleFunc("PATCH /api/admin/players/{id}", s.wrapREST(s.requireAdmin(s.handleUpdatePlayer)))
	mux.HandleFunc("DELETE /api/admin/players/{id}", s.wrapREST(s.requireAdmin(s.handleDeletePlayer)))
	mux.HandleFunc("POST /api/admin/media/upload", s.wrapUpload(s.requireAdmin(s.handleUploadMedia)))
	mux.HandleFunc("GET /api/admin/sponsors", s.wrapREST(s.requireAdmin(s.handleAdminSponsors)))
	mux.HandleFunc("POST /api/admin/sponsors", s.wrapREST(s.requireAdmin(s.handleCreateSponsor)))
	mux.HandleFunc("POST /api/admin/sponsors/upload", s.wrapUpload(s.requireAdmin(s.handleUploadSponsorImage)))
	mux.HandleFunc("PATCH /api/admin/sponsors/{id}", s.wrapREST(s.requireAdmin(s.handleUpdateSponsor)))
	mux.HandleFunc("DELETE /api/admin/sponsors/{id}", s.wrapREST(s.requireAdmin(s.handleDeleteSponsor)))
	mux.HandleFunc("POST /api/admin/backup", s.wrapREST(s.requireAdmin(s.handleManualBackup)))

	// Scorer
	mux.HandleFunc("POST /api/matches/{id}/lock", s.wrapREST(s.requireScorerOrAdmin(s.handleScorerLock)))
	mux.HandleFunc("POST /api/matches/{id}/events", s.wrapREST(s.requireScorerOrAdmin(s.handleAddEvent)))
	mux.HandleFunc("POST /api/matches/{id}/events/batch", s.wrapREST(s.requireScorerOrAdmin(s.handleAddEventsBatch)))
	mux.HandleFunc("POST /api/matches/{id}/undo", s.wrapREST(s.requireScorerOrAdmin(s.handleUndo)))

	// Media thumbnails
	mediaFS := http.StripPrefix("/media/", http.FileServer(http.Dir(s.cfg.MediaDir)))
	mux.Handle("GET /media/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		mediaFS.ServeHTTP(w, r)
	}))

	// Static SPA + Pre-compressed + Dynamic OG Injector
	mux.HandleFunc("GET /", s.handleStaticAndSPA)

	return s.corsMiddleware(s.securityHeaders(mux))
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := strings.TrimSpace(s.cfg.AllowedOrigin)
		explicitMatch := origin != "" && matchesOrigin(origin, allowed)
		wildcardAllowed := origin != "" && allowed == "*" && s.cfg.IsDev()
		if explicitMatch || wildcardAllowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			if explicitMatch {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-RPL-Requested-With")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func matchesOrigin(origin, allowedCSV string) bool {
	if allowedCSV == "" {
		return false
	}
	for _, part := range strings.Split(allowedCSV, ",") {
		if strings.EqualFold(strings.TrimSpace(part), origin) {
			return true
		}
	}
	return false
}

func (s *Server) wrapREST(h http.HandlerFunc) http.HandlerFunc {
	return s.wrapWithTimeout(h, 10*time.Second)
}

func (s *Server) wrapUpload(h http.HandlerFunc) http.HandlerFunc {
	return s.wrapWithTimeout(h, 45*time.Second)
}

func (s *Server) wrapWithTimeout(h http.HandlerFunc, timeout time.Duration) http.HandlerFunc {
	th := http.TimeoutHandler(h, timeout, `{"error":"request timeout"}`)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			if origin := r.Header.Get("Origin"); origin != "" && !s.cfg.IsDev() {
				allowed := strings.TrimSpace(s.cfg.AllowedOrigin)
				if allowed != "" && allowed != "*" && !matchesOrigin(origin, allowed) {
					writeError(w, http.StatusForbidden, "forbidden origin")
					return
				}
			}
			if r.URL.Path != "/api/auth/login" && r.Header.Get("X-RPL-Requested-With") != "1" {
				writeError(w, http.StatusForbidden, "missing CSRF header")
				return
			}
		}
		th.ServeHTTP(w, r)
	}
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !strings.HasPrefix(r.URL.Path, "/overlay/") {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		if !s.cfg.IsDev() {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://www.googletagmanager.com; img-src 'self' data: https:; media-src 'self' https:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; connect-src 'self' https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com")
		next.ServeHTTP(w, r)
	})
}

// --- Public Handlers ---

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	data, err := s.store.GetBootstrap(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleListMatches(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.store.ListMatchesTicker(r.Context(), q.Get("status"), q.Get("stage"), q.Get("teamId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": items})
}

func (s *Server) handleGetMatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if snap, ok := s.hub.GetCachedSnapshot(id); ok {
		writeJSON(w, http.StatusOK, snap)
		return
	}
	snap, err := s.store.GetMatchSnapshot(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleGetCommentary(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q := r.URL.Query()
	innings, _ := strconv.Atoi(q.Get("innings"))
	beforeSeq, _ := strconv.ParseInt(q.Get("beforeSeq"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := s.store.GetMatchCommentary(r.Context(), id, innings, beforeSeq, limit)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commentary": items})
}

func (s *Server) handlePointsTable(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.GetStandings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"standings": rows})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	lb, err := s.store.GetLeaderboards(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lb)
}

func (s *Server) handleListTeams(w http.ResponseWriter, r *http.Request) {
	teams, err := s.store.ListTeams(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": teams})
}

func (s *Server) handleGetTeam(w http.ResponseWriter, r *http.Request) {
	team, players, err := s.store.GetTeamWithPlayers(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"team": team, "players": players})
}

func (s *Server) handleGetPlayer(w http.ResponseWriter, r *http.Request) {
	profile, err := s.store.GetPlayerProfile(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "player not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// --- Auth Handlers ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := realtime.ClientIP(r)
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	uname := strings.ToLower(strings.TrimSpace(body.Username))
	userKey := "u:" + uname
	ipKey := "ip:" + ip
	if s.loginLim.IsBlocked(ipKey) || (uname != "" && s.loginLim.IsBlocked(userKey)) {
		writeError(w, http.StatusTooManyRequests, "too many failed login attempts, please wait")
		return
	}
	u, rawToken, err := s.store.Login(r.Context(), body.Username, body.Password, ip, r.UserAgent())
	if err != nil {
		s.loginLim.RecordFailure(ipKey)
		if uname != "" {
			s.loginLim.RecordFailure(userKey)
		}
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	s.loginLim.Reset(userKey)
	auth.SetSessionCookie(w, rawToken, s.cfg.IsDev())
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		_ = s.store.Logout(r.Context(), c.Value)
	}
	auth.ClearSessionCookie(w, s.cfg.IsDev())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, err := auth.AuthenticateRequest(r.Context(), s.pools.Reader, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// --- Auth Middleware ---

type authedHandler func(http.ResponseWriter, *http.Request, *auth.User)

func (s *Server) requireAdmin(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := auth.AuthenticateRequest(r.Context(), s.pools.Reader, r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if u.Role != "ADMIN" {
			writeError(w, http.StatusForbidden, "admin role required")
			return
		}
		next(w, r, u)
	}
}

func (s *Server) requireScorerOrAdmin(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := auth.AuthenticateRequest(r.Context(), s.pools.Reader, r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if u.Role != "ADMIN" && u.Role != "SCORER" {
			writeError(w, http.StatusForbidden, "scorer role required")
			return
		}
		if !s.scorerLim.Allow(u.ID) {
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next(w, r, u)
	}
}

// --- Admin & Scorer Handlers ---

func (s *Server) handleCreateMatch(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.CreateMatchInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.store.CreateMatch(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastAll(r.Context(), snap)
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleGenerateSchedule(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		FormatType        string `json:"formatType"`
		OversLimit        int    `json:"oversLimit"`
		MaxOversPerBowler int    `json:"maxOversPerBowler"`
		StartTime         int64  `json:"startTime"`
		Venue             string `json:"venue"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	count, err := s.store.GenerateSchedule(r.Context(), in.FormatType, in.OversLimit, in.MaxOversPerBowler, in.StartTime, in.Venue)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"created": count})
}

func (s *Server) handleUpdateMatchMeta(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.UpdateMatchMetaInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.store.UpdateMatchMeta(r.Context(), r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastAll(r.Context(), snap)
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleDeleteMatch(w http.ResponseWriter, r *http.Request, u *auth.User) {
	id := r.PathValue("id")
	if err := s.store.DeleteMatch(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "match not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.DeleteMatch(id)
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGenerateKnockouts(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		OversLimit        int    `json:"oversLimit"`
		MaxOversPerBowler int    `json:"maxOversPerBowler"`
		StartTime         int64  `json:"startTime"`
		Venue             string `json:"venue"`
	}
	_ = decodeJSON(w, r, &in)
	count, err := s.store.GenerateSemiFinals(r.Context(), in.OversLimit, in.MaxOversPerBowler, in.StartTime, in.Venue)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"created": count})
}

func (s *Server) handleMatchSetup(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.MatchSetupInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.store.UpdateMatchSetup(r.Context(), r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastAll(r.Context(), snap)
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleCompleteMatch(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.CompleteMatchInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap, err := s.store.CompleteMatch(r.Context(), r.PathValue("id"), u.ID, realtime.ClientIP(r), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastAll(r.Context(), snap)
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Role        string `json:"role"`
		Password    string `json:"password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Role != "ADMIN" && in.Role != "SCORER" {
		in.Role = "SCORER"
	}
	created, err := s.store.CreateUser(r.Context(), in.Username, in.DisplayName, in.Role, in.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": created})
}

func (s *Server) handleScorerLock(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		ForceTakeover bool `json:"forceTakeover"`
	}
	_ = decodeJSON(w, r, &in)
	err := s.store.AcquireScorerLock(r.Context(), r.PathValue("id"), u, in.ForceTakeover)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if errors.Is(err, store.ErrScorerLocked) {
		writeError(w, http.StatusConflict, "another scorer holds the lock")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAddEvent(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		ExpectedRevision int64            `json:"expectedRevision"`
		Event            model.MatchEvent `json:"event"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.processEvents(w, r, u, r.PathValue("id"), in.ExpectedRevision, []model.MatchEvent{in.Event})
}

func (s *Server) handleAddEventsBatch(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		ExpectedRevision int64              `json:"expectedRevision"`
		Events           []model.MatchEvent `json:"events"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.processEvents(w, r, u, r.PathValue("id"), in.ExpectedRevision, in.Events)
}

func (s *Server) processEvents(w http.ResponseWriter, r *http.Request, u *auth.User, matchID string, expectedRev int64, events []model.MatchEvent) {
	snap, dedup, err := s.store.AppendEvents(r.Context(), matchID, u, expectedRev, events)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "match not found")
		return
	}
	if errors.Is(err, store.ErrScorerLocked) {
		writeError(w, http.StatusConflict, "scorer locked by another user")
		return
	}
	if errors.Is(err, store.ErrRevisionConflict) {
		latest, _ := s.store.GetMatchSnapshot(r.Context(), matchID)
		writeJSON(w, http.StatusConflict, map[string]any{"error": "REVISION_CONFLICT", "snapshot": latest})
		return
	}
	if errors.Is(err, engine.ErrInvalidCricketAction) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !dedup {
		s.broadcastAll(r.Context(), snap)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deduplicated": dedup, "snapshot": snap})
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in struct {
		ExpectedRevision int64 `json:"expectedRevision"`
	}
	_ = decodeJSON(w, r, &in)
	matchID := r.PathValue("id")
	snap, err := s.store.UndoLastEvent(r.Context(), matchID, u, realtime.ClientIP(r), in.ExpectedRevision)
	if errors.Is(err, store.ErrRevisionConflict) {
		latest, _ := s.store.GetMatchSnapshot(r.Context(), matchID)
		writeJSON(w, http.StatusConflict, map[string]any{"error": "REVISION_CONFLICT", "snapshot": latest})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastAll(r.Context(), snap)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) broadcastAll(ctx context.Context, snap model.MatchLiveSnapshot) {
	_ = s.hub.PublishMatch(snap)
	s.broadcastTournament(ctx)
}

func (s *Server) broadcastTournament(ctx context.Context) {
	if ticker, err := s.store.ListMatchesTicker(ctx, "ALL", "ALL", ""); err == nil {
		_ = s.hub.PublishTournament("ticker", ticker)
	}
	if standings, err := s.store.GetStandings(ctx); err == nil {
		_ = s.hub.PublishTournament("standings", standings)
	}
	if lb, err := s.store.GetLeaderboards(ctx); err == nil {
		_ = s.hub.PublishTournament("leaderboards", lb)
	}
	if sponsors, err := s.store.ListSponsors(ctx, true); err == nil {
		_ = s.hub.PublishTournament("sponsors", sponsors)
	}
	if s.backup != nil {
		s.backup.NotifyWrite()
	}
}

func (s *Server) handleManualBackup(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if s.backup == nil || !s.backup.Enabled() {
		writeError(w, http.StatusBadRequest, "supabase backup not configured")
		return
	}
	if err := s.backup.BackupNow(r.Context()); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePublicSponsors(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListSponsors(r.Context(), true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sponsors": items})
}

func (s *Server) handleAdminSponsors(w http.ResponseWriter, r *http.Request, u *auth.User) {
	items, err := s.store.ListSponsors(r.Context(), false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sponsors": items})
}

func (s *Server) handleCreateTeam(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.TeamInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	team, err := s.store.CreateTeam(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"team": team})
}

func (s *Server) handleUpdateTeam(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.UpdateTeamInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	team, err := s.store.UpdateTeam(r.Context(), r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"team": team})
}

func (s *Server) handleDeleteTeam(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if err := s.store.DeleteTeam(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "team not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCreatePlayer(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.PlayerInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	player, err := s.store.CreatePlayer(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"player": player})
}

func (s *Server) handleUpdatePlayer(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.UpdatePlayerInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	player, err := s.store.UpdatePlayer(r.Context(), r.PathValue("id"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "player not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"player": player})
}

func (s *Server) handleDeletePlayer(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if err := s.store.DeletePlayer(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "player not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUploadMedia(w http.ResponseWriter, r *http.Request, u *auth.User) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "file too large (max 10 MB)")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing file")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		writeError(w, http.StatusBadRequest, "unsupported format (use png, jpg, or webp)")
		return
	}

	kind := strings.ToLower(strings.TrimSpace(r.FormValue("kind")))
	subDir := "uploads"
	dstW, dstH := 256, 256
	switch kind {
	case "team_logo":
		subDir = "teams"
		dstW, dstH = 256, 256
	case "team_banner":
		subDir = "teams"
		dstW, dstH = 1200, 320
	case "player_photo":
		subDir = "players"
		dstW, dstH = 256, 256
	}

	srcImg, _, err := image.Decode(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid image file")
		return
	}
	dstImg := coverCropResize(srcImg, dstW, dstH)
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, dstImg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if s.cfg.CloudinaryURL != "" {
		cloudURL, err := uploadToCloudinaryFolder(r.Context(), s.cfg.CloudinaryURL, "image", "rpl_media", kind+".png", buf.Bytes())
		if err != nil {
			writeError(w, http.StatusBadGateway, "cloudinary upload failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"url": cloudURL})
		return
	}

	dir := filepath.Join(s.cfg.MediaDir, subDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := fmt.Sprintf("%s_%d.png", kind, time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"url": "/media/" + subDir + "/" + name})
}

func (s *Server) handleCreateSponsor(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.SponsorInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sp, err := s.store.CreateSponsor(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusCreated, map[string]any{"sponsor": sp})
}

func (s *Server) handleUpdateSponsor(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var in store.UpdateSponsorInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateSponsor(r.Context(), r.PathValue("id"), in); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "sponsor not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteSponsor(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if err := s.store.DeleteSponsor(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "sponsor not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.broadcastTournament(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUploadSponsorImage(w http.ResponseWriter, r *http.Request, u *auth.User) {
	r.Body = http.MaxBytesReader(w, r.Body, 15<<20) // 15 MB max (supports short MP4/WebM video ads)
	if err := r.ParseMultipartForm(15 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "file too large (max 15 MB)")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing file")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	mediaType := "IMAGE"
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		mediaType = "IMAGE"
	case ".mp4", ".webm":
		mediaType = "VIDEO"
	default:
		writeError(w, http.StatusBadRequest, "unsupported format (use png, jpg, webp, gif, mp4, or webm)")
		return
	}
	dir := filepath.Join(s.cfg.MediaDir, "sponsors")
	ensureLocalDir := func() error {
		return os.MkdirAll(dir, 0o755)
	}

	if mediaType == "IMAGE" && ext != ".gif" {
		place := strings.ToUpper(strings.TrimSpace(r.FormValue("placement")))
		srcImg, _, decErr := image.Decode(file)
		if decErr == nil {
			var dstImg *image.RGBA
			switch place {
			case "SIDEBAR":
				dstImg = coverCropResize(srcImg, 360, 300)
			case "OVERLAY":
				dstImg = coverCropResize(srcImg, 240, 60)
			default:
				sb := srcImg.Bounds()
				sw, sh := sb.Dx(), sb.Dy()
				if sw > 0 && sh > 0 && sw >= sh*3 {
					targetH := sh * 1120 / sw
					if targetH < 90 {
						targetH = 90
					}
					dstImg = coverCropResize(srcImg, 1120, targetH)
				} else {
					dstImg = coverCropResize(srcImg, 1120, 220)
				}
			}
			var buf bytes.Buffer
			if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, dstImg); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if s.cfg.CloudinaryURL != "" {
				cloudURL, err := uploadToCloudinary(r.Context(), s.cfg.CloudinaryURL, "image", "sponsor.png", buf.Bytes())
				if err != nil {
					writeError(w, http.StatusBadGateway, "cloudinary upload failed: "+err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, map[string]any{"url": cloudURL, "mediaType": "IMAGE"})
				return
			}
			if err := ensureLocalDir(); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			name := fmt.Sprintf("sp_%d.png", time.Now().UnixNano())
			if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"url": "/media/sponsors/" + name, "mediaType": "IMAGE"})
			return
		}
		_, _ = file.Seek(0, io.SeekStart)
	}

	if s.cfg.CloudinaryURL != "" {
		rawBytes, err := io.ReadAll(file)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resType := "image"
		if mediaType == "VIDEO" {
			resType = "video"
		}
		cloudURL, err := uploadToCloudinary(r.Context(), s.cfg.CloudinaryURL, resType, hdr.Filename, rawBytes)
		if err != nil {
			writeError(w, http.StatusBadGateway, "cloudinary upload failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"url": cloudURL, "mediaType": mediaType})
		return
	}

	if err := ensureLocalDir(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := fmt.Sprintf("sp_%d%s", time.Now().UnixNano(), ext)
	dstPath := filepath.Join(dir, name)
	dst, err := os.Create(dstPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"url": "/media/sponsors/" + name, "mediaType": mediaType})
}

func coverCropResize(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	// Compute source crop rectangle matching dstW/dstH aspect ratio (center crop)
	cropW, cropH := sw, sh
	if sw*dstH > dstW*sh {
		cropW = sh * dstW / dstH
	} else {
		cropH = sw * dstH / dstW
	}
	x0 := sb.Min.X + (sw-cropW)/2
	y0 := sb.Min.Y + (sh-cropH)/2
	cropRect := image.Rect(x0, y0, x0+cropW, y0+cropH)

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, cropRect, draw.Over, nil)
	return dst
}

func uploadToCloudinary(ctx context.Context, rawURL, resourceType, filename string, data []byte) (string, error) {
	return uploadToCloudinaryFolder(ctx, rawURL, resourceType, "rpl_sponsors", filename, data)
}

func uploadToCloudinaryFolder(ctx context.Context, rawURL, resourceType, folder, filename string, data []byte) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.User == nil {
		return "", fmt.Errorf("invalid CLOUDINARY_URL")
	}
	apiKey := u.User.Username()
	apiSecret, _ := u.User.Password()
	cloudName := u.Host
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	sigRaw := fmt.Sprintf("folder=%s&timestamp=%s%s", folder, ts, apiSecret)
	sum := sha1.Sum([]byte(sigRaw))
	sig := hex.EncodeToString(sum[:])

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("api_key", apiKey)
	_ = mw.WriteField("timestamp", ts)
	_ = mw.WriteField("folder", folder)
	_ = mw.WriteField("signature", sig)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(data); err != nil {
		return "", err
	}
	_ = mw.Close()

	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/%s/upload", cloudName, resourceType)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := (&http.Client{Timeout: 35 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var out struct {
		SecureURL string `json:"secure_url"`
		Error     *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("cloudinary HTTP %d", resp.StatusCode)
		}
		return "", err
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", errors.New(out.Error.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("cloudinary HTTP %d", resp.StatusCode)
	}
	if out.SecureURL == "" {
		return "", fmt.Errorf("empty secure_url from cloudinary")
	}
	return out.SecureURL, nil
}

// --- Static SPA + Pre-Compressed Assets + Dynamic OG Tag Injector ---

func (s *Server) handleStaticAndSPA(w http.ResponseWriter, r *http.Request) {
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean != "" && !strings.HasPrefix(clean, "match/") && !strings.HasPrefix(clean, "teams/") && !strings.HasPrefix(clean, "players/") && !strings.HasPrefix(clean, "scorer/") && !strings.HasPrefix(clean, "overlay/") {
		if s.tryServeStatic(w, r, clean) {
			return
		}
	}

	// SPA Fallback + Dynamic Open Graph Tags on /match/{id}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	ogTags := `<meta property="og:title" content="RPL 2026–27 Live Score | Ramchandrapur Premier League" />`
	if strings.HasPrefix(r.URL.Path, "/match/") {
		matchID := strings.TrimPrefix(r.URL.Path, "/match/")
		matchID = strings.Split(matchID, "/")[0]
		if snap, ok := s.hub.GetCachedSnapshot(matchID); ok {
			ogTags = buildOGMeta(snap)
		} else if snap, err := s.store.GetMatchSnapshot(r.Context(), matchID); err == nil {
			ogTags = buildOGMeta(snap)
		}
	}

	_, _ = w.Write(s.ogPrefix)
	_, _ = w.Write([]byte(ogTags))
	_, _ = w.Write(s.ogSuffix)
}

func (s *Server) tryServeStatic(w http.ResponseWriter, r *http.Request, relPath string) bool {
	if _, err := fs.Stat(s.staticFS, relPath); err != nil {
		return false
	}
	ext := path.Ext(relPath)
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Add("Vary", "Accept-Encoding")
	if strings.HasPrefix(relPath, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}

	ae := r.Header.Get("Accept-Encoding")
	if strings.Contains(ae, "br") {
		if data, err := fs.ReadFile(s.staticFS, relPath+".br"); err == nil {
			w.Header().Set("Content-Encoding", "br")
			_, _ = w.Write(data)
			return true
		}
	}
	if strings.Contains(ae, "gzip") {
		if data, err := fs.ReadFile(s.staticFS, relPath+".gz"); err == nil {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(data)
			return true
		}
	}
	data, err := fs.ReadFile(s.staticFS, relPath)
	if err != nil {
		return false
	}
	_, _ = w.Write(data)
	return true
}

func buildOGMeta(snap model.MatchLiveSnapshot) string {
	title := fmt.Sprintf("%s %d/%d (%s ov) vs %s — RPL 2026–27",
		snap.BattingTeam.Name, snap.Score.Runs, snap.Score.Wickets, snap.Score.Overs, snap.BowlingTeam.Name)
	desc := snap.ResultSummary
	if desc == "" {
		desc = snap.Equation
	}
	if desc == "" {
		desc = snap.TossSummary
	}
	return fmt.Sprintf(
		`<meta property="og:title" content="%s" /><meta property="og:description" content="%s" />`,
		html.EscapeString(title), html.EscapeString(desc),
	)
}

// --- JSON & Rate Limit Helpers ---

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

type rateBucket struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]*rateBucket
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, buckets: map[string]*rateBucket{}}
}

func (rl *rateLimiter) purgeExpiredLocked(now time.Time) {
	if len(rl.buckets) <= 256 {
		return
	}
	for k, b := range rl.buckets {
		if now.After(b.reset) {
			delete(rl.buckets, k)
		}
	}
}

func (rl *rateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	rl.purgeExpiredLocked(now)
	b, ok := rl.buckets[key]
	if !ok || now.After(b.reset) {
		rl.buckets[key] = &rateBucket{count: 1, reset: now.Add(rl.window)}
		return true
	}
	if b.count >= rl.limit {
		return false
	}
	b.count++
	return true
}

func (rl *rateLimiter) IsBlocked(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	rl.purgeExpiredLocked(now)
	b, ok := rl.buckets[key]
	if !ok || now.After(b.reset) {
		return false
	}
	return b.count >= rl.limit
}

func (rl *rateLimiter) RecordFailure(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	rl.purgeExpiredLocked(now)
	b, ok := rl.buckets[key]
	if !ok || now.After(b.reset) {
		rl.buckets[key] = &rateBucket{count: 1, reset: now.Add(rl.window)}
		return
	}
	b.count++
}

func (rl *rateLimiter) Reset(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.buckets, key)
}
