package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/image/draw"

	"rpl-live-score/internal/auth"
	"rpl-live-score/internal/config"
	"rpl-live-score/internal/db"
)

type squadJSON struct {
	Team    string       `json:"team"`
	Season  string       `json:"season"`
	Players []playerJSON `json:"players"`
}

type playerJSON struct {
	No       int    `json:"no"`
	ID       string `json:"id"`
	Category string `json:"category"`
	NameBn   string `json:"nameBn"`
	Role     string `json:"role"`
	Address  string `json:"address"`
	Image    string `json:"image"`
}

type teamMeta struct {
	ID         string
	FolderName string
	SquadFile  string
	LogoFile   string
	ShortName  string
	GroupName  string
	PrimaryHex string
}

var rplTeams = []teamMeta{
	{ID: "noapara-thunders", FolderName: "Noapara_Thunders_Kings_11", SquadFile: "Noapara_Thunders_Squad.json", LogoFile: "noapara_thunders_kings_11.png", ShortName: "NPT", GroupName: "A", PrimaryHex: "#1D4ED8"},
	{ID: "sujon-tigers", FolderName: "Sujon_Tigers", SquadFile: "Sujon_Tigers_Squad.json", LogoFile: "sujon_tigers.png", ShortName: "SJT", GroupName: "A", PrimaryHex: "#EA580C"},
	{ID: "mir-bari-tigers", FolderName: "Mir_Bari_Tigers", SquadFile: "Mir_Bari_Tigers_Squad.json", LogoFile: "mir_bari_tigers.png", ShortName: "MBT", GroupName: "A", PrimaryHex: "#B91C1C"},
	{ID: "borobari-ekadash", FolderName: "Borobari_Ekadash", SquadFile: "Borobari_Ekadash_Squad.json", LogoFile: "borobari_ekadash.png", ShortName: "BBE", GroupName: "A", PrimaryHex: "#047857"},
	{ID: "saharian-friends", FolderName: "Saharian_Friends_XI", SquadFile: "Saharian_Friends_XI_Squad.json", LogoFile: "saharian_friends_eleven.png", ShortName: "SFX", GroupName: "B", PrimaryHex: "#7C3AED"},
	{ID: "khondokar-dynasty", FolderName: "Khondokar_Dynasty", SquadFile: "Khondokar_Dynasty_Squad.json", LogoFile: "khondokar_dynasty.png", ShortName: "KHD", GroupName: "B", PrimaryHex: "#B45309"},
	{ID: "bokshi-strikers", FolderName: "Bokshi_Strikers", SquadFile: "Bokshi_Strikers_Squad.json", LogoFile: "bokshi_strikers.png", ShortName: "BKS", GroupName: "B", PrimaryHex: "#0F766E"},
	{ID: "saudi-probashi", FolderName: "Saudi_Probashi_XI", SquadFile: "Saudi_Probashi_XI_Squad.json", LogoFile: "saudi_probashi_xi.png", ShortName: "SPX", GroupName: "B", PrimaryHex: "#15803D"},
}

var nonAlpha = regexp.MustCompile(`[^a-z0-9]+`)

func main() {
	rootFlag := flag.String("root", "../..", "Path to RPL workspace root containing Teams/ and Projector_Display/")
	flag.Parse()

	cfg := config.Load()
	if cfg.AdminPass == "" {
		log.Fatal("RPL_ADMIN_PASS is required to seed or update the admin account")
	}
	pools, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer pools.Close()

	ctx := context.Background()
	now := time.Now().Unix()

	if err := os.MkdirAll(filepath.Join(cfg.MediaDir, "teams"), 0o755); err != nil {
		log.Fatalf("mkdir media/teams: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.MediaDir, "players"), 0o755); err != nil {
		log.Fatalf("mkdir media/players: %v", err)
	}

	tx, err := pools.BeginImmediate(ctx)
	if err != nil {
		log.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

	// 1. Upsert Active Season
	rulesJSON := `{"defaultOvers":12,"maxOversPerBowler":3,"minBallsForSR":15,"minOversForEcon":2}`
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO seasons (id, name, name_bn, format_type, rules_json, is_active, created_at)
		VALUES (?, ?, ?, 'GROUPS_2', ?, 1, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, rules_json=excluded.rules_json
	`, cfg.SeasonID, "RPL 2026–27", "রামচন্দ্রপুর প্রিমিয়ার লিগ ২০২৬–২৭", rulesJSON, now); err != nil {
		log.Fatalf("upsert season: %v", err)
	}

	// 2. Seed the configured admin and optional scorer accounts.
	adminHash, err := auth.HashPassword(cfg.AdminPass)
	if err != nil {
		log.Fatalf("hash admin pass: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO users (id, username, display_name, role, password_hash, is_active, created_at)
		VALUES ('u_admin', ?, 'RPL Admin', 'ADMIN', ?, 1, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash=excluded.password_hash, is_active=1
	`, cfg.AdminUser, adminHash, now); err != nil {
		log.Fatalf("seed admin user: %v", err)
	}

	scorerPass := os.Getenv("RPL_SCORER_PASS")
	if scorerPass != "" {
		scorerHash, err := auth.HashPassword(scorerPass)
		if err != nil {
			log.Fatalf("hash scorer pass: %v", err)
		}
		if _, err := tx.ExecContext(ctx, `
		INSERT INTO users (id, username, display_name, role, password_hash, is_active, created_at)
		VALUES ('u_scorer1', 'scorer1', 'Ground Scorer 1', 'SCORER', ?, 1, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash=excluded.password_hash, is_active=1
		`, scorerHash, now); err != nil {
			log.Fatalf("seed scorer user: %v", err)
		}
	}

	// 3. Seed 8 Teams & 120 Players
	totalPlayers := 0
	for _, tm := range rplTeams {
		squadPath := filepath.Join(*rootFlag, "Teams", tm.FolderName, tm.SquadFile)
		raw, err := os.ReadFile(squadPath)
		if err != nil {
			log.Fatalf("read squad %s: %v", squadPath, err)
		}
		var sq squadJSON
		if err := json.Unmarshal(raw, &sq); err != nil {
			log.Fatalf("parse squad %s: %v", squadPath, err)
		}

		engName, bnName := splitTeamName(sq.Team)

		logoSrc := filepath.Join(*rootFlag, "Projector_Display", "assets", "teams", tm.LogoFile)
		logoDst := filepath.Join(cfg.MediaDir, "teams", tm.ID+".png")
		logoURL := ""
		if err := resizeImagePNG(logoSrc, logoDst, 256, 256); err == nil {
			logoURL = "/media/teams/" + tm.ID + ".png"
		} else {
			log.Printf("warning: team logo %s skipped: %v", logoSrc, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO teams (id, season_id, name, name_bn, short_name, group_name, primary_hex, logo_url, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name=excluded.name, name_bn=excluded.name_bn, short_name=excluded.short_name,
				group_name=excluded.group_name, primary_hex=excluded.primary_hex, logo_url=excluded.logo_url
		`, tm.ID, cfg.SeasonID, engName, bnName, tm.ShortName, tm.GroupName, tm.PrimaryHex, logoURL, now); err != nil {
			log.Fatalf("upsert team %s: %v", tm.ID, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO season_standings (season_id, team_id, group_name, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(season_id, team_id) DO NOTHING
		`, cfg.SeasonID, tm.ID, tm.GroupName, now); err != nil {
			log.Fatalf("init standing %s: %v", tm.ID, err)
		}

		for _, pl := range sq.Players {
			playerID := fmt.Sprintf("p_%s_%02d", strings.ReplaceAll(tm.ID, "-", "_"), pl.No)
			engPlayer := deriveEnglishName(pl.Image, pl.NameBn)
			role := mapRole(pl.Role)
			isCap := 0
			if strings.Contains(pl.NameBn, "(C)") {
				isCap = 1
			}
			isWK := 0
			if role == "WK_BATTER" {
				isWK = 1
			}

			srcImg := filepath.Join(*rootFlag, "Teams", tm.FolderName, filepath.FromSlash(pl.Image))
			smURL := ""
			mdURL := ""
			smDst := filepath.Join(cfg.MediaDir, "players", playerID+"_128.png")
			mdDst := filepath.Join(cfg.MediaDir, "players", playerID+"_256.png")
			if err := resizeImagePNG(srcImg, smDst, 128, 128); err == nil {
				smURL = "/media/players/" + playerID + "_128.png"
			}
			if err := resizeImagePNG(srcImg, mdDst, 256, 256); err == nil {
				mdURL = "/media/players/" + playerID + "_256.png"
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO players (id, team_id, season_id, name, name_bn, role, category, address, photo_sm_url, photo_md_url, is_captain, is_wk, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					team_id=excluded.team_id, name=excluded.name, name_bn=excluded.name_bn,
					role=excluded.role, category=excluded.category, address=excluded.address,
					photo_sm_url=excluded.photo_sm_url, photo_md_url=excluded.photo_md_url,
					is_captain=excluded.is_captain, is_wk=excluded.is_wk
			`, playerID, tm.ID, cfg.SeasonID, engPlayer, pl.NameBn, role, pl.Category, pl.Address, smURL, mdURL, isCap, isWK, now); err != nil {
				log.Fatalf("upsert player %s: %v", playerID, err)
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO season_player_stats (season_id, player_id, team_id, updated_at)
				VALUES (?, ?, ?, ?)
				ON CONFLICT(season_id, player_id) DO NOTHING
			`, cfg.SeasonID, playerID, tm.ID, now); err != nil {
				log.Fatalf("init player stats %s: %v", playerID, err)
			}
			totalPlayers++
		}
	}

	if err := tx.Commit(); err != nil {
		log.Fatalf("commit seed: %v", err)
	}

	fmt.Printf("Seed complete: season=%s, teams=%d, players=%d\n", cfg.SeasonID, len(rplTeams), totalPlayers)
}

func splitTeamName(raw string) (string, string) {
	if idx := strings.Index(raw, "("); idx > 0 && strings.HasSuffix(raw, ")") {
		bn := strings.TrimSpace(raw[:idx])
		eng := strings.TrimSuffix(strings.TrimSpace(raw[idx+1:]), ")")
		return eng, bn
	}
	return strings.TrimSpace(raw), ""
}

func deriveEnglishName(imagePath, fallback string) string {
	base := filepath.Base(imagePath)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	// Format: 01_Icon_Fazle_Rabbi | 02_A_Plus_Riyad | 04_B_Sha_Jalal_VC | 13_K_Rihan_C | 04_B_Saiful_Bowler
	parts := strings.Split(base, "_")
	start := 0
	if len(parts) >= 2 {
		if len(parts[0]) == 2 && parts[0][0] >= '0' && parts[0][0] <= '9' && parts[0][1] >= '0' && parts[0][1] <= '9' {
			start = 1
		}
		if start+1 < len(parts) && strings.EqualFold(parts[start], "A") && strings.EqualFold(parts[start+1], "Plus") {
			start += 2
		} else if start < len(parts) && (strings.EqualFold(parts[start], "Icon") || len(parts[start]) == 1) {
			start++
		}
	}
	end := len(parts)
	for end > start {
		tok := strings.ToUpper(parts[end-1])
		if tok == "C" || tok == "VC" || tok == "WK" || tok == "BOWLER" {
			end--
			continue
		}
		break
	}
	if start < end {
		name := strings.Join(parts[start:end], " ")
		switch name {
		case "Al Amin":
			return "Al-Amin"
		case "Sha Jalal":
			return "Shah Jalal"
		case "Rihan":
			if strings.Contains(fallback, "স্বপন") {
				return "Rihan Swapon"
			}
		}
		return name
	}
	clean := nonAlpha.ReplaceAllString(strings.ToLower(base), " ")
	clean = strings.TrimSpace(clean)
	if clean != "" {
		return clean
	}
	return fallback
}

func mapRole(roleBn string) string {
	switch strings.TrimSpace(roleBn) {
	case "ব্যাটসম্যান":
		return "BATTER"
	case "বোলার":
		return "BOWLER"
	case "অলরাউন্ডার":
		return "ALL_ROUNDER"
	case "উইকেটরক্ষক", "উইকেট কিপার":
		return "WK_BATTER"
	default:
		return "ALL_ROUNDER"
	}
}

func resizeImagePNG(srcPath, dstPath string, width, height int) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	srcImg, _, err := image.Decode(f)
	if err != nil {
		return err
	}

	dstImg := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dstImg, dstImg.Bounds(), srcImg, srcImg.Bounds(), draw.Over, nil)

	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()

	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(out, dstImg)
}
