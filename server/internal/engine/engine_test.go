package engine

import (
	"errors"
	"math"
	"testing"

	"rpl-live-score/internal/model"
)

func baseTestConfig() model.MatchConfig {
	teamA := model.TeamSummary{ID: "team-a", Name: "Bokshi Strikers", ShortName: "BKS", GroupName: "A"}
	teamB := model.TeamSummary{ID: "team-b", Name: "Noapara Thunders", ShortName: "NPT", GroupName: "A"}
	players := map[string]model.PlayerInfo{}
	var xiA, xiB []string
	for i := 1; i <= 11; i++ {
		aid := "a" + string(rune('0'+i))
		if i >= 10 {
			aid = "a1" + string(rune('0'+(i-10)))
		}
		bid := "b" + string(rune('0'+i))
		if i >= 10 {
			bid = "b1" + string(rune('0'+(i-10)))
		}
		players[aid] = model.PlayerInfo{ID: aid, TeamID: "team-a", Name: "A_" + aid}
		players[bid] = model.PlayerInfo{ID: bid, TeamID: "team-b", Name: "B_" + bid}
		xiA = append(xiA, aid)
		xiB = append(xiB, bid)
	}
	return model.MatchConfig{
		MatchID:           "m1",
		SeasonID:          "rpl-2026-27",
		MatchNumber:       1,
		Stage:             "GROUP",
		GroupName:         "A",
		OversLimit:        12,
		MaxOversPerBowler: 3,
		Status:            "LIVE",
		TossWinnerID:      "team-a",
		TossDecision:      "BAT",
		TeamA:             teamA,
		TeamB:             teamB,
		TeamAXI:           xiA,
		TeamBXI:           xiB,
		Players:           players,
	}
}

func ball(seq int64, inn int, s, ns, bw string, runs int) model.MatchEvent {
	return model.MatchEvent{
		ID:           "ev-" + string(rune('a'+seq)),
		MatchID:      "m1",
		Seq:          seq,
		Kind:         "ball",
		Innings:      inn,
		StrikerID:    s,
		NonStrikerID: ns,
		BowlerID:     bw,
		RunsOffBat:   runs,
		PenaltyType:  "none",
		ByeType:      "none",
	}
}

// 1. Standard over progression + odd-run strike rotation + end-of-over swap.
func TestOverProgressionAndStrikeRotation(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 1), // a1->1, swap -> a2 on strike
		ball(3, 1, "", "", "", 0), // a2->0
		ball(4, 1, "", "", "", 4), // a2->4
		ball(5, 1, "", "", "", 3), // a2->7, swap -> a1 on strike
		ball(6, 1, "", "", "", 2), // a1->3
		ball(7, 1, "", "", "", 0), // a1->3, end of over swaps -> a2 on strike
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Runs != 10 || snap.Score.Overs != "1.0" {
		t.Fatalf("got %d (%s), want 10 (1.0)", snap.Score.Runs, snap.Score.Overs)
	}
	if snap.LastCompletedOverBowlerID != "b1" {
		t.Fatalf("want lastCompletedOverBowlerId=b1, got %s", snap.LastCompletedOverBowlerID)
	}
	if snap.Batters[0].PlayerID != "a2" || !snap.Batters[0].OnStrike {
		t.Fatalf("expected a2 on strike after end-of-over swap, got %+v", snap.Batters)
	}
}

// 2. No-Ball + 2 Byes (batter +1 ball faced, bowler +1 run only, team +3 runs, Free Hit active).
func TestNoBallPlusByes(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "b1", Seq: 2, Kind: "ball", Innings: 1, PenaltyType: "nb", PenaltyRuns: 1, ByeType: "bye", ByeRuns: 2},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Runs != 3 || snap.Score.Balls != 0 {
		t.Fatalf("got %d runs / %d balls, want 3 runs / 0 balls", snap.Score.Runs, snap.Score.Balls)
	}
	if !snap.IsFreeHit {
		t.Fatalf("expected Free Hit active after no-ball")
	}
	if snap.Bowler.Runs != 1 {
		t.Fatalf("bowler charged %d, want 1 (byes excluded)", snap.Bowler.Runs)
	}
	if snap.Innings[0].Batters[0].Balls != 1 {
		t.Fatalf("batter balls faced = %d, want 1", snap.Innings[0].Batters[0].Balls)
	}
}

// 3. No-Ball -> Wide -> Legal Ball (Free Hit persists across Wide, clears after Legal Ball).
func TestFreeHitPersistsAcrossWide(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "e2", Seq: 2, Kind: "ball", Innings: 1, PenaltyType: "nb", PenaltyRuns: 1, ByeType: "none"},
		{ID: "e3", Seq: 3, Kind: "ball", Innings: 1, PenaltyType: "wd", PenaltyRuns: 1, ByeType: "none"},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !snap.IsFreeHit {
		t.Fatalf("expected Free Hit to persist across Wide")
	}
	events = append(events, ball(4, 1, "", "", "", 1))
	snap, err = ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.IsFreeHit {
		t.Fatalf("expected Free Hit to clear after legal ball")
	}
}

// 4. Wide + Stumped (0 balls faced, +1 wide to bowler, wicket credited to bowler).
func TestWidePlusStumped(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{
			ID: "e2", Seq: 2, Kind: "ball", Innings: 1,
			PenaltyType: "wd", PenaltyRuns: 1, ByeType: "none",
			IsWicket: true, WicketType: "stumped", DismissedPlayerID: "a1", FielderID: "b2", NextBatterID: "a3",
		},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Runs != 1 || snap.Score.Wickets != 1 || snap.Score.Balls != 0 {
		t.Fatalf("got %d/%d (%d balls), want 1/1 (0 balls)", snap.Score.Runs, snap.Score.Wickets, snap.Score.Balls)
	}
	if snap.Bowler.Wickets != 1 || snap.Bowler.Runs != 1 {
		t.Fatalf("expected bowler 1 wicket, 1 run; got %+v", snap.Bowler)
	}
	if snap.Innings[0].Batters[0].Balls != 0 {
		t.Fatalf("expected 0 balls faced on wide, got %d", snap.Innings[0].Batters[0].Balls)
	}
}

// 5. Caught post-2022 rule (new batter takes strike on 2.3, non-striker takes strike on 2.6).
func TestCaughtPost2022Strike(t *testing.T) {
	cfg := baseTestConfig()
	// Mid-over catch (ball 1) -> a3 takes strike
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "e2", Seq: 2, Kind: "ball", Innings: 1, PenaltyType: "none", ByeType: "none", IsWicket: true, WicketType: "caught", DismissedPlayerID: "a1", FielderID: "b3", NextBatterID: "a3"},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Batters[0].PlayerID != "a3" || !snap.Batters[0].OnStrike {
		t.Fatalf("expected a3 on strike after mid-over catch, got %+v", snap.Batters)
	}

	// 6th legal ball catch -> end of over swaps -> a2 on strike
	events = append(events,
		ball(3, 1, "", "", "", 0),
		ball(4, 1, "", "", "", 0),
		ball(5, 1, "", "", "", 0),
		ball(6, 1, "", "", "", 0),
		model.MatchEvent{ID: "e7", Seq: 7, Kind: "ball", Innings: 1, PenaltyType: "none", ByeType: "none", IsWicket: true, WicketType: "caught", DismissedPlayerID: "a3", FielderID: "b4", NextBatterID: "a4"},
	)
	snap, err = ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Batters[0].PlayerID != "a2" || !snap.Batters[0].OnStrike {
		t.Fatalf("expected a2 on strike after 6th-ball catch end-of-over swap, got %+v", snap.Batters)
	}
}

// 6. Free Hit rejects caught/bowled but accepts run_out.
func TestFreeHitWicketValidation(t *testing.T) {
	cfg := baseTestConfig()
	base := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "e2", Seq: 2, Kind: "ball", Innings: 1, PenaltyType: "nb", PenaltyRuns: 1, ByeType: "none"},
	}
	bad := append(append([]model.MatchEvent(nil), base...), model.MatchEvent{
		ID: "e3", Seq: 3, Kind: "ball", Innings: 1, PenaltyType: "none", ByeType: "none",
		IsWicket: true, WicketType: "caught", DismissedPlayerID: "a1", FielderID: "b2", NextBatterID: "a3",
	})
	if _, err := ComputeMatchState(cfg, bad); !errors.Is(err, ErrInvalidCricketAction) {
		t.Fatalf("expected ErrInvalidCricketAction for caught on Free Hit, got %v", err)
	}

	good := append(append([]model.MatchEvent(nil), base...), model.MatchEvent{
		ID: "e3", Seq: 3, Kind: "ball", Innings: 1, RunsOffBat: 1, PenaltyType: "none", ByeType: "none",
		IsWicket: true, WicketType: "run_out", DismissedPlayerID: "a2", FielderID: "b2", NextBatterID: "a3", NextBatterEnd: "non_striker",
	})
	snap, err := ComputeMatchState(cfg, good)
	if err != nil {
		t.Fatalf("expected run_out on Free Hit to succeed, got %v", err)
	}
	if snap.Score.Wickets != 1 {
		t.Fatalf("expected 1 wicket, got %d", snap.Score.Wickets)
	}
}

// 7. Maiden Over with 2 leg-byes (still counts as a maiden!).
func TestMaidenOverWithLegByes(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "e2", Seq: 2, Kind: "ball", Innings: 1, PenaltyType: "none", ByeType: "lb", ByeRuns: 2},
		ball(3, 1, "", "", "", 0),
		ball(4, 1, "", "", "", 0),
		ball(5, 1, "", "", "", 0),
		ball(6, 1, "", "", "", 0),
		ball(7, 1, "", "", "", 0),
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Innings[0].Bowlers[0].Maidens != 1 {
		t.Fatalf("expected 1 maiden despite 2 leg-byes, got %d", snap.Innings[0].Bowlers[0].Maidens)
	}
}

// 8. Mid-over bowler injury (bowler_change after ball 2, second bowler finishes 4 balls).
func TestMidOverBowlerChange(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 1),
		ball(3, 1, "", "", "", 0),
		{ID: "e4", Seq: 4, Kind: "bowler_change", Innings: 1, BowlerID: "b2"},
		ball(5, 1, "", "", "", 0),
		ball(6, 1, "", "", "", 0),
		ball(7, 1, "", "", "", 0),
		ball(8, 1, "", "", "", 0),
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Overs != "1.0" {
		t.Fatalf("expected 1.0 over, got %s", snap.Score.Overs)
	}
	if snap.Innings[0].Bowlers[0].Overs != "0.2" || snap.Innings[0].Bowlers[1].Overs != "0.4" {
		t.Fatalf("expected 0.2 and 0.4 overs, got %+v", snap.Innings[0].Bowlers)
	}
	if snap.LastCompletedOverBowlerID != "b2" {
		t.Fatalf("expected b2 blocked next over, got %s", snap.LastCompletedOverBowlerID)
	}
}

// 9. Retired Hurt followed by batter_return later in the same innings.
func TestRetiredHurtAndReturn(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 4),
		{ID: "e3", Seq: 3, Kind: "retired_hurt", Innings: 1, DismissedPlayerID: "a1", NextBatterID: "a3"},
		{ID: "e4", Seq: 4, Kind: "ball", Innings: 1, PenaltyType: "none", ByeType: "none", IsWicket: true, WicketType: "bowled", DismissedPlayerID: "a3", NextBatterID: "a1"},
	}
	// Or explicit batter_return:
	events[3] = model.MatchEvent{ID: "e4", Seq: 4, Kind: "batter_return", Innings: 1, NextBatterID: "a1", NextBatterEnd: "striker"}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Wickets != 0 {
		t.Fatalf("retired hurt should not count as wicket, got %d", snap.Score.Wickets)
	}
	if snap.Batters[0].PlayerID != "a1" || snap.Batters[0].Runs != 4 {
		t.Fatalf("expected a1 back with 4 runs, got %+v", snap.Batters[0])
	}
}

// 10. Undo across an over boundary and after a strike_swap event.
func TestUndoAcrossOverBoundary(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 0),
		ball(3, 1, "", "", "", 0),
		ball(4, 1, "", "", "", 0),
		ball(5, 1, "", "", "", 0),
		ball(6, 1, "", "", "", 0),
		{ID: "sw", Seq: 7, Kind: "strike_swap", Innings: 1},
		ball(8, 1, "", "", "", 6), // 6th ball completes over
	}
	snapFull, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snapFull.Score.Overs != "1.0" || snapFull.Score.Runs != 6 {
		t.Fatalf("got %d (%s)", snapFull.Score.Runs, snapFull.Score.Overs)
	}
	// Undo last ball (remove events[7])
	snapUndo, err := ComputeMatchState(cfg, events[:7])
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snapUndo.Score.Overs != "0.5" || snapUndo.Score.Runs != 0 || snapUndo.LastCompletedOverBowlerID != "" {
		t.Fatalf("undo failed: %+v", snapUndo.Score)
	}
}

// 11. Edit Ball changing 4 to 6 two overs earlier without corrupting strike or overs.
func TestEditPastBall(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 4),
		ball(3, 1, "", "", "", 1),
	}
	events[1].RunsOffBat = 6 // Edit 4 -> 6
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Score.Runs != 7 || snap.Innings[0].Batters[0].Sixes != 1 || snap.Innings[0].Batters[0].Fours != 0 {
		t.Fatalf("edit ball mismatch: runs=%d, batter=%+v", snap.Score.Runs, snap.Innings[0].Batters[0])
	}
}

// 12. All-Out NRR (team bowled out in 8.2/12 overs uses full 72 balls in NRR denominator).
func TestAllOutNRR(t *testing.T) {
	cfg := baseTestConfig()
	m := model.MatchLiveSnapshot{
		MatchID:      "m1",
		Stage:        "GROUP",
		Status:       "COMPLETED",
		TeamA:        cfg.TeamA,
		TeamB:        cfg.TeamB,
		WinnerTeamID: "team-b",
		Innings: []model.InningsCard{
			{InningsNumber: 1, BattingTeamID: "team-a", BowlingTeamID: "team-b", Runs: 72, Balls: 50, AllocatedOvers: 12, IsAllOut: true},
			{InningsNumber: 2, BattingTeamID: "team-b", BowlingTeamID: "team-a", Runs: 73, Balls: 48, AllocatedOvers: 12, IsAllOut: false},
		},
	}
	standings := ComputeStandings("rpl-2026-27", []model.TeamSummary{cfg.TeamA, cfg.TeamB}, []model.MatchLiveSnapshot{m})
	// Team B: For = 73 / (48/6) = 9.125; Against = 72 / (72/6) = 6.000 => NRR = +3.125
	if standings[0].TeamID != "team-b" || math.Abs(standings[0].NRR-3.125) > 0.001 {
		t.Fatalf("expected team-b NRR +3.125, got %+v", standings[0])
	}
}

// 13. Super Over tiebreaker excluded from NRR and Orange/Purple Cap leaderboards.
func TestSuperOverExclusion(t *testing.T) {
	cfg := baseTestConfig()
	m := model.MatchLiveSnapshot{
		MatchID:      "m1",
		Stage:        "GROUP",
		Status:       "COMPLETED",
		TeamA:        cfg.TeamA,
		TeamB:        cfg.TeamB,
		WinnerTeamID: "team-a",
		Innings: []model.InningsCard{
			{
				InningsNumber: 1, BattingTeamID: "team-a", BowlingTeamID: "team-b", Runs: 100, Balls: 72, AllocatedOvers: 12,
				Batters: []model.BattingRow{{PlayerID: "a1", Runs: 50, Balls: 30}},
				Bowlers: []model.BowlingRow{{PlayerID: "b1", Balls: 18, Runs: 20, Wickets: 2}},
			},
			{
				InningsNumber: 2, BattingTeamID: "team-b", BowlingTeamID: "team-a", Runs: 100, Balls: 72, AllocatedOvers: 12,
			},
			{
				InningsNumber: 3, IsSuperOver: true, BattingTeamID: "team-a", BowlingTeamID: "team-b", Runs: 18, Balls: 6, AllocatedOvers: 1,
				Batters: []model.BattingRow{{PlayerID: "a1", Runs: 18, Balls: 6}},
				Bowlers: []model.BowlingRow{{PlayerID: "b1", Balls: 6, Runs: 18, Wickets: 1}},
			},
		},
	}
	standings := ComputeStandings("rpl-2026-27", []model.TeamSummary{cfg.TeamA, cfg.TeamB}, []model.MatchLiveSnapshot{m})
	if standings[0].RunsFor != 100 {
		t.Fatalf("Super Over runs leaked into NRR: got %d, want 100", standings[0].RunsFor)
	}
	teamsMap := map[string]model.TeamSummary{"team-a": cfg.TeamA, "team-b": cfg.TeamB}
	lb := ComputeLeaderboards(teamsMap, cfg.Players, []model.MatchLiveSnapshot{m}, 10, 1)
	if lb.MostRuns[0].Runs != 50 {
		t.Fatalf("Super Over runs leaked into Orange Cap: got %d, want 50", lb.MostRuns[0].Runs)
	}
	if lb.MostWickets[0].Wickets != 2 {
		t.Fatalf("Super Over wickets leaked into Purple Cap: got %d, want 2", lb.MostWickets[0].Wickets)
	}
}

// 14. Auto-promote UPCOMING -> LIVE and accurate over totals with penalty_runs & W+nb.
func TestUpcomingPromotionAndOverTotalRuns(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Status = "UPCOMING"
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		{ID: "p1", Seq: 2, Kind: "penalty_runs", Innings: 1, PenaltyRuns: 5},
		{ID: "w1", Seq: 3, Kind: "ball", Innings: 1, PenaltyType: "nb", PenaltyRuns: 1, RunsOffBat: 2, IsWicket: true, WicketType: "run_out", DismissedPlayerID: "a2", NextBatterID: "a3", NextBatterEnd: "non_striker"},
		{ID: "e1", Seq: 4, Kind: "innings_end", Innings: 1},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Status != "INNINGS_BREAK" {
		t.Fatalf("expected UPCOMING -> INNINGS_BREAK, got %s", snap.Status)
	}
	if len(snap.OversGrid) != 1 || snap.OversGrid[0].RunsInOver != 8 {
		t.Fatalf("expected over runs=8 (5 penalty + 1 nb + 2 bat), got %+v", snap.OversGrid)
	}
}

// 15. Milestone flash takes precedence over boundary, and ComputePlayerStats works outside Top 10.
func TestMilestoneFlashAndPlayerStats(t *testing.T) {
	cfg := baseTestConfig()
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
	}
	for i := 0; i < 6; i++ {
		events = append(events, ball(int64(2+i), 1, "", "", "", 6)) // a1: 36 off 6
	}
	events = append(events,
		model.MatchEvent{ID: "bc1", Seq: 8, Kind: "bowler_change", Innings: 1, BowlerID: "b2"},
		model.MatchEvent{ID: "sw1", Seq: 9, Kind: "strike_swap", Innings: 1},
		ball(10, 1, "", "", "", 6), // 42
		ball(11, 1, "", "", "", 6), // 48
		ball(12, 1, "", "", "", 4), // 48 -> 52 via FOUR
	)
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.FlashEvent.Type != "FIFTY" {
		t.Fatalf("expected FIFTY flash on boundary reaching 52, got %+v", snap.FlashEvent)
	}
	teamsMap := map[string]model.TeamSummary{"team-a": cfg.TeamA, "team-b": cfg.TeamB}
	stat := ComputePlayerStats(teamsMap, cfg.Players, []model.MatchLiveSnapshot{snap}, "a2")
	if stat == nil || stat.Matches != 1 || stat.Runs != 0 {
		t.Fatalf("expected non-nil zero-run stat for a2, got %+v", stat)
	}
}

// 16. Tie detection and Super Over automatic completion.
func TestTieAndSuperOverAutoResult(t *testing.T) {
	cfg := baseTestConfig()
	cfg.OversLimit = 1
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 6),
		{ID: "ie1", Seq: 3, Kind: "innings_end", Innings: 1},
		{ID: "o2", Seq: 4, Kind: "openers_set", Innings: 2, StrikerID: "b1", NonStrikerID: "b2", BowlerID: "a1"},
		ball(5, 2, "", "", "", 6),
		{ID: "ie2", Seq: 6, Kind: "innings_end", Innings: 2},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.ResultType != "TIE" || snap.ResultSummary != "Match Tied" {
		t.Fatalf("expected Match Tied, got %s / %s", snap.ResultType, snap.ResultSummary)
	}
	events = append(events,
		model.MatchEvent{ID: "so", Seq: 7, Kind: "super_over_start", Innings: 2, IsSuperOver: true},
		model.MatchEvent{ID: "o3", Seq: 8, Kind: "openers_set", Innings: 3, IsSuperOver: true, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		model.MatchEvent{ID: "s1", Seq: 9, Kind: "ball", Innings: 3, IsSuperOver: true, RunsOffBat: 4, PenaltyType: "none", ByeType: "none"},
		model.MatchEvent{ID: "ie3", Seq: 10, Kind: "innings_end", Innings: 3, IsSuperOver: true},
		model.MatchEvent{ID: "o4", Seq: 11, Kind: "openers_set", Innings: 4, IsSuperOver: true, StrikerID: "b1", NonStrikerID: "b2", BowlerID: "a1"},
		model.MatchEvent{ID: "s2", Seq: 12, Kind: "ball", Innings: 4, IsSuperOver: true, RunsOffBat: 6, PenaltyType: "none", ByeType: "none"},
	)
	snapSO, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected super over err: %v", err)
	}
	if snapSO.Status != "COMPLETED" || snapSO.WinnerTeamID != "team-b" {
		t.Fatalf("expected COMPLETED with team-b winning Super Over, got %s / %s (%s)", snapSO.Status, snapSO.WinnerTeamID, snapSO.ResultSummary)
	}
}

// 17. Starting Innings 2 after INNINGS_BREAK must transition status back to LIVE.
func TestSecondInningsResumesLiveFromBreak(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Status = "INNINGS_BREAK"
	events := []model.MatchEvent{
		{ID: "o1", Seq: 1, Kind: "openers_set", Innings: 1, StrikerID: "a1", NonStrikerID: "a2", BowlerID: "b1"},
		ball(2, 1, "", "", "", 6),
		{ID: "ie1", Seq: 3, Kind: "innings_end", Innings: 1},
		{ID: "o2", Seq: 4, Kind: "openers_set", Innings: 2, StrikerID: "b1", NonStrikerID: "b2", BowlerID: "a1"},
	}
	snap, err := ComputeMatchState(cfg, events)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if snap.Status != "LIVE" {
		t.Fatalf("expected status=LIVE after 2nd innings openers_set, got %s", snap.Status)
	}
	if snap.CurrentInnings != 2 || snap.Target != 7 {
		t.Fatalf("expected innings=2, target=7, got innings=%d target=%d", snap.CurrentInnings, snap.Target)
	}
	if snap.NeedsOpeners {
		t.Fatalf("expected needsOpeners=false after 2nd innings openers_set")
	}
}
