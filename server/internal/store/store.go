package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"rpl-live-score/internal/auth"
	"rpl-live-score/internal/db"
	"rpl-live-score/internal/engine"
	"rpl-live-score/internal/model"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrRevisionConflict = errors.New("revision conflict")
	ErrScorerLocked     = errors.New("scorer locked by another user")
)

type Store struct {
	pools    *db.Pools
	seasonID string
}

func New(pools *db.Pools, seasonID string) *Store {
	return &Store{pools: pools, seasonID: seasonID}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// --- Auth ---

func (s *Store) Login(ctx context.Context, username, password, ip, ua string) (*auth.User, string, error) {
	username = strings.TrimSpace(username)
	var u auth.User
	var hash string
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT id, username, display_name, role, password_hash
		FROM users
		WHERE username = ? AND is_active = 1
	`, username).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &hash)
	if err != nil {
		return nil, "", auth.ErrUnauthorized
	}
	if !auth.VerifyPassword(password, hash) {
		_, _ = s.pools.Writer.ExecContext(ctx, `
			INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, meta_json, ip_addr, created_at)
			VALUES (?, 'LOGIN_FAIL', 'user', ?, '{}', ?, ?)
		`, u.ID, username, ip, time.Now().Unix())
		return nil, "", auth.ErrUnauthorized
	}

	rawTok, tokHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now()
	_, err = s.pools.Writer.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, ip_addr, user_agent, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, tokHash, u.ID, ip, ua, now.Add(auth.SessionTTL).Unix(), now.Unix())
	if err != nil {
		return nil, "", err
	}
	return &u, rawTok, nil
}

func (s *Store) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.pools.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, auth.HashToken(rawToken))
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) {
	_, _ = s.pools.Writer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
}

func (s *Store) CreateUser(ctx context.Context, username, displayName, role, password string) (auth.User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return auth.User{}, err
	}
	u := auth.User{
		ID:          newID("u"),
		Username:    strings.TrimSpace(username),
		DisplayName: strings.TrimSpace(displayName),
		Role:        role,
	}
	_, err = s.pools.Writer.ExecContext(ctx, `
		INSERT INTO users (id, username, display_name, role, password_hash, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)
	`, u.ID, u.Username, u.DisplayName, u.Role, hash, time.Now().Unix())
	return u, err
}

// --- Public Reads ---

func (s *Store) ListTeams(ctx context.Context) ([]model.TeamSummary, error) {
	rows, err := s.pools.Reader.QueryContext(ctx, `
		SELECT id, name, name_bn, short_name, group_name, primary_hex, logo_url, banner_url
		FROM teams WHERE season_id = ? ORDER BY group_name, name
	`, s.seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.TeamSummary
	for rows.Next() {
		var t model.TeamSummary
		if err := rows.Scan(&t.ID, &t.Name, &t.NameBn, &t.ShortName, &t.GroupName, &t.PrimaryHex, &t.LogoURL, &t.BannerURL); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTeamWithPlayers(ctx context.Context, teamID string) (model.TeamSummary, []model.PlayerInfo, error) {
	var t model.TeamSummary
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT id, name, name_bn, short_name, group_name, primary_hex, logo_url, banner_url
		FROM teams WHERE id = ? AND season_id = ?
	`, teamID, s.seasonID).Scan(&t.ID, &t.Name, &t.NameBn, &t.ShortName, &t.GroupName, &t.PrimaryHex, &t.LogoURL, &t.BannerURL)
	if errors.Is(err, sql.ErrNoRows) {
		return t, nil, ErrNotFound
	}
	if err != nil {
		return t, nil, err
	}

	rows, err := s.pools.Reader.QueryContext(ctx, `
		SELECT id, team_id, name, name_bn, role, category, address, batting_hand, bowling_style, photo_sm_url, photo_md_url, is_captain, is_wk
		FROM players WHERE team_id = ? AND season_id = ? ORDER BY id
	`, teamID, s.seasonID)
	if err != nil {
		return t, nil, err
	}
	defer rows.Close()
	var players []model.PlayerInfo
	for rows.Next() {
		var p model.PlayerInfo
		var capInt, wkInt int
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Name, &p.NameBn, &p.Role, &p.Category, &p.Address, &p.BattingHand, &p.BowlingStyle, &p.PhotoSmURL, &p.PhotoMdURL, &capInt, &wkInt); err != nil {
			return t, nil, err
		}
		p.IsCaptain = capInt == 1
		p.IsWK = wkInt == 1
		players = append(players, p)
	}
	return t, players, rows.Err()
}

func (s *Store) GetPlayerProfile(ctx context.Context, playerID string) (map[string]any, error) {
	var p model.PlayerInfo
	var capInt, wkInt int
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT id, team_id, name, name_bn, role, category, address, batting_hand, bowling_style, photo_sm_url, photo_md_url, is_captain, is_wk
		FROM players WHERE id = ?
	`, playerID).Scan(&p.ID, &p.TeamID, &p.Name, &p.NameBn, &p.Role, &p.Category, &p.Address, &p.BattingHand, &p.BowlingStyle, &p.PhotoSmURL, &p.PhotoMdURL, &capInt, &wkInt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.IsCaptain = capInt == 1
	p.IsWK = wkInt == 1

	team, _, _ := s.GetTeamWithPlayers(ctx, p.TeamID)
	snaps, _ := s.loadAllSnapshots(ctx)
	teamsMap := s.teamsMap(ctx)
	playersMap := s.playersMap(ctx)
	stat := engine.ComputePlayerStats(teamsMap, playersMap, snaps, playerID)

	return map[string]any{
		"player": p,
		"team":   team,
		"stats":  stat,
	}, nil
}

func (s *Store) GetMatchSnapshot(ctx context.Context, matchID string) (model.MatchLiveSnapshot, error) {
	var raw string
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT snapshot_json FROM match_snapshots WHERE match_id = ?
	`, matchID).Scan(&raw)
	if err == nil && raw != "" {
		var snap model.MatchLiveSnapshot
		if err := json.Unmarshal([]byte(raw), &snap); err == nil {
			return snap, nil
		}
	}
	cfg, err := s.loadMatchConfig(ctx, s.pools.Reader, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	events, err := s.loadMatchEvents(ctx, s.pools.Reader, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return engine.ComputeMatchState(cfg, events)
}

func (s *Store) HydrateLiveMatches(ctx context.Context) ([]model.MatchLiveSnapshot, error) {
	rows, err := s.pools.Reader.QueryContext(ctx, `
		SELECT id FROM matches WHERE season_id = ? AND status IN ('LIVE', 'TOSS', 'INNINGS_BREAK')
	`, s.seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	var out []model.MatchLiveSnapshot
	for _, id := range ids {
		snap, err := s.GetMatchSnapshot(ctx, id)
		if err == nil {
			out = append(out, snap)
		}
	}
	return out, nil
}

func (s *Store) ListMatchesTicker(ctx context.Context, statusFilter, stageFilter, teamFilter string) ([]model.TickerItem, error) {
	snaps, err := s.loadAllSnapshots(ctx)
	if err != nil {
		return nil, err
	}
	var out []model.TickerItem
	for _, snap := range snaps {
		if statusFilter != "" && statusFilter != "ALL" && snap.Status != statusFilter {
			continue
		}
		if stageFilter != "" && stageFilter != "ALL" && snap.Stage != stageFilter {
			continue
		}
		if teamFilter != "" && snap.TeamA.ID != teamFilter && snap.TeamB.ID != teamFilter {
			continue
		}
		out = append(out, snapshotToTicker(snap))
	}
	return out, nil
}

func (s *Store) GetStandings(ctx context.Context) ([]model.StandingRow, error) {
	teams, err := s.ListTeams(ctx)
	if err != nil {
		return nil, err
	}
	snaps, err := s.loadAllSnapshots(ctx)
	if err != nil {
		return nil, err
	}
	return engine.ComputeStandings(s.seasonID, teams, snaps), nil
}

func (s *Store) GetLeaderboards(ctx context.Context) (model.Leaderboards, error) {
	snaps, err := s.loadAllSnapshots(ctx)
	if err != nil {
		return model.Leaderboards{}, err
	}
	return engine.ComputeLeaderboards(s.teamsMap(ctx), s.playersMap(ctx), snaps, 15, 2), nil
}

func (s *Store) GetBootstrap(ctx context.Context) (map[string]any, error) {
	teams, err := s.ListTeams(ctx)
	if err != nil {
		return nil, err
	}
	snaps, err := s.loadAllSnapshots(ctx)
	if err != nil {
		return nil, err
	}
	ticker := make([]model.TickerItem, 0, len(snaps))
	for _, sn := range snaps {
		ticker = append(ticker, snapshotToTicker(sn))
	}
	standings := engine.ComputeStandings(s.seasonID, teams, snaps)
	leaderboards := engine.ComputeLeaderboards(s.teamsMap(ctx), s.playersMap(ctx), snaps, 15, 2)

	var seasonName, seasonNameBn, formatType string
	_ = s.pools.Reader.QueryRowContext(ctx, `SELECT name, name_bn, format_type FROM seasons WHERE id = ?`, s.seasonID).Scan(&seasonName, &seasonNameBn, &formatType)
	sponsors, _ := s.ListSponsors(ctx, true)

	return map[string]any{
		"season": map[string]string{
			"id":         s.seasonID,
			"name":       seasonName,
			"nameBn":     seasonNameBn,
			"formatType": formatType,
		},
		"teams":        teams,
		"ticker":       ticker,
		"standings":    standings,
		"leaderboards": leaderboards,
		"sponsors":     sponsors,
	}, nil
}

// --- Sponsors ---

func (s *Store) ListSponsors(ctx context.Context, activeOnly bool) ([]model.Sponsor, error) {
	query := `SELECT id, season_id, name, tagline, media_type, image_url, poster_url, link_url, placement, sort_order, is_active FROM sponsors WHERE season_id = ?`
	if activeOnly {
		query += ` AND is_active = 1`
	}
	query += ` ORDER BY sort_order ASC, created_at DESC`
	rows, err := s.pools.Reader.QueryContext(ctx, query, s.seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Sponsor{}
	for rows.Next() {
		var sp model.Sponsor
		var active int
		if err := rows.Scan(&sp.ID, &sp.SeasonID, &sp.Name, &sp.Tagline, &sp.MediaType, &sp.ImageURL, &sp.PosterURL, &sp.LinkURL, &sp.Placement, &sp.SortOrder, &active); err != nil {
			return nil, err
		}
		sp.IsActive = active == 1
		out = append(out, sp)
	}
	return out, rows.Err()
}

type SponsorInput struct {
	Name      string `json:"name"`
	Tagline   string `json:"tagline"`
	MediaType string `json:"mediaType"`
	ImageURL  string `json:"imageUrl"`
	PosterURL string `json:"posterUrl"`
	LinkURL   string `json:"linkUrl"`
	Placement string `json:"placement"`
	SortOrder int    `json:"sortOrder"`
	IsActive  *bool  `json:"isActive"`
}

type UpdateSponsorInput struct {
	Name      *string `json:"name"`
	Tagline   *string `json:"tagline"`
	MediaType *string `json:"mediaType"`
	ImageURL  *string `json:"imageUrl"`
	PosterURL *string `json:"posterUrl"`
	LinkURL   *string `json:"linkUrl"`
	Placement *string `json:"placement"`
	SortOrder *int    `json:"sortOrder"`
	IsActive  *bool   `json:"isActive"`
}

func validateHTTPURL(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid link URL (must start with http:// or https://)")
	}
	return nil
}

func validateMediaURL(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "/media/") {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid media URL (must be /media/... or http(s)://...)")
	}
	return nil
}

func (s *Store) CreateSponsor(ctx context.Context, in SponsorInput) (model.Sponsor, error) {
	if strings.TrimSpace(in.Name) == "" && strings.TrimSpace(in.ImageURL) == "" {
		return model.Sponsor{}, fmt.Errorf("sponsor image/video or name is required")
	}
	if err := validateHTTPURL(in.LinkURL); err != nil {
		return model.Sponsor{}, err
	}
	if err := validateMediaURL(in.ImageURL); err != nil {
		return model.Sponsor{}, err
	}
	if err := validateMediaURL(in.PosterURL); err != nil {
		return model.Sponsor{}, err
	}
	placement := in.Placement
	if placement == "" {
		placement = "ALL"
	}
	mediaType := strings.ToUpper(strings.TrimSpace(in.MediaType))
	if mediaType != "VIDEO" {
		mediaType = "IMAGE"
	}
	active := 1
	if in.IsActive != nil && !*in.IsActive {
		active = 0
	}
	sp := model.Sponsor{
		ID:        newID("sp"),
		SeasonID:  s.seasonID,
		Name:      strings.TrimSpace(in.Name),
		Tagline:   strings.TrimSpace(in.Tagline),
		MediaType: mediaType,
		ImageURL:  strings.TrimSpace(in.ImageURL),
		PosterURL: strings.TrimSpace(in.PosterURL),
		LinkURL:   strings.TrimSpace(in.LinkURL),
		Placement: placement,
		SortOrder: in.SortOrder,
		IsActive:  active == 1,
	}
	_, err := s.pools.Writer.ExecContext(ctx, `
		INSERT INTO sponsors (id, season_id, name, tagline, media_type, image_url, poster_url, link_url, placement, sort_order, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, sp.ID, sp.SeasonID, sp.Name, sp.Tagline, sp.MediaType, sp.ImageURL, sp.PosterURL, sp.LinkURL, sp.Placement, sp.SortOrder, active, time.Now().Unix())
	return sp, err
}

func (s *Store) UpdateSponsor(ctx context.Context, id string, in UpdateSponsorInput) error {
	var curName, curTag, curType, curImg, curPoster, curLink, curPlace string
	var curOrder, curActive int
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT name, tagline, media_type, image_url, poster_url, link_url, placement, sort_order, is_active FROM sponsors WHERE id = ?
	`, id).Scan(&curName, &curTag, &curType, &curImg, &curPoster, &curLink, &curPlace, &curOrder, &curActive)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if in.Name != nil {
		curName = strings.TrimSpace(*in.Name)
	}
	if in.Tagline != nil {
		curTag = strings.TrimSpace(*in.Tagline)
	}
	if in.MediaType != nil {
		mt := strings.ToUpper(strings.TrimSpace(*in.MediaType))
		if mt == "VIDEO" {
			curType = "VIDEO"
		} else {
			curType = "IMAGE"
		}
	}
	if in.ImageURL != nil {
		if err := validateMediaURL(*in.ImageURL); err != nil {
			return err
		}
		curImg = strings.TrimSpace(*in.ImageURL)
	}
	if in.PosterURL != nil {
		if err := validateMediaURL(*in.PosterURL); err != nil {
			return err
		}
		curPoster = strings.TrimSpace(*in.PosterURL)
	}
	if in.LinkURL != nil {
		if err := validateHTTPURL(*in.LinkURL); err != nil {
			return err
		}
		curLink = strings.TrimSpace(*in.LinkURL)
	}
	if in.Placement != nil && strings.TrimSpace(*in.Placement) != "" {
		curPlace = strings.ToUpper(strings.TrimSpace(*in.Placement))
	}
	if in.SortOrder != nil {
		curOrder = *in.SortOrder
		if curOrder < 0 {
			curOrder = 0
		}
	}
	if in.IsActive != nil {
		if *in.IsActive {
			curActive = 1
		} else {
			curActive = 0
		}
	}
	_, err = s.pools.Writer.ExecContext(ctx, `
		UPDATE sponsors SET name=?, tagline=?, media_type=?, image_url=?, poster_url=?, link_url=?, placement=?, sort_order=?, is_active=? WHERE id=?
	`, curName, curTag, curType, curImg, curPoster, curLink, curPlace, curOrder, curActive, id)
	return err
}

func (s *Store) DeleteSponsor(ctx context.Context, id string) error {
	res, err := s.pools.Writer.ExecContext(ctx, `DELETE FROM sponsors WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetMatchCommentary(ctx context.Context, matchID string, innings int, beforeSeq int64, limit int) ([]model.CommentaryEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	cfg, err := s.loadMatchConfig(ctx, s.pools.Reader, matchID)
	if err != nil {
		return nil, err
	}
	events, err := s.loadMatchEvents(ctx, s.pools.Reader, matchID)
	if err != nil {
		return nil, err
	}
	snap, err := engine.ComputeMatchState(cfg, events)
	if err != nil {
		return nil, err
	}
	var out []model.CommentaryEntry
	for _, c := range snap.RecentCommentary {
		if innings > 0 && c.Innings != innings {
			continue
		}
		if beforeSeq > 0 && c.Seq >= beforeSeq {
			continue
		}
		out = append(out, c)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// --- Admin Team & Player CRUD ---

type TeamInput struct {
	Name       string `json:"name"`
	NameBn     string `json:"nameBn"`
	ShortName  string `json:"shortName"`
	GroupName  string `json:"groupName"`
	PrimaryHex string `json:"primaryHex"`
	LogoURL    string `json:"logoUrl"`
	BannerURL  string `json:"bannerUrl"`
}

type UpdateTeamInput struct {
	Name       *string `json:"name"`
	NameBn     *string `json:"nameBn"`
	ShortName  *string `json:"shortName"`
	GroupName  *string `json:"groupName"`
	PrimaryHex *string `json:"primaryHex"`
	LogoURL    *string `json:"logoUrl"`
	BannerURL  *string `json:"bannerUrl"`
}

type PlayerInput struct {
	TeamID       string `json:"teamId"`
	Name         string `json:"name"`
	NameBn       string `json:"nameBn"`
	Role         string `json:"role"`
	Category     string `json:"category"`
	Address      string `json:"address"`
	BattingHand  string `json:"battingHand"`
	BowlingStyle string `json:"bowlingStyle"`
	PhotoSmURL   string `json:"photoSmUrl"`
	PhotoMdURL   string `json:"photoMdUrl"`
	IsCaptain    bool   `json:"isCaptain"`
	IsWK         bool   `json:"isWk"`
}

type UpdatePlayerInput struct {
	TeamID       *string `json:"teamId"`
	Name         *string `json:"name"`
	NameBn       *string `json:"nameBn"`
	Role         *string `json:"role"`
	Category     *string `json:"category"`
	Address      *string `json:"address"`
	BattingHand  *string `json:"battingHand"`
	BowlingStyle *string `json:"bowlingStyle"`
	PhotoSmURL   *string `json:"photoSmUrl"`
	PhotoMdURL   *string `json:"photoMdUrl"`
	IsCaptain    *bool   `json:"isCaptain"`
	IsWK         *bool   `json:"isWk"`
}

func normalizeGroup(raw string) string {
	g := strings.ToUpper(strings.TrimSpace(raw))
	if g == "B" || g == "ALL" {
		return g
	}
	return "A"
}

func normalizeHex(raw string) string {
	h := strings.TrimSpace(raw)
	if len(h) == 7 && strings.HasPrefix(h, "#") {
		return h
	}
	return "#009270"
}

func normalizeRole(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "BATTER", "BOWLER", "ALL_ROUNDER", "WK_BATTER":
		return strings.ToUpper(strings.TrimSpace(raw))
	default:
		return "ALL_ROUNDER"
	}
}

func normalizeHand(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "LHB") {
		return "LHB"
	}
	return "RHB"
}

func (s *Store) CreateTeam(ctx context.Context, in TeamInput) (model.TeamSummary, error) {
	name := strings.TrimSpace(in.Name)
	short := strings.ToUpper(strings.TrimSpace(in.ShortName))
	if name == "" {
		return model.TeamSummary{}, fmt.Errorf("team name is required")
	}
	if short == "" {
		if len(name) >= 3 {
			short = strings.ToUpper(name[:3])
		} else {
			short = strings.ToUpper(name)
		}
	}
	if len(short) > 6 {
		return model.TeamSummary{}, fmt.Errorf("short name must be 6 characters or fewer")
	}
	if err := validateMediaURL(in.LogoURL); err != nil {
		return model.TeamSummary{}, err
	}
	if err := validateMediaURL(in.BannerURL); err != nil {
		return model.TeamSummary{}, err
	}

	t := model.TeamSummary{
		ID:         newID("team"),
		Name:       name,
		NameBn:     strings.TrimSpace(in.NameBn),
		ShortName:  short,
		GroupName:  normalizeGroup(in.GroupName),
		PrimaryHex: normalizeHex(in.PrimaryHex),
		LogoURL:    strings.TrimSpace(in.LogoURL),
		BannerURL:  strings.TrimSpace(in.BannerURL),
	}
	now := time.Now().Unix()

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.TeamSummary{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO teams (id, season_id, name, name_bn, short_name, group_name, primary_hex, logo_url, banner_url, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, t.ID, s.seasonID, t.Name, t.NameBn, t.ShortName, t.GroupName, t.PrimaryHex, t.LogoURL, t.BannerURL, now); err != nil {
		return model.TeamSummary{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO season_standings (season_id, team_id, group_name, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(season_id, team_id) DO NOTHING
	`, s.seasonID, t.ID, t.GroupName, now); err != nil {
		return model.TeamSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.TeamSummary{}, err
	}
	return t, nil
}

func (s *Store) UpdateTeam(ctx context.Context, id string, in UpdateTeamInput) (model.TeamSummary, error) {
	var t model.TeamSummary
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT id, name, name_bn, short_name, group_name, primary_hex, logo_url, banner_url
		FROM teams WHERE id = ? AND season_id = ?
	`, id, s.seasonID).Scan(&t.ID, &t.Name, &t.NameBn, &t.ShortName, &t.GroupName, &t.PrimaryHex, &t.LogoURL, &t.BannerURL)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return t, fmt.Errorf("team name cannot be empty")
		}
		t.Name = name
	}
	if in.NameBn != nil {
		t.NameBn = strings.TrimSpace(*in.NameBn)
	}
	if in.ShortName != nil {
		short := strings.ToUpper(strings.TrimSpace(*in.ShortName))
		if short == "" || len(short) > 6 {
			return t, fmt.Errorf("short name must be 1 to 6 characters")
		}
		t.ShortName = short
	}
	if in.GroupName != nil {
		t.GroupName = normalizeGroup(*in.GroupName)
	}
	if in.PrimaryHex != nil {
		t.PrimaryHex = normalizeHex(*in.PrimaryHex)
	}
	if in.LogoURL != nil {
		if err := validateMediaURL(*in.LogoURL); err != nil {
			return t, err
		}
		t.LogoURL = strings.TrimSpace(*in.LogoURL)
	}
	if in.BannerURL != nil {
		if err := validateMediaURL(*in.BannerURL); err != nil {
			return t, err
		}
		t.BannerURL = strings.TrimSpace(*in.BannerURL)
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE teams SET name=?, name_bn=?, short_name=?, group_name=?, primary_hex=?, logo_url=?, banner_url=?
		WHERE id=? AND season_id=?
	`, t.Name, t.NameBn, t.ShortName, t.GroupName, t.PrimaryHex, t.LogoURL, t.BannerURL, t.ID, s.seasonID); err != nil {
		return t, err
	}
	_, _ = tx.ExecContext(ctx, `
		UPDATE season_standings SET group_name=?, updated_at=? WHERE season_id=? AND team_id=?
	`, t.GroupName, time.Now().Unix(), s.seasonID, t.ID)

	if err := tx.Commit(); err != nil {
		return t, err
	}
	return t, nil
}

func (s *Store) DeleteTeam(ctx context.Context, id string) error {
	var matchCount, playerCount int
	_ = s.pools.Reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM matches WHERE team_a_id = ? OR team_b_id = ? OR toss_winner_id = ? OR winner_team_id = ?
	`, id, id, id, id).Scan(&matchCount)
	if matchCount > 0 {
		return fmt.Errorf("cannot delete team with existing matches")
	}
	_ = s.pools.Reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM players WHERE team_id = ?
	`, id).Scan(&playerCount)
	if playerCount > 0 {
		return fmt.Errorf("move or delete all %d players from this team first", playerCount)
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, _ = tx.ExecContext(ctx, `DELETE FROM season_standings WHERE season_id = ? AND team_id = ?`, s.seasonID, id)
	res, err := tx.ExecContext(ctx, `DELETE FROM teams WHERE id = ? AND season_id = ?`, id, s.seasonID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) CreatePlayer(ctx context.Context, in PlayerInput) (model.PlayerInfo, error) {
	name := strings.TrimSpace(in.Name)
	teamID := strings.TrimSpace(in.TeamID)
	if name == "" {
		return model.PlayerInfo{}, fmt.Errorf("player name is required")
	}
	var teamExists int
	if err := s.pools.Reader.QueryRowContext(ctx, `SELECT 1 FROM teams WHERE id = ? AND season_id = ?`, teamID, s.seasonID).Scan(&teamExists); err != nil {
		return model.PlayerInfo{}, fmt.Errorf("selected team not found")
	}
	if err := validateMediaURL(in.PhotoSmURL); err != nil {
		return model.PlayerInfo{}, err
	}
	if err := validateMediaURL(in.PhotoMdURL); err != nil {
		return model.PlayerInfo{}, err
	}

	sm := strings.TrimSpace(in.PhotoSmURL)
	md := strings.TrimSpace(in.PhotoMdURL)
	if sm == "" && md != "" {
		sm = md
	}
	if md == "" && sm != "" {
		md = sm
	}

	p := model.PlayerInfo{
		ID:           newID("p"),
		TeamID:       teamID,
		Name:         name,
		NameBn:       strings.TrimSpace(in.NameBn),
		Role:         normalizeRole(in.Role),
		Category:     strings.TrimSpace(in.Category),
		Address:      strings.TrimSpace(in.Address),
		BattingHand:  normalizeHand(in.BattingHand),
		BowlingStyle: strings.TrimSpace(in.BowlingStyle),
		PhotoSmURL:   sm,
		PhotoMdURL:   md,
		IsCaptain:    in.IsCaptain,
		IsWK:         in.IsWK,
	}
	capInt, wkInt := 0, 0
	if p.IsCaptain {
		capInt = 1
	}
	if p.IsWK {
		wkInt = 1
	}
	now := time.Now().Unix()

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.PlayerInfo{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO players (
			id, team_id, season_id, name, name_bn, role, category, address,
			batting_hand, bowling_style, photo_sm_url, photo_md_url, is_captain, is_wk, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, p.ID, p.TeamID, s.seasonID, p.Name, p.NameBn, p.Role, p.Category, p.Address,
		p.BattingHand, p.BowlingStyle, p.PhotoSmURL, p.PhotoMdURL, capInt, wkInt, now); err != nil {
		return model.PlayerInfo{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO season_player_stats (season_id, player_id, team_id, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(season_id, player_id) DO NOTHING
	`, s.seasonID, p.ID, p.TeamID, now); err != nil {
		return model.PlayerInfo{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PlayerInfo{}, err
	}
	return p, nil
}

func (s *Store) UpdatePlayer(ctx context.Context, id string, in UpdatePlayerInput) (model.PlayerInfo, error) {
	var p model.PlayerInfo
	var capInt, wkInt int
	err := s.pools.Reader.QueryRowContext(ctx, `
		SELECT id, team_id, name, name_bn, role, category, address, batting_hand, bowling_style, photo_sm_url, photo_md_url, is_captain, is_wk
		FROM players WHERE id = ? AND season_id = ?
	`, id, s.seasonID).Scan(&p.ID, &p.TeamID, &p.Name, &p.NameBn, &p.Role, &p.Category, &p.Address, &p.BattingHand, &p.BowlingStyle, &p.PhotoSmURL, &p.PhotoMdURL, &capInt, &wkInt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.IsCaptain = capInt == 1
	p.IsWK = wkInt == 1

	if in.TeamID != nil {
		tid := strings.TrimSpace(*in.TeamID)
		var teamExists int
		if err := s.pools.Reader.QueryRowContext(ctx, `SELECT 1 FROM teams WHERE id = ? AND season_id = ?`, tid, s.seasonID).Scan(&teamExists); err != nil {
			return p, fmt.Errorf("target team not found")
		}
		p.TeamID = tid
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return p, fmt.Errorf("player name cannot be empty")
		}
		p.Name = name
	}
	if in.NameBn != nil {
		p.NameBn = strings.TrimSpace(*in.NameBn)
	}
	if in.Role != nil {
		p.Role = normalizeRole(*in.Role)
	}
	if in.Category != nil {
		p.Category = strings.TrimSpace(*in.Category)
	}
	if in.Address != nil {
		p.Address = strings.TrimSpace(*in.Address)
	}
	if in.BattingHand != nil {
		p.BattingHand = normalizeHand(*in.BattingHand)
	}
	if in.BowlingStyle != nil {
		p.BowlingStyle = strings.TrimSpace(*in.BowlingStyle)
	}
	if in.PhotoSmURL != nil {
		if err := validateMediaURL(*in.PhotoSmURL); err != nil {
			return p, err
		}
		p.PhotoSmURL = strings.TrimSpace(*in.PhotoSmURL)
	}
	if in.PhotoMdURL != nil {
		if err := validateMediaURL(*in.PhotoMdURL); err != nil {
			return p, err
		}
		p.PhotoMdURL = strings.TrimSpace(*in.PhotoMdURL)
	}
	if p.PhotoSmURL == "" && p.PhotoMdURL != "" {
		p.PhotoSmURL = p.PhotoMdURL
	}
	if p.PhotoMdURL == "" && p.PhotoSmURL != "" {
		p.PhotoMdURL = p.PhotoSmURL
	}
	if in.IsCaptain != nil {
		p.IsCaptain = *in.IsCaptain
	}
	if in.IsWK != nil {
		p.IsWK = *in.IsWK
	}
	capInt, wkInt = 0, 0
	if p.IsCaptain {
		capInt = 1
	}
	if p.IsWK {
		wkInt = 1
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE players
		SET team_id=?, name=?, name_bn=?, role=?, category=?, address=?,
		    batting_hand=?, bowling_style=?, photo_sm_url=?, photo_md_url=?, is_captain=?, is_wk=?
		WHERE id=? AND season_id=?
	`, p.TeamID, p.Name, p.NameBn, p.Role, p.Category, p.Address,
		p.BattingHand, p.BowlingStyle, p.PhotoSmURL, p.PhotoMdURL, capInt, wkInt, p.ID, s.seasonID); err != nil {
		return p, err
	}
	_, _ = tx.ExecContext(ctx, `
		UPDATE season_player_stats SET team_id=?, updated_at=? WHERE season_id=? AND player_id=?
	`, p.TeamID, time.Now().Unix(), s.seasonID, p.ID)

	if err := tx.Commit(); err != nil {
		return p, err
	}
	return p, nil
}

func (s *Store) DeletePlayer(ctx context.Context, id string) error {
	var used int
	_ = s.pools.Reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM match_events
		WHERE striker_id = ? OR non_striker_id = ? OR bowler_id = ?
		   OR dismissed_player_id = ? OR fielder_id = ? OR next_batter_id = ?
	`, id, id, id, id, id, id).Scan(&used)
	if used > 0 {
		return fmt.Errorf("cannot delete player who appears in match events")
	}
	var potmUsed int
	likePattern := "%" + id + "%"
	_ = s.pools.Reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM matches
		WHERE potm_player_id = ? OR team_a_xi_json LIKE ? OR team_b_xi_json LIKE ?
	`, id, likePattern, likePattern).Scan(&potmUsed)
	if potmUsed > 0 {
		return fmt.Errorf("cannot delete player assigned to a match Playing XI or POTM")
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, _ = tx.ExecContext(ctx, `DELETE FROM season_player_stats WHERE season_id = ? AND player_id = ?`, s.seasonID, id)
	res, err := tx.ExecContext(ctx, `DELETE FROM players WHERE id = ? AND season_id = ?`, id, s.seasonID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// --- Admin Mutations ---

type CreateMatchInput struct {
	TeamAID           string `json:"teamAId"`
	TeamBID           string `json:"teamBId"`
	Stage             string `json:"stage"`
	GroupName         string `json:"groupName"`
	Venue             string `json:"venue"`
	ScheduledAt       int64  `json:"scheduledAt"`
	OversLimit        int    `json:"oversLimit"`
	MaxOversPerBowler int    `json:"maxOversPerBowler"`
}

func (s *Store) CreateMatch(ctx context.Context, in CreateMatchInput) (model.MatchLiveSnapshot, error) {
	if in.TeamAID == "" || in.TeamBID == "" || in.TeamAID == in.TeamBID {
		return model.MatchLiveSnapshot{}, fmt.Errorf("two distinct teams are required")
	}
	if in.OversLimit <= 0 {
		in.OversLimit = 14
	}
	if in.MaxOversPerBowler <= 0 {
		in.MaxOversPerBowler = 3
	}
	if in.Stage == "" {
		in.Stage = "GROUP"
	}
	if in.GroupName == "" {
		in.GroupName = "A"
	}
	if in.Venue == "" {
		in.Venue = "Ramchandrapur Field"
	}
	if in.ScheduledAt <= 0 {
		in.ScheduledAt = time.Now().Unix()
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	defer tx.Rollback()

	var maxNum sql.NullInt64
	_ = tx.QueryRowContext(ctx, `SELECT MAX(match_number) FROM matches WHERE season_id = ?`, s.seasonID).Scan(&maxNum)
	matchNum := int(maxNum.Int64) + 1
	matchID := newID("m")
	now := time.Now().Unix()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO matches (
			id, season_id, match_number, stage, group_name, team_a_id, team_b_id,
			venue, scheduled_at, overs_limit, max_overs_per_bowler, status,
			revision, last_seq, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'UPCOMING', 1, 0, ?, ?)
	`, matchID, s.seasonID, matchNum, in.Stage, in.GroupName, in.TeamAID, in.TeamBID,
		in.Venue, in.ScheduledAt, in.OversLimit, in.MaxOversPerBowler, now, now); err != nil {
		return model.MatchLiveSnapshot{}, err
	}

	snap, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

type UpdateMatchMetaInput struct {
	ScheduledAt       int64  `json:"scheduledAt"`
	Venue             string `json:"venue"`
	Stage             string `json:"stage"`
	OversLimit        int    `json:"oversLimit"`
	MaxOversPerBowler int    `json:"maxOversPerBowler"`
}

func (s *Store) UpdateMatchMeta(ctx context.Context, matchID string, in UpdateMatchMetaInput) (model.MatchLiveSnapshot, error) {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE matches
		SET scheduled_at = CASE WHEN ? > 0 THEN ? ELSE scheduled_at END,
		    venue = CASE WHEN ? != '' THEN ? ELSE venue END,
		    stage = CASE WHEN ? != '' THEN ? ELSE stage END,
		    overs_limit = CASE WHEN ? > 0 THEN ? ELSE overs_limit END,
		    max_overs_per_bowler = CASE WHEN ? > 0 THEN ? ELSE max_overs_per_bowler END,
		    revision = revision + 1, updated_at = ?
		WHERE id = ?
	`, in.ScheduledAt, in.ScheduledAt, in.Venue, in.Venue, in.Stage, in.Stage, in.OversLimit, in.OversLimit, in.MaxOversPerBowler, in.MaxOversPerBowler, time.Now().Unix(), matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.MatchLiveSnapshot{}, ErrNotFound
	}
	snap, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

func (s *Store) DeleteMatch(ctx context.Context, matchID string) error {
	res, err := s.pools.Writer.ExecContext(ctx, `DELETE FROM matches WHERE id = ?`, matchID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GenerateSemiFinals(ctx context.Context, oversLimit, maxOversPerBowler int, startTime int64, venue string) (int, error) {
	standings, err := s.GetStandings(ctx)
	if err != nil {
		return 0, err
	}
	var grpA, grpB []model.StandingRow
	for _, r := range standings {
		if r.GroupName == "B" {
			grpB = append(grpB, r)
		} else {
			grpA = append(grpA, r)
		}
	}
	if len(grpA) < 2 || len(grpB) < 2 {
		return 0, fmt.Errorf("need at least 2 teams in Group A and Group B")
	}
	if oversLimit <= 0 {
		oversLimit = 14
	}
	if maxOversPerBowler <= 0 {
		maxOversPerBowler = 3
	}
	if startTime <= 0 {
		startTime = time.Now().Unix()
	}
	if venue == "" {
		venue = "Ramchandrapur Field"
	}

	pairs := [][2]string{
		{grpA[0].TeamID, grpB[1].TeamID},
		{grpB[0].TeamID, grpA[1].TeamID},
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var maxNum sql.NullInt64
	_ = tx.QueryRowContext(ctx, `SELECT MAX(match_number) FROM matches WHERE season_id = ?`, s.seasonID).Scan(&maxNum)
	nextNum := int(maxNum.Int64) + 1
	now := time.Now().Unix()

	for idx, p := range pairs {
		matchID := newID("m")
		sched := startTime + int64(idx)*10800
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO matches (
				id, season_id, match_number, stage, group_name, team_a_id, team_b_id,
				venue, scheduled_at, overs_limit, max_overs_per_bowler, status,
				revision, last_seq, created_at, updated_at
			) VALUES (?, ?, ?, 'SEMI_FINAL', 'ALL', ?, ?, ?, ?, ?, ?, 'UPCOMING', 1, 0, ?, ?)
		`, matchID, s.seasonID, nextNum+idx, p[0], p[1], venue, sched, oversLimit, maxOversPerBowler, now, now); err != nil {
			return 0, err
		}
		if _, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(pairs), nil
}

func (s *Store) GenerateSchedule(ctx context.Context, formatType string, oversLimit, maxOversPerBowler int, startTime int64, venue string) (int, error) {
	teams, err := s.ListTeams(ctx)
	if err != nil {
		return 0, err
	}
	if oversLimit <= 0 {
		oversLimit = 14
	}
	if maxOversPerBowler <= 0 {
		maxOversPerBowler = 3
	}
	if startTime <= 0 {
		startTime = time.Now().Unix()
	}
	if venue == "" {
		venue = "Ramchandrapur Field"
	}

	type pair struct {
		a, b  model.TeamSummary
		group string
	}
	var fixtures []pair
	if formatType == "ROUND_ROBIN" {
		for i := 0; i < len(teams); i++ {
			for j := i + 1; j < len(teams); j++ {
				fixtures = append(fixtures, pair{a: teams[i], b: teams[j], group: "ALL"})
			}
		}
	} else {
		var grpA, grpB []model.TeamSummary
		for _, t := range teams {
			if t.GroupName == "B" {
				grpB = append(grpB, t)
			} else {
				grpA = append(grpA, t)
			}
		}
		for i := 0; i < len(grpA); i++ {
			for j := i + 1; j < len(grpA); j++ {
				fixtures = append(fixtures, pair{a: grpA[i], b: grpA[j], group: "A"})
			}
		}
		for i := 0; i < len(grpB); i++ {
			for j := i + 1; j < len(grpB); j++ {
				fixtures = append(fixtures, pair{a: grpB[i], b: grpB[j], group: "B"})
			}
		}
	}

	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var maxNum sql.NullInt64
	_ = tx.QueryRowContext(ctx, `SELECT MAX(match_number) FROM matches WHERE season_id = ?`, s.seasonID).Scan(&maxNum)
	nextNum := int(maxNum.Int64) + 1
	now := time.Now().Unix()

	for idx, f := range fixtures {
		matchID := newID("m")
		sched := startTime + int64(idx)*10800
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO matches (
				id, season_id, match_number, stage, group_name, team_a_id, team_b_id,
				venue, scheduled_at, overs_limit, max_overs_per_bowler, status,
				revision, last_seq, created_at, updated_at
			) VALUES (?, ?, ?, 'GROUP', ?, ?, ?, ?, ?, ?, ?, 'UPCOMING', 1, 0, ?, ?)
		`, matchID, s.seasonID, nextNum+idx, f.group, f.a.ID, f.b.ID, venue, sched, oversLimit, maxOversPerBowler, now, now); err != nil {
			return 0, err
		}
		if _, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(fixtures), nil
}

type MatchSetupInput struct {
	TeamAXI      []string `json:"teamAXi"`
	TeamBXI      []string `json:"teamBXi"`
	TossWinnerID string   `json:"tossWinnerId"`
	TossDecision string   `json:"tossDecision"` // BAT | BOWL
	Status       string   `json:"status"`       // TOSS | LIVE
}

func (s *Store) UpdateMatchSetup(ctx context.Context, matchID string, in MatchSetupInput) (model.MatchLiveSnapshot, error) {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	defer tx.Rollback()

	axi, _ := json.Marshal(in.TeamAXI)
	bxi, _ := json.Marshal(in.TeamBXI)
	status := in.Status
	if status == "" {
		status = "LIVE"
	}
	var tossWin, tossDec any
	if in.TossWinnerID != "" {
		tossWin = in.TossWinnerID
	}
	if in.TossDecision != "" {
		tossDec = strings.ToUpper(in.TossDecision)
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE matches
		SET team_a_xi_json = ?, team_b_xi_json = ?, toss_winner_id = ?, toss_decision = ?,
		    status = ?, revision = revision + 1, updated_at = ?
		WHERE id = ?
	`, string(axi), string(bxi), tossWin, tossDec, status, time.Now().Unix(), matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.MatchLiveSnapshot{}, ErrNotFound
	}

	snap, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

type CompleteMatchInput struct {
	Status        string `json:"status"` // COMPLETED | ABANDONED
	WinnerTeamID  string `json:"winnerTeamId"`
	ResultType    string `json:"resultType"`
	ResultSummary string `json:"resultSummary"`
	PotmPlayerID  string `json:"potmPlayerId"`
}

func (s *Store) CompleteMatch(ctx context.Context, matchID, actorID, ip string, in CompleteMatchInput) (model.MatchLiveSnapshot, error) {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	defer tx.Rollback()

	status := in.Status
	if status == "" {
		status = "COMPLETED"
	}
	var winID, potmID any
	if in.WinnerTeamID != "" {
		winID = in.WinnerTeamID
	}
	if in.PotmPlayerID != "" {
		potmID = in.PotmPlayerID
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE matches
		SET status = ?, winner_team_id = ?, result_type = ?, result_summary = ?, potm_player_id = ?,
		    revision = revision + 1, updated_at = ?
		WHERE id = ?
	`, status, winID, in.ResultType, in.ResultSummary, potmID, time.Now().Unix(), matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.MatchLiveSnapshot{}, ErrNotFound
	}

	_, _ = tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, meta_json, ip_addr, created_at)
		VALUES (?, 'MATCH_COMPLETE', 'match', ?, ?, ?, ?)
	`, actorID, matchID, fmt.Sprintf(`{"status":%q,"summary":%q}`, status, in.ResultSummary), ip, time.Now().Unix())

	snap, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

// --- Scorer Lock & Ball Events ---

func (s *Store) AcquireScorerLock(ctx context.Context, matchID string, user *auth.User, force bool) error {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var activeID sql.NullString
	var lockUntil int64
	err = tx.QueryRowContext(ctx, `SELECT active_scorer_id, scorer_lock_until FROM matches WHERE id = ?`, matchID).Scan(&activeID, &lockUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	if !force && activeID.Valid && activeID.String != "" && activeID.String != user.ID && lockUntil > now {
		return ErrScorerLocked
	}
	if force && user.Role != "ADMIN" && activeID.Valid && activeID.String != user.ID {
		return ErrScorerLocked
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE matches SET active_scorer_id = ?, scorer_lock_until = ?, updated_at = ? WHERE id = ?
	`, user.ID, now+300, now, matchID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AppendEvents(ctx context.Context, matchID string, user *auth.User, expectedRev int64, incoming []model.MatchEvent) (model.MatchLiveSnapshot, bool, error) {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}
	defer tx.Rollback()

	var rev, lastSeq int64
	var activeID sql.NullString
	var lockUntil int64
	err = tx.QueryRowContext(ctx, `
		SELECT revision, last_seq, active_scorer_id, scorer_lock_until FROM matches WHERE id = ?
	`, matchID).Scan(&rev, &lastSeq, &activeID, &lockUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return model.MatchLiveSnapshot{}, false, ErrNotFound
	}
	if err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}

	now := time.Now().Unix()
	if user.Role != "ADMIN" && activeID.Valid && activeID.String != "" && activeID.String != user.ID && lockUntil > now {
		return model.MatchLiveSnapshot{}, false, ErrScorerLocked
	}

	// Idempotency check: if all incoming events already exist, return current snapshot cleanly
	allDup := true
	var toInsert []model.MatchEvent
	for _, ev := range incoming {
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT 1 FROM match_events WHERE id = ?`, ev.ID).Scan(&exists)
		if exists == 1 {
			continue
		}
		allDup = false
		toInsert = append(toInsert, ev)
	}
	if allDup && len(incoming) > 0 {
		_ = tx.Rollback()
		snap, err := s.GetMatchSnapshot(ctx, matchID)
		if err != nil {
			return model.MatchLiveSnapshot{}, false, err
		}
		return snap, true, nil
	}

	if expectedRev < 0 || expectedRev != rev {
		return model.MatchLiveSnapshot{}, false, ErrRevisionConflict
	}

	// Load existing config & events, validate with engine BEFORE committing
	cfg, err := s.loadMatchConfigTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}
	existingEvents, err := s.loadMatchEventsTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}

	for i := range toInsert {
		lastSeq++
		toInsert[i].Seq = lastSeq
		toInsert[i].MatchID = matchID
		if toInsert[i].PenaltyType == "" {
			toInsert[i].PenaltyType = "none"
		}
		if toInsert[i].ByeType == "" {
			toInsert[i].ByeType = "none"
		}
		if toInsert[i].NextBatterEnd == "" {
			toInsert[i].NextBatterEnd = "striker"
		}
		if toInsert[i].PayloadJSON == "" {
			toInsert[i].PayloadJSON = "{}"
		}
		existingEvents = append(existingEvents, toInsert[i])
	}

	cfg.Revision = rev + 1
	cfg.LastSeq = lastSeq
	snap, err := engine.ComputeMatchState(cfg, existingEvents)
	if err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}

	for _, ev := range toInsert {
		var sID, nsID, bwID, disID, fldID, nbID any
		if ev.StrikerID != "" {
			sID = ev.StrikerID
		}
		if ev.NonStrikerID != "" {
			nsID = ev.NonStrikerID
		}
		if ev.BowlerID != "" {
			bwID = ev.BowlerID
		}
		if ev.DismissedPlayerID != "" {
			disID = ev.DismissedPlayerID
		}
		if ev.FielderID != "" {
			fldID = ev.FielderID
		}
		if ev.NextBatterID != "" {
			nbID = ev.NextBatterID
		}
		isSuper := 0
		if ev.IsSuperOver {
			isSuper = 1
		}
		isWkt := 0
		if ev.IsWicket {
			isWkt = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO match_events (
				id, match_id, seq, kind, innings, is_super_over,
				striker_id, non_striker_id, bowler_id,
				runs_off_bat, penalty_type, penalty_runs, bye_type, bye_runs,
				is_wicket, wicket_type, dismissed_player_id, fielder_id, next_batter_id, next_batter_end,
				custom_note, payload_json, is_deleted, created_by, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
		`, ev.ID, matchID, ev.Seq, ev.Kind, ev.Innings, isSuper,
			sID, nsID, bwID,
			ev.RunsOffBat, ev.PenaltyType, ev.PenaltyRuns, ev.ByeType, ev.ByeRuns,
			isWkt, ev.WicketType, disID, fldID, nbID, ev.NextBatterEnd,
			ev.CustomNote, ev.PayloadJSON, user.ID, now); err != nil {
			return model.MatchLiveSnapshot{}, false, err
		}
	}

	var winID any
	if snap.WinnerTeamID != "" {
		winID = snap.WinnerTeamID
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE matches
		SET revision = ?, last_seq = ?, status = ?, winner_team_id = COALESCE(?, winner_team_id),
		    result_type = CASE WHEN ? != '' THEN ? ELSE result_type END,
		    result_summary = CASE WHEN ? != '' THEN ? ELSE result_summary END,
		    active_scorer_id = ?, scorer_lock_until = ?, updated_at = ?
		WHERE id = ?
	`, cfg.Revision, cfg.LastSeq, snap.Status, winID, snap.ResultType, snap.ResultType, snap.ResultSummary, snap.ResultSummary, user.ID, now+300, now, matchID); err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}

	if err := s.saveSnapshotTx(ctx, tx, snap); err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, false, err
	}
	return snap, false, nil
}

func (s *Store) UndoLastEvent(ctx context.Context, matchID string, user *auth.User, ip string, expectedRev int64) (model.MatchLiveSnapshot, error) {
	tx, err := s.pools.BeginImmediate(ctx)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	defer tx.Rollback()

	var rev int64
	var activeID sql.NullString
	var lockUntil int64
	err = tx.QueryRowContext(ctx, `
		SELECT revision, active_scorer_id, scorer_lock_until FROM matches WHERE id = ?
	`, matchID).Scan(&rev, &activeID, &lockUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return model.MatchLiveSnapshot{}, err
	}
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	now := time.Now().Unix()
	if user.Role != "ADMIN" && activeID.Valid && activeID.String != "" && activeID.String != user.ID && lockUntil > now {
		return model.MatchLiveSnapshot{}, ErrScorerLocked
	}
	if expectedRev < 0 || expectedRev != rev {
		return model.MatchLiveSnapshot{}, ErrRevisionConflict
	}

	var lastID string
	var maxSeq int64
	err = tx.QueryRowContext(ctx, `
		SELECT id, seq FROM match_events WHERE match_id = ? AND is_deleted = 0 ORDER BY seq DESC LIMIT 1
	`, matchID).Scan(&lastID, &maxSeq)
	if errors.Is(err, sql.ErrNoRows) {
		snap, err := s.recomputeAndSaveSnapshotTx(ctx, tx, matchID)
		_ = tx.Commit()
		return snap, err
	}
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE match_events SET is_deleted = 1, edited_at = ? WHERE id = ?`, now, lastID); err != nil {
		return model.MatchLiveSnapshot{}, err
	}

	var newLastSeq sql.NullInt64
	_ = tx.QueryRowContext(ctx, `SELECT MAX(seq) FROM match_events WHERE match_id = ? AND is_deleted = 0`, matchID).Scan(&newLastSeq)

	// Recompute snapshot from remaining events to derive accurate status (e.g. LIVE vs INNINGS_BREAK vs UPCOMING).
	cfg, err := s.loadMatchConfigTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	remEvents, err := s.loadMatchEventsTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	newStatus := "UPCOMING"
	if len(remEvents) > 0 {
		newStatus = "LIVE"
	} else if cfg.TossWinnerID != "" {
		newStatus = "TOSS"
	}
	cfg.Status = newStatus
	cfg.Revision = rev + 1
	cfg.LastSeq = newLastSeq.Int64
	snap, err := engine.ComputeMatchState(cfg, remEvents)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE matches
		SET revision = ?, last_seq = ?, status = ?,
		    winner_team_id = CASE WHEN ? != '' THEN ? ELSE NULL END,
		    result_type = ?, result_summary = ?, updated_at = ?
		WHERE id = ?
	`, cfg.Revision, cfg.LastSeq, snap.Status, snap.WinnerTeamID, snap.WinnerTeamID, snap.ResultType, snap.ResultSummary, now, matchID); err != nil {
		return model.MatchLiveSnapshot{}, err
	}

	_, _ = tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, meta_json, ip_addr, created_at)
		VALUES (?, 'BALL_UNDO', 'match_event', ?, ?, ?, ?)
	`, user.ID, lastID, fmt.Sprintf(`{"matchId":%q,"seq":%d}`, matchID, maxSeq), ip, now)

	if err := s.saveSnapshotTx(ctx, tx, snap); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

// --- Internal helpers ---

func (s *Store) recomputeAndSaveSnapshotTx(ctx context.Context, tx *sql.Tx, matchID string) (model.MatchLiveSnapshot, error) {
	cfg, err := s.loadMatchConfigTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	events, err := s.loadMatchEventsTx(ctx, tx, matchID)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	snap, err := engine.ComputeMatchState(cfg, events)
	if err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	if err := s.saveSnapshotTx(ctx, tx, snap); err != nil {
		return model.MatchLiveSnapshot{}, err
	}
	return snap, nil
}

func (s *Store) saveSnapshotTx(ctx context.Context, tx *sql.Tx, snap model.MatchLiveSnapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO match_snapshots (match_id, revision, snapshot_json, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(match_id) DO UPDATE SET
			revision=excluded.revision, snapshot_json=excluded.snapshot_json, updated_at=excluded.updated_at
	`, snap.MatchID, snap.Revision, string(raw), time.Now().Unix())
	return err
}

type queryRunner interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *Store) loadMatchConfig(ctx context.Context, q queryRunner, matchID string) (model.MatchConfig, error) {
	var cfg model.MatchConfig
	var teamAID, teamBID, axiRaw, bxiRaw string
	var tossWin, tossDec, winTeam, potm sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT id, season_id, match_number, stage, group_name, team_a_id, team_b_id,
		       venue, scheduled_at, overs_limit, max_overs_per_bowler, status,
		       toss_winner_id, toss_decision, team_a_xi_json, team_b_xi_json,
		       winner_team_id, result_type, result_summary, potm_player_id, revision, last_seq
		FROM matches WHERE id = ?
	`, matchID).Scan(
		&cfg.MatchID, &cfg.SeasonID, &cfg.MatchNumber, &cfg.Stage, &cfg.GroupName, &teamAID, &teamBID,
		&cfg.Venue, &cfg.ScheduledAt, &cfg.OversLimit, &cfg.MaxOversPerBowler, &cfg.Status,
		&tossWin, &tossDec, &axiRaw, &bxiRaw,
		&winTeam, &cfg.ResultType, &cfg.ResultSummary, &potm, &cfg.Revision, &cfg.LastSeq,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, ErrNotFound
	}
	if err != nil {
		return cfg, err
	}
	cfg.TossWinnerID = tossWin.String
	cfg.TossDecision = tossDec.String
	cfg.WinnerTeamID = winTeam.String
	cfg.PotmPlayerID = potm.String
	_ = json.Unmarshal([]byte(axiRaw), &cfg.TeamAXI)
	_ = json.Unmarshal([]byte(bxiRaw), &cfg.TeamBXI)

	teams := s.teamsMapQ(ctx, q)
	cfg.TeamA = teams[teamAID]
	cfg.TeamB = teams[teamBID]
	cfg.Players = s.playersMapQ(ctx, q)
	return cfg, nil
}

func (s *Store) loadMatchConfigTx(ctx context.Context, tx *sql.Tx, matchID string) (model.MatchConfig, error) {
	return s.loadMatchConfig(ctx, tx, matchID)
}

func (s *Store) loadMatchEvents(ctx context.Context, q queryRunner, matchID string) ([]model.MatchEvent, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, match_id, seq, kind, innings, is_super_over,
		       striker_id, non_striker_id, bowler_id,
		       runs_off_bat, penalty_type, penalty_runs, bye_type, bye_runs,
		       is_wicket, wicket_type, dismissed_player_id, fielder_id, next_batter_id, next_batter_end,
		       custom_note, payload_json, created_at
		FROM match_events
		WHERE match_id = ? AND is_deleted = 0
		ORDER BY seq ASC
	`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.MatchEvent
	for rows.Next() {
		var ev model.MatchEvent
		var isSuper, isWkt int
		var sID, nsID, bwID, disID, fldID, nbID sql.NullString
		if err := rows.Scan(
			&ev.ID, &ev.MatchID, &ev.Seq, &ev.Kind, &ev.Innings, &isSuper,
			&sID, &nsID, &bwID,
			&ev.RunsOffBat, &ev.PenaltyType, &ev.PenaltyRuns, &ev.ByeType, &ev.ByeRuns,
			&isWkt, &ev.WicketType, &disID, &fldID, &nbID, &ev.NextBatterEnd,
			&ev.CustomNote, &ev.PayloadJSON, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		ev.IsSuperOver = isSuper == 1
		ev.IsWicket = isWkt == 1
		ev.StrikerID = sID.String
		ev.NonStrikerID = nsID.String
		ev.BowlerID = bwID.String
		ev.DismissedPlayerID = disID.String
		ev.FielderID = fldID.String
		ev.NextBatterID = nbID.String
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) loadMatchEventsTx(ctx context.Context, tx *sql.Tx, matchID string) ([]model.MatchEvent, error) {
	return s.loadMatchEvents(ctx, tx, matchID)
}

func (s *Store) loadAllSnapshots(ctx context.Context) ([]model.MatchLiveSnapshot, error) {
	rows, err := s.pools.Reader.QueryContext(ctx, `
		SELECT ms.snapshot_json
		FROM matches m
		JOIN match_snapshots ms ON ms.match_id = m.id
		WHERE m.season_id = ?
		ORDER BY CASE m.status WHEN 'LIVE' THEN 0 WHEN 'INNINGS_BREAK' THEN 1 WHEN 'TOSS' THEN 2 WHEN 'UPCOMING' THEN 3 ELSE 4 END, m.scheduled_at ASC
	`, s.seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.MatchLiveSnapshot
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var snap model.MatchLiveSnapshot
		if err := json.Unmarshal([]byte(raw), &snap); err == nil {
			out = append(out, snap)
		}
	}
	return out, rows.Err()
}

func (s *Store) teamsMap(ctx context.Context) map[string]model.TeamSummary {
	return s.teamsMapQ(ctx, s.pools.Reader)
}

func (s *Store) teamsMapQ(ctx context.Context, q queryRunner) map[string]model.TeamSummary {
	out := map[string]model.TeamSummary{}
	rows, err := q.QueryContext(ctx, `SELECT id, name, name_bn, short_name, group_name, primary_hex, logo_url, banner_url FROM teams WHERE season_id = ?`, s.seasonID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t model.TeamSummary
		if err := rows.Scan(&t.ID, &t.Name, &t.NameBn, &t.ShortName, &t.GroupName, &t.PrimaryHex, &t.LogoURL, &t.BannerURL); err == nil {
			out[t.ID] = t
		}
	}
	return out
}

func (s *Store) playersMap(ctx context.Context) map[string]model.PlayerInfo {
	return s.playersMapQ(ctx, s.pools.Reader)
}

func (s *Store) playersMapQ(ctx context.Context, q queryRunner) map[string]model.PlayerInfo {
	out := map[string]model.PlayerInfo{}
	rows, err := q.QueryContext(ctx, `
		SELECT id, team_id, name, name_bn, role, category, address, batting_hand, bowling_style, photo_sm_url, photo_md_url, is_captain, is_wk
		FROM players WHERE season_id = ?
	`, s.seasonID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p model.PlayerInfo
		var capInt, wkInt int
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Name, &p.NameBn, &p.Role, &p.Category, &p.Address, &p.BattingHand, &p.BowlingStyle, &p.PhotoSmURL, &p.PhotoMdURL, &capInt, &wkInt); err == nil {
			p.IsCaptain = capInt == 1
			p.IsWK = wkInt == 1
			out[p.ID] = p
		}
	}
	return out
}

func snapshotToTicker(snap model.MatchLiveSnapshot) model.TickerItem {
	item := model.TickerItem{
		MatchID:     snap.MatchID,
		MatchNumber: snap.MatchNumber,
		Stage:       snap.Stage,
		GroupName:   snap.GroupName,
		Status:      snap.Status,
		Venue:       snap.Venue,
		ScheduledAt: snap.ScheduledAt,
		Revision:    snap.Revision,
		TeamA:       snap.TeamA,
		TeamB:       snap.TeamB,
		StatusLine:  snap.ResultSummary,
		RecentChips: snap.RecentBalls,
	}
	for _, inn := range snap.Innings {
		if inn.IsSuperOver {
			continue
		}
		scoreStr := fmt.Sprintf("%d/%d", inn.Runs, inn.Wickets)
		oversStr := inn.Overs + " ov"
		if inn.BattingTeamID == snap.TeamA.ID {
			item.TeamAScore = scoreStr
			item.TeamAOvers = oversStr
		} else if inn.BattingTeamID == snap.TeamB.ID {
			item.TeamBScore = scoreStr
			item.TeamBOvers = oversStr
		}
	}
	if item.StatusLine == "" {
		if snap.Equation != "" {
			item.StatusLine = snap.Equation
		} else if snap.TossSummary != "" {
			item.StatusLine = snap.TossSummary
		} else {
			item.StatusLine = fmt.Sprintf("Match #%d • %s", snap.MatchNumber, snap.Venue)
		}
	}
	return item
}
