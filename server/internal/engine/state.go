package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"rpl-live-score/internal/model"
)

var ErrInvalidCricketAction = errors.New("invalid cricket action")

type ErrCricket struct {
	Msg string
}

func (e ErrCricket) Error() string { return e.Msg }
func (e ErrCricket) Unwrap() error { return ErrInvalidCricketAction }

func invalidf(format string, args ...any) error {
	return ErrCricket{Msg: fmt.Sprintf(format, args...)}
}

func FormatOvers(balls int) string {
	if balls < 0 {
		balls = 0
	}
	return fmt.Sprintf("%d.%d", balls/6, balls%6)
}

func formatRate(runs, balls int) string {
	if balls <= 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", float64(runs)*6.0/float64(balls))
}

func formatSR(runs, balls int) string {
	if balls <= 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", float64(runs)*100.0/float64(balls))
}

type batterAcc struct {
	playerID string
	status   string // NOT_OUT | OUT | RETIRED_HURT
	howOut   string
	runs     int
	balls    int
	fours    int
	sixes    int
	order    int
	hit50    bool
	hit100   bool
}

type bowlerAcc struct {
	playerID string
	balls    int
	maidens  int
	runs     int
	wickets  int
	noBalls  int
	wides    int
	order    int
}

type inningsAcc struct {
	number         int
	isSuperOver    bool
	battingTeamID  string
	bowlingTeamID  string
	allocatedOvers int
	target         int
	runs           int
	wickets        int
	balls          int
	extras         model.ExtrasBreakdown
	completed      bool
	allOut         bool

	strikerID                 string
	nonStrikerID              string
	bowlerID                  string
	lastCompletedOverBowlerID string
	isFreeHit                 bool
	openersSet                bool

	// Current over tracking
	curOverBalls      int
	curOverBowlerRuns int
	curOverTotalRuns  int
	curOverChips      []model.BallChip
	curOverWickets    int
	curOverBowlerID   string

	// Partnership tracking
	partRuns  int
	partBalls int

	batOrder    []string
	batters     map[string]*batterAcc
	bowlOrder   []string
	bowlers     map[string]*bowlerAcc
	fow         []model.FallOfWicket
	oversGrid   []model.OverSummary
	recentBalls []model.BallChip
	lastWicket  *model.LastWicket
}

// ComputeMatchState deterministically derives the full MatchLiveSnapshot from MatchConfig + active MatchEvents.
// Pure function: zero I/O, zero clocks, zero mutation of inputs.
func ComputeMatchState(cfg model.MatchConfig, events []model.MatchEvent) (model.MatchLiveSnapshot, error) {
	snap := model.MatchLiveSnapshot{
		MatchID:           cfg.MatchID,
		SeasonID:          cfg.SeasonID,
		MatchNumber:       cfg.MatchNumber,
		Revision:          cfg.Revision,
		LastSeq:           cfg.LastSeq,
		Status:            cfg.Status,
		Stage:             cfg.Stage,
		GroupName:         cfg.GroupName,
		Venue:             cfg.Venue,
		ScheduledAt:       cfg.ScheduledAt,
		OversLimit:        cfg.OversLimit,
		MaxOversPerBowler: cfg.MaxOversPerBowler,
		TeamA:             cfg.TeamA,
		TeamB:             cfg.TeamB,
		TeamAXI:           nonNilStrings(cfg.TeamAXI),
		TeamBXI:           nonNilStrings(cfg.TeamBXI),
		ResultType:        cfg.ResultType,
		ResultSummary:     cfg.ResultSummary,
		WinnerTeamID:      cfg.WinnerTeamID,
		PotmPlayerID:      cfg.PotmPlayerID,
		CurrentInnings:    1,
		CRR:               "0.00",
		Batters:           []model.LiveBatter{},
		RecentBalls:       []model.BallChip{},
		Innings:           []model.InningsCard{},
		RecentCommentary:  []model.CommentaryEntry{},
		OversGrid:         []model.OverSummary{},
		FlashEvent:        model.FlashEvent{Type: "NONE"},
	}

	if cfg.TossWinnerID != "" && cfg.TossDecision != "" {
		tossTeam := teamByID(cfg, cfg.TossWinnerID)
		dec := "bat"
		if strings.EqualFold(cfg.TossDecision, "BOWL") {
			dec = "bowl"
		}
		snap.TossSummary = fmt.Sprintf("%s won the toss and elected to %s", tossTeam.Name, dec)
	}

	firstBatID, firstBowlID := resolveInningsTeams(cfg, 1)
	snap.BattingTeam = teamByID(cfg, firstBatID)
	snap.BowlingTeam = teamByID(cfg, firstBowlID)

	if len(events) == 0 {
		if cfg.Status == "LIVE" || cfg.Status == "TOSS" {
			snap.NeedsOpeners = true
			snap.NeedsBowler = true
		}
		return snap, nil
	}
	// Promote UPCOMING/TOSS to LIVE as soon as scoring events exist so innings breaks work cleanly.
	if snap.Status == "UPCOMING" || snap.Status == "TOSS" {
		snap.Status = "LIVE"
	}

	inningsMap := map[int]*inningsAcc{}
	var inningsOrder []int
	var allCommentary []model.CommentaryEntry
	var lastFlash model.FlashEvent
	currentInningsNum := 1
	var lastSeq int64

	getOrCreateInnings := func(num int, isSuperOver bool) *inningsAcc {
		if inn, ok := inningsMap[num]; ok {
			return inn
		}
		batID, bowlID := resolveInningsTeams(cfg, num)
		allocOvers := cfg.OversLimit
		if isSuperOver {
			allocOvers = 1
		}
		inn := &inningsAcc{
			number:         num,
			isSuperOver:    isSuperOver,
			battingTeamID:  batID,
			bowlingTeamID:  bowlID,
			allocatedOvers: allocOvers,
			batters:        map[string]*batterAcc{},
			bowlers:        map[string]*bowlerAcc{},
		}
		if num == 2 {
			if inn1, ok := inningsMap[1]; ok {
				inn.target = inn1.runs + 1
			}
		} else if num >= 4 && num%2 == 0 {
			if prev, ok := inningsMap[num-1]; ok {
				inn.target = prev.runs + 1
			}
		}
		inningsMap[num] = inn
		inningsOrder = append(inningsOrder, num)
		return inn
	}

	getBatter := func(inn *inningsAcc, playerID string) *batterAcc {
		if b, ok := inn.batters[playerID]; ok {
			return b
		}
		b := &batterAcc{
			playerID: playerID,
			status:   "NOT_OUT",
			howOut:   "not out",
			order:    len(inn.batOrder) + 1,
		}
		inn.batters[playerID] = b
		inn.batOrder = append(inn.batOrder, playerID)
		return b
	}

	getBowler := func(inn *inningsAcc, playerID string) *bowlerAcc {
		if bw, ok := inn.bowlers[playerID]; ok {
			return bw
		}
		bw := &bowlerAcc{
			playerID: playerID,
			order:    len(inn.bowlOrder) + 1,
		}
		inn.bowlers[playerID] = bw
		inn.bowlOrder = append(inn.bowlOrder, playerID)
		return bw
	}

	maxWicketsForInnings := func(inn *inningsAcc) int {
		if inn.isSuperOver {
			return 2
		}
		xi := xiForTeam(cfg, inn.battingTeamID)
		if len(xi) >= 2 {
			return len(xi) - 1
		}
		return 10
	}

	for _, ev := range events {
		lastSeq = ev.Seq
		innNum := ev.Innings
		if innNum <= 0 {
			innNum = currentInningsNum
		}
		currentInningsNum = innNum
		inn := getOrCreateInnings(innNum, ev.IsSuperOver || innNum >= 3)

		switch ev.Kind {
		case "openers_set":
			if ev.StrikerID == "" || ev.NonStrikerID == "" || ev.StrikerID == ev.NonStrikerID {
				return snap, invalidf("openers_set requires two distinct batters")
			}
			inn.strikerID = ev.StrikerID
			inn.nonStrikerID = ev.NonStrikerID
			getBatter(inn, ev.StrikerID)
			getBatter(inn, ev.NonStrikerID)
			if ev.BowlerID != "" {
				inn.bowlerID = ev.BowlerID
				inn.curOverBowlerID = ev.BowlerID
				getBowler(inn, ev.BowlerID)
			}
			inn.openersSet = true

		case "strike_swap":
			inn.strikerID, inn.nonStrikerID = inn.nonStrikerID, inn.strikerID

		case "bowler_change":
			if ev.BowlerID == "" {
				return snap, invalidf("bowler_change requires bowlerId")
			}
			if inn.curOverBalls == 0 && inn.lastCompletedOverBowlerID != "" && ev.BowlerID == inn.lastCompletedOverBowlerID {
				return snap, invalidf("%s cannot bowl consecutive overs — please select a new bowler", playerName(cfg, ev.BowlerID))
			}
			bw := getBowler(inn, ev.BowlerID)
			if !inn.isSuperOver && cfg.MaxOversPerBowler > 0 && bw.balls >= cfg.MaxOversPerBowler*6 {
				return snap, invalidf("%s has reached the max overs limit (%d)", playerName(cfg, ev.BowlerID), cfg.MaxOversPerBowler)
			}
			inn.bowlerID = ev.BowlerID
			inn.curOverBowlerID = ev.BowlerID

		case "retired_hurt":
			targetID := ev.DismissedPlayerID
			if targetID == "" {
				targetID = ev.StrikerID
			}
			if ev.NextBatterID == "" || ev.NextBatterID == targetID {
				return snap, invalidf("retired_hurt requires a distinct nextBatterId")
			}
			b := getBatter(inn, targetID)
			if b.status == "OUT" {
				return snap, invalidf("batter %s is already out", targetID)
			}
			b.status = "RETIRED_HURT"
			b.howOut = "retired hurt"
			nb := getBatter(inn, ev.NextBatterID)
			if nb.status == "OUT" {
				return snap, invalidf("next batter %s is already out", ev.NextBatterID)
			}
			nb.status = "NOT_OUT"
			nb.howOut = "not out"
			if targetID == inn.strikerID {
				inn.strikerID = ev.NextBatterID
			} else if targetID == inn.nonStrikerID {
				inn.nonStrikerID = ev.NextBatterID
			}
			inn.partRuns = 0
			inn.partBalls = 0
			allCommentary = append(allCommentary, model.CommentaryEntry{
				Seq: ev.Seq, Innings: inn.number, OverLabel: FormatOvers(inn.balls),
				Text: fmt.Sprintf("%s retired hurt; %s comes to the crease.", playerName(cfg, targetID), playerName(cfg, ev.NextBatterID)),
				Kind: "admin",
			})

		case "batter_return":
			retID := ev.NextBatterID
			if retID == "" {
				retID = ev.StrikerID
			}
			b := getBatter(inn, retID)
			if b.status != "RETIRED_HURT" {
				return snap, invalidf("batter %s is not retired hurt", retID)
			}
			b.status = "NOT_OUT"
			b.howOut = "not out"
			// Prefer a vacant/non-active end before overwriting an active batter.
			strBusy := inn.strikerID != "" && inn.batters[inn.strikerID] != nil && inn.batters[inn.strikerID].status == "NOT_OUT"
			nsBusy := inn.nonStrikerID != "" && inn.batters[inn.nonStrikerID] != nil && inn.batters[inn.nonStrikerID].status == "NOT_OUT"
			if !strBusy {
				inn.strikerID = retID
			} else if !nsBusy {
				inn.nonStrikerID = retID
			} else if ev.NextBatterEnd == "non_striker" {
				inn.nonStrikerID = retID
			} else {
				inn.strikerID = retID
			}
			allCommentary = append(allCommentary, model.CommentaryEntry{
				Seq: ev.Seq, Innings: inn.number, OverLabel: FormatOvers(inn.balls),
				Text: fmt.Sprintf("%s returns to the crease.", playerName(cfg, retID)),
				Kind: "admin",
			})

		case "penalty_runs":
			pts := ev.PenaltyRuns
			if pts <= 0 {
				pts = 5
			}
			inn.runs += pts
			inn.curOverTotalRuns += pts
			inn.extras.Penalty += pts
			inn.extras.Total += pts
			allCommentary = append(allCommentary, model.CommentaryEntry{
				Seq: ev.Seq, Innings: inn.number, OverLabel: FormatOvers(inn.balls),
				Text: fmt.Sprintf("%d penalty runs awarded to %s.", pts, teamByID(cfg, inn.battingTeamID).Name),
				Kind: "admin",
			})

		case "target_revised":
			var p struct {
				AllocatedOvers int `json:"allocatedOvers"`
				Target         int `json:"target"`
			}
			if ev.PayloadJSON != "" {
				_ = json.Unmarshal([]byte(ev.PayloadJSON), &p)
			}
			if p.AllocatedOvers > 0 {
				inn.allocatedOvers = p.AllocatedOvers
			}
			if p.Target > 0 {
				inn.target = p.Target
			}
			allCommentary = append(allCommentary, model.CommentaryEntry{
				Seq: ev.Seq, Innings: inn.number, OverLabel: FormatOvers(inn.balls),
				Text: fmt.Sprintf("Target revised: %d runs in %d overs.", inn.target, inn.allocatedOvers),
				Kind: "admin",
			})

		case "innings_end":
			inn.completed = true

		case "super_over_start":
			nextNum := inn.number + 1
			if nextNum < 3 {
				nextNum = 3
			}
			currentInningsNum = nextNum
			_ = getOrCreateInnings(nextNum, true)

		case "ball":
			if inn.completed {
				return snap, invalidf("innings %d is already completed", inn.number)
			}
			strikerID := ev.StrikerID
			if strikerID == "" {
				strikerID = inn.strikerID
			}
			nonStrikerID := ev.NonStrikerID
			if nonStrikerID == "" {
				nonStrikerID = inn.nonStrikerID
			}
			bowlerID := ev.BowlerID
			if bowlerID == "" {
				bowlerID = inn.bowlerID
			}
			if strikerID == "" || nonStrikerID == "" || bowlerID == "" {
				return snap, invalidf("ball event requires striker, nonStriker, and bowler")
			}
			if strikerID == nonStrikerID {
				return snap, invalidf("striker and non-striker must be distinct batters")
			}
			if ev.RunsOffBat < 0 || ev.PenaltyRuns < 0 || ev.ByeRuns < 0 {
				return snap, invalidf("runs cannot be negative")
			}
			if inn.curOverBalls == 0 && inn.lastCompletedOverBowlerID != "" && bowlerID == inn.lastCompletedOverBowlerID {
				return snap, invalidf("%s cannot bowl consecutive overs — please select a new bowler", playerName(cfg, bowlerID))
			}

			bw := getBowler(inn, bowlerID)
			if inn.curOverBalls == 0 && !inn.isSuperOver && cfg.MaxOversPerBowler > 0 && bw.balls >= cfg.MaxOversPerBowler*6 {
				return snap, invalidf("%s has reached the max overs limit (%d)", playerName(cfg, bowlerID), cfg.MaxOversPerBowler)
			}

			inn.strikerID = strikerID
			inn.nonStrikerID = nonStrikerID
			inn.bowlerID = bowlerID
			inn.curOverBowlerID = bowlerID
			inn.openersSet = true

			strBat := getBatter(inn, strikerID)
			getBatter(inn, nonStrikerID)

			isLegal := ev.PenaltyType == "none" || ev.PenaltyType == ""
			isBallFaced := ev.PenaltyType != "wd"

			// Validate Free Hit wickets
			if ev.IsWicket && inn.isFreeHit {
				switch ev.WicketType {
				case "run_out", "hit_twice", "obstructing":
					// allowed on Free Hit
				default:
					return snap, invalidf("dismissal %q is not allowed on a Free Hit", ev.WicketType)
				}
			}

			totalBallRuns := ev.RunsOffBat + ev.PenaltyRuns + ev.ByeRuns
			bowlerRuns := ev.RunsOffBat + ev.PenaltyRuns

			inn.runs += totalBallRuns
			bw.runs += bowlerRuns
			inn.curOverBowlerRuns += bowlerRuns
			inn.curOverTotalRuns += totalBallRuns
			inn.partRuns += totalBallRuns

			if ev.RunsOffBat > 0 {
				strBat.runs += ev.RunsOffBat
				if ev.RunsOffBat == 4 {
					strBat.fours++
				} else if ev.RunsOffBat == 6 {
					strBat.sixes++
				}
			}

			if isBallFaced {
				strBat.balls++
				inn.partBalls++
			}

			// Extras accounting
			switch ev.PenaltyType {
			case "wd":
				inn.extras.Wides += ev.PenaltyRuns
				inn.extras.Total += ev.PenaltyRuns
				bw.wides++
			case "nb":
				inn.extras.NoBalls += ev.PenaltyRuns
				inn.extras.Total += ev.PenaltyRuns
				bw.noBalls++
			}
			switch ev.ByeType {
			case "bye":
				inn.extras.Byes += ev.ByeRuns
				inn.extras.Total += ev.ByeRuns
			case "lb":
				inn.extras.LegByes += ev.ByeRuns
				inn.extras.Total += ev.ByeRuns
			}

			// Legal ball & over label before incrementing
			overLabel := fmt.Sprintf("%d.%d", inn.balls/6, (inn.balls%6)+1)
			if !isLegal {
				overLabel = fmt.Sprintf("%d.%d", inn.balls/6, inn.balls%6)
			}

			if isLegal {
				inn.balls++
				bw.balls++
				inn.curOverBalls++
			}

			// Wicket handling
			if ev.IsWicket {
				inn.wickets++
				inn.curOverWickets++
				dismissedID := ev.DismissedPlayerID
				if dismissedID == "" {
					dismissedID = strikerID
				}
				dBat := getBatter(inn, dismissedID)
				dBat.status = "OUT"
				dBat.howOut = formatHowOut(cfg, ev.WicketType, bowlerID, ev.FielderID)

				if isBowlerWicket(ev.WicketType) {
					bw.wickets++
				}

				fallOver := FormatOvers(inn.balls)
				dName := playerName(cfg, dismissedID)
				dInfo := cfg.Players[dismissedID]
				inn.fow = append(inn.fow, model.FallOfWicket{
					WicketNum: inn.wickets,
					Score:     inn.runs,
					PlayerID:  dismissedID,
					Name:      dName,
					NameBn:    dInfo.NameBn,
					Over:      fallOver,
				})
				inn.lastWicket = &model.LastWicket{
					PlayerID:    dismissedID,
					Name:        dName,
					NameBn:      dInfo.NameBn,
					Runs:        dBat.runs,
					Balls:       dBat.balls,
					HowOut:      dBat.howOut,
					ScoreAtFall: fmt.Sprintf("%d/%d", inn.runs, inn.wickets),
					Over:        fallOver,
				}
				inn.partRuns = 0
				inn.partBalls = 0
			}

			// Build BallChip & Commentary
			chipText, chipKind := buildBallChip(ev)
			chip := model.BallChip{
				Seq:       ev.Seq,
				OverLabel: overLabel,
				Chip:      chipText,
				Kind:      chipKind,
			}
			inn.recentBalls = append(inn.recentBalls, chip)
			if len(inn.recentBalls) > 12 {
				inn.recentBalls = inn.recentBalls[len(inn.recentBalls)-12:]
			}
			inn.curOverChips = append(inn.curOverChips, chip)

			var badges []string
			if inn.isFreeHit {
				badges = append(badges, "FREE HIT")
			}
			if ev.IsWicket {
				badges = append(badges, "WICKET")
			}
			if ev.RunsOffBat == 4 {
				badges = append(badges, "FOUR")
			} else if ev.RunsOffBat == 6 {
				badges = append(badges, "SIX")
			}
			if strBat.runs >= 50 && !strBat.hit50 && strBat.runs < 100 {
				strBat.hit50 = true
				badges = append(badges, "50")
			}
			if strBat.runs >= 100 && !strBat.hit100 {
				strBat.hit100 = true
				badges = append(badges, "100")
			}

			allCommentary = append(allCommentary, model.CommentaryEntry{
				Seq:        ev.Seq,
				Innings:    inn.number,
				OverLabel:  overLabel,
				Text:       buildCommentary(cfg, overLabel, strikerID, bowlerID, ev),
				CustomNote: ev.CustomNote,
				Badges:     badges,
				Kind:       chipKind,
			})

			lastFlash = buildFlash(ev.Seq, ev, strBat)

			// Free Hit state machine
			if ev.PenaltyType == "nb" {
				inn.isFreeHit = true
			} else if isLegal {
				inn.isFreeHit = false
			}

			// Strike rotation: running runs
			runningRuns := ev.RunsOffBat + ev.ByeRuns
			if ev.PenaltyType == "wd" {
				if ev.PenaltyRuns > 1 {
					runningRuns = ev.PenaltyRuns - 1
				} else {
					runningRuns = 0
				}
			}
			if runningRuns%2 == 1 {
				inn.strikerID, inn.nonStrikerID = inn.nonStrikerID, inn.strikerID
			}

			// Wicket replacement (post-2022 ICC Law 18.11 for caught)
			if ev.IsWicket && ev.NextBatterID != "" {
				getBatter(inn, ev.NextBatterID)
				if ev.WicketType == "run_out" {
					if ev.NextBatterEnd == "non_striker" {
						inn.nonStrikerID = ev.NextBatterID
					} else {
						inn.strikerID = ev.NextBatterID
					}
				} else {
					// Caught / Bowled / LBW / Stumped / Hit Wicket:
					// Incoming batter takes striker's end (end-of-over swap runs below if 6th legal ball).
					inn.strikerID = ev.NextBatterID
				}
			}

			// End of over check
			if isLegal && inn.curOverBalls == 6 {
				// Maiden check: 6 legal balls and 0 runs charged to bowler
				if inn.curOverBowlerRuns == 0 && len(inn.curOverChips) == 6 {
					bw.maidens++
				}
				inn.oversGrid = append(inn.oversGrid, model.OverSummary{
					Innings:     inn.number,
					OverNumber:  inn.balls / 6,
					BowlerID:    bowlerID,
					BowlerName:  playerName(cfg, bowlerID),
					RunsInOver:  inn.curOverTotalRuns,
					Wickets:     inn.curOverWickets,
					IsCompleted: true,
					Balls:       append([]model.BallChip(nil), inn.curOverChips...),
				})
				inn.lastCompletedOverBowlerID = bowlerID
				inn.curOverBalls = 0
				inn.curOverBowlerRuns = 0
				inn.curOverTotalRuns = 0
				inn.curOverWickets = 0
				inn.curOverChips = nil
				// End-of-over strike swap
				inn.strikerID, inn.nonStrikerID = inn.nonStrikerID, inn.strikerID
			}

			// Innings completion check
			maxWkts := maxWicketsForInnings(inn)
			maxBalls := inn.allocatedOvers * 6
			if inn.wickets >= maxWkts {
				inn.allOut = true
				inn.completed = true
			} else if inn.balls >= maxBalls {
				inn.completed = true
			}
			if inn.target > 0 && inn.runs >= inn.target {
				inn.completed = true
			}
		}
	}

	// Build final snapshot from active innings
	snap.LastSeq = lastSeq
	snap.CurrentInnings = currentInningsNum
	activeInn := inningsMap[currentInningsNum]

	// Append incomplete current over to oversGrid
	for _, num := range inningsOrder {
		inn := inningsMap[num]
		snap.OversGrid = append(snap.OversGrid, inn.oversGrid...)
		if len(inn.curOverChips) > 0 {
			snap.OversGrid = append(snap.OversGrid, model.OverSummary{
				Innings:     inn.number,
				OverNumber:  (inn.balls / 6) + 1,
				BowlerID:    inn.curOverBowlerID,
				BowlerName:  playerName(cfg, inn.curOverBowlerID),
				RunsInOver:  inn.curOverTotalRuns,
				Wickets:     inn.curOverWickets,
				IsCompleted: false,
				Balls:       append([]model.BallChip(nil), inn.curOverChips...),
			})
		}
		snap.Innings = append(snap.Innings, buildInningsCard(cfg, inn))
	}

	if activeInn != nil {
		snap.BattingTeam = teamByID(cfg, activeInn.battingTeamID)
		snap.BowlingTeam = teamByID(cfg, activeInn.bowlingTeamID)
		snap.Score = model.ScoreSummary{
			Runs:    activeInn.runs,
			Wickets: activeInn.wickets,
			Overs:   FormatOvers(activeInn.balls),
			Balls:   activeInn.balls,
		}
		snap.CRR = formatRate(activeInn.runs, activeInn.balls)
		snap.IsFreeHit = activeInn.isFreeHit
		snap.LastCompletedOverBowlerID = activeInn.lastCompletedOverBowlerID
		if len(activeInn.recentBalls) > 0 {
			snap.RecentBalls = append([]model.BallChip(nil), activeInn.recentBalls...)
		}
		snap.LastWicket = activeInn.lastWicket
		snap.NeedsOpeners = !activeInn.openersSet
		snap.NeedsBowler = !activeInn.completed && (activeInn.bowlerID == "" || (activeInn.curOverBalls == 0 && activeInn.balls > 0 && activeInn.lastCompletedOverBowlerID == activeInn.bowlerID))

		if activeInn.partBalls > 0 || activeInn.partRuns > 0 {
			snap.Partnership = &model.Partnership{Runs: activeInn.partRuns, Balls: activeInn.partBalls}
		}

		for _, bid := range []string{activeInn.strikerID, activeInn.nonStrikerID} {
			if bid == "" {
				continue
			}
			if b, ok := activeInn.batters[bid]; ok && b.status == "NOT_OUT" {
				pInfo := cfg.Players[bid]
				snap.Batters = append(snap.Batters, model.LiveBatter{
					PlayerID: bid,
					Name:     playerName(cfg, bid),
					NameBn:   pInfo.NameBn,
					PhotoURL: pInfo.PhotoSmURL,
					Runs:     b.runs,
					Balls:    b.balls,
					Fours:    b.fours,
					Sixes:    b.sixes,
					SR:       formatSR(b.runs, b.balls),
					OnStrike: bid == activeInn.strikerID,
				})
			}
		}

		if activeInn.bowlerID != "" {
			if bw, ok := activeInn.bowlers[activeInn.bowlerID]; ok {
				pInfo := cfg.Players[activeInn.bowlerID]
				snap.Bowler = &model.LiveBowler{
					PlayerID: activeInn.bowlerID,
					Name:     playerName(cfg, activeInn.bowlerID),
					NameBn:   pInfo.NameBn,
					PhotoURL: pInfo.PhotoSmURL,
					Overs:    FormatOvers(bw.balls),
					Maidens:  bw.maidens,
					Runs:     bw.runs,
					Wickets:  bw.wickets,
					Econ:     formatRate(bw.runs, bw.balls),
				}
			}
		}

		for _, b := range activeInn.batters {
			if b.status == "RETIRED_HURT" {
				snap.RetiredHurtIDs = append(snap.RetiredHurtIDs, b.playerID)
			}
		}

		if activeInn.target > 0 {
			snap.Target = activeInn.target
			runsNeeded := activeInn.target - activeInn.runs
			ballsLeft := (activeInn.allocatedOvers * 6) - activeInn.balls
			if runsNeeded > 0 && ballsLeft > 0 && !activeInn.completed {
				snap.RRR = formatRate(runsNeeded, ballsLeft)
				snap.Equation = fmt.Sprintf("Need %d runs in %d balls", runsNeeded, ballsLeft)
			}
		}

		// Ensure status transitions back from INNINGS_BREAK to LIVE as soon as the next innings is active and incomplete.
		if !activeInn.completed && snap.Status == "INNINGS_BREAK" {
			snap.Status = "LIVE"
		}

		// Derive automatic match result when Innings 2 or an even Super Over completes
		if activeInn.number >= 2 && activeInn.number%2 == 0 && activeInn.completed && activeInn.target > 0 {
			suffix := ""
			if activeInn.isSuperOver {
				suffix = " (Super Over)"
			}
			if activeInn.runs >= activeInn.target {
				wktsLeft := maxWicketsForInnings(activeInn) - activeInn.wickets
				snap.WinnerTeamID = activeInn.battingTeamID
				snap.ResultType = "WIN"
				snap.ResultSummary = fmt.Sprintf("%s won by %d wickets%s", snap.BattingTeam.Name, wktsLeft, suffix)
				snap.Status = "COMPLETED"
			} else if activeInn.runs == activeInn.target-1 {
				snap.ResultType = "TIE"
				if activeInn.isSuperOver {
					snap.ResultSummary = "Super Over Tied"
				} else {
					snap.ResultSummary = "Match Tied"
				}
			} else {
				margin := (activeInn.target - 1) - activeInn.runs
				snap.WinnerTeamID = activeInn.bowlingTeamID
				snap.ResultType = "WIN"
				snap.ResultSummary = fmt.Sprintf("%s won by %d runs%s", snap.BowlingTeam.Name, margin, suffix)
				snap.Status = "COMPLETED"
			}
		} else if activeInn.number == 1 && activeInn.completed && snap.Status == "LIVE" {
			snap.Status = "INNINGS_BREAK"
		}
	}

	snap.FlashEvent = lastFlash
	if len(allCommentary) > 0 {
		// Newest first for UI feed (up to 15 recent)
		start := len(allCommentary) - 15
		if start < 0 {
			start = 0
		}
		for i := len(allCommentary) - 1; i >= start; i-- {
			snap.RecentCommentary = append(snap.RecentCommentary, allCommentary[i])
		}
	}

	return snap, nil
}

func resolveInningsTeams(cfg model.MatchConfig, inningsNum int) (string, string) {
	firstBat := cfg.TeamA.ID
	firstBowl := cfg.TeamB.ID
	if cfg.TossWinnerID != "" && cfg.TossDecision != "" {
		tossWin := cfg.TossWinnerID
		tossLose := cfg.TeamB.ID
		if tossWin == cfg.TeamB.ID {
			tossLose = cfg.TeamA.ID
		}
		if strings.EqualFold(cfg.TossDecision, "BAT") {
			firstBat = tossWin
			firstBowl = tossLose
		} else {
			firstBat = tossLose
			firstBowl = tossWin
		}
	}
	if inningsNum%2 == 1 {
		return firstBat, firstBowl
	}
	return firstBowl, firstBat
}

func teamByID(cfg model.MatchConfig, id string) model.TeamSummary {
	if id == cfg.TeamA.ID {
		return cfg.TeamA
	}
	if id == cfg.TeamB.ID {
		return cfg.TeamB
	}
	return model.TeamSummary{ID: id, Name: id}
}

func xiForTeam(cfg model.MatchConfig, teamID string) []string {
	if teamID == cfg.TeamA.ID {
		return cfg.TeamAXI
	}
	if teamID == cfg.TeamB.ID {
		return cfg.TeamBXI
	}
	return nil
}

func playerName(cfg model.MatchConfig, playerID string) string {
	if p, ok := cfg.Players[playerID]; ok {
		if p.Name != "" {
			return p.Name
		}
		if p.NameBn != "" {
			return p.NameBn
		}
	}
	return playerID
}

func isBowlerWicket(wType string) bool {
	switch wType {
	case "bowled", "caught", "lbw", "stumped", "hit_wicket":
		return true
	default:
		return false
	}
}

func nonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	return append([]string(nil), in...)
}

func formatHowOut(cfg model.MatchConfig, wType, bowlerID, fielderID string) string {
	bName := playerName(cfg, bowlerID)
	fName := playerName(cfg, fielderID)
	switch wType {
	case "bowled":
		return "b " + bName
	case "caught":
		if fielderID == bowlerID {
			return "c & b " + bName
		}
		return fmt.Sprintf("c %s b %s", fName, bName)
	case "lbw":
		return "lbw b " + bName
	case "stumped":
		return fmt.Sprintf("st %s b %s", fName, bName)
	case "hit_wicket":
		return "hit wicket b " + bName
	case "run_out":
		if fielderID != "" {
			return fmt.Sprintf("run out (%s)", fName)
		}
		return "run out"
	case "retired_out":
		return "retired out"
	default:
		return wType
	}
}

func buildBallChip(ev model.MatchEvent) (string, string) {
	if ev.IsWicket {
		if ev.PenaltyType == "wd" {
			return "W+wd", "wicket"
		}
		if ev.PenaltyType == "nb" {
			return "W+nb", "wicket"
		}
		return "W", "wicket"
	}
	if ev.PenaltyType == "wd" {
		if ev.PenaltyRuns > 1 {
			return fmt.Sprintf("%dwd", ev.PenaltyRuns), "extra"
		}
		return "wd", "extra"
	}
	if ev.PenaltyType == "nb" {
		if ev.RunsOffBat > 0 {
			return fmt.Sprintf("%d+nb", ev.RunsOffBat), "extra"
		}
		if ev.ByeRuns > 0 {
			return fmt.Sprintf("%db+nb", ev.ByeRuns), "extra"
		}
		return "nb", "extra"
	}
	if ev.ByeType == "bye" {
		return fmt.Sprintf("%db", ev.ByeRuns), "extra"
	}
	if ev.ByeType == "lb" {
		return fmt.Sprintf("%dlb", ev.ByeRuns), "extra"
	}
	switch ev.RunsOffBat {
	case 0:
		return "0", "dot"
	case 4:
		return "4", "four"
	case 6:
		return "6", "six"
	default:
		return fmt.Sprintf("%d", ev.RunsOffBat), "run"
	}
}

func buildCommentary(cfg model.MatchConfig, overLabel, strikerID, bowlerID string, ev model.MatchEvent) string {
	bLabel := playerName(cfg, bowlerID)
	sLabel := playerName(cfg, strikerID)

	outcome := "no run"
	if ev.IsWicket {
		outcome = fmt.Sprintf("OUT! (%s)", ev.WicketType)
		extraTotal := ev.RunsOffBat + ev.PenaltyRuns + ev.ByeRuns
		if ev.PenaltyType == "wd" {
			outcome = fmt.Sprintf("Wide (+%d), OUT! (%s)", ev.PenaltyRuns, ev.WicketType)
		} else if ev.PenaltyType == "nb" {
			outcome = fmt.Sprintf("No ball (+%d), OUT! (%s)", extraTotal, ev.WicketType)
		} else if extraTotal > 0 {
			outcome = fmt.Sprintf("%d run(s), OUT! (%s)", extraTotal, ev.WicketType)
		}
	} else if ev.PenaltyType == "wd" {
		unit := "runs"
		if ev.PenaltyRuns == 1 {
			unit = "run"
		}
		outcome = fmt.Sprintf("Wide (%d %s)", ev.PenaltyRuns, unit)
	} else if ev.PenaltyType == "nb" {
		if ev.RunsOffBat == 6 {
			outcome = "No ball, SIX!"
		} else if ev.RunsOffBat == 4 {
			outcome = "No ball, FOUR!"
		} else if ev.RunsOffBat > 0 {
			outcome = fmt.Sprintf("No ball, %d runs", ev.RunsOffBat)
		} else if ev.ByeRuns > 0 {
			outcome = fmt.Sprintf("No ball, %d %s", ev.ByeRuns, ev.ByeType)
		} else {
			outcome = "No ball!"
		}
	} else if ev.ByeType != "none" && ev.ByeRuns > 0 {
		outcome = fmt.Sprintf("%d %s", ev.ByeRuns, ev.ByeType)
	} else {
		switch ev.RunsOffBat {
		case 0:
			outcome = "dot ball"
		case 1:
			outcome = "1 run"
		case 4:
			outcome = "FOUR!"
		case 6:
			outcome = "SIX!"
		default:
			outcome = fmt.Sprintf("%d runs", ev.RunsOffBat)
		}
	}
	return fmt.Sprintf("%s — %s to %s, %s", overLabel, bLabel, sLabel, outcome)
}

func buildFlash(seq int64, ev model.MatchEvent, strBat *batterAcc) model.FlashEvent {
	if ev.IsWicket {
		return model.FlashEvent{Seq: seq, Type: "WICKET", Label: "WICKET!"}
	}
	if strBat != nil && strBat.runs >= 100 && strBat.runs-ev.RunsOffBat < 100 {
		return model.FlashEvent{Seq: seq, Type: "HUNDRED", Label: "100!"}
	}
	if strBat != nil && strBat.runs >= 50 && strBat.runs-ev.RunsOffBat < 50 {
		return model.FlashEvent{Seq: seq, Type: "FIFTY", Label: "50!"}
	}
	if ev.RunsOffBat == 6 {
		return model.FlashEvent{Seq: seq, Type: "SIX", Label: "SIX!"}
	}
	if ev.RunsOffBat == 4 {
		return model.FlashEvent{Seq: seq, Type: "FOUR", Label: "FOUR!"}
	}
	return model.FlashEvent{Seq: seq, Type: "NONE"}
}

func buildInningsCard(cfg model.MatchConfig, inn *inningsAcc) model.InningsCard {
	card := model.InningsCard{
		InningsNumber:  inn.number,
		IsSuperOver:    inn.isSuperOver,
		BattingTeamID:  inn.battingTeamID,
		BowlingTeamID:  inn.bowlingTeamID,
		BattingTeam:    teamByID(cfg, inn.battingTeamID),
		BowlingTeam:    teamByID(cfg, inn.bowlingTeamID),
		Runs:           inn.runs,
		Wickets:        inn.wickets,
		Balls:          inn.balls,
		Overs:          FormatOvers(inn.balls),
		AllocatedOvers: inn.allocatedOvers,
		IsCompleted:    inn.completed,
		IsAllOut:       inn.allOut,
		Target:         inn.target,
		Extras:         inn.extras,
		Batters:        []model.BattingRow{},
		DidNotBat:      []model.DidNotBatPlayer{},
		Bowlers:        []model.BowlingRow{},
		FallOfWickets:  append([]model.FallOfWicket{}, inn.fow...),
	}

	batted := map[string]bool{}
	for _, pid := range inn.batOrder {
		b := inn.batters[pid]
		batted[pid] = true
		pInfo := cfg.Players[pid]
		card.Batters = append(card.Batters, model.BattingRow{
			PlayerID: pid,
			Name:     playerName(cfg, pid),
			NameBn:   pInfo.NameBn,
			PhotoURL: pInfo.PhotoSmURL,
			Status:   b.status,
			HowOut:   b.howOut,
			Runs:     b.runs,
			Balls:    b.balls,
			Fours:    b.fours,
			Sixes:    b.sixes,
			SR:       formatSR(b.runs, b.balls),
		})
	}

	for _, pid := range xiForTeam(cfg, inn.battingTeamID) {
		if !batted[pid] {
			pInfo := cfg.Players[pid]
			card.DidNotBat = append(card.DidNotBat, model.DidNotBatPlayer{
				PlayerID: pid,
				Name:     playerName(cfg, pid),
				NameBn:   pInfo.NameBn,
			})
		}
	}

	for _, pid := range inn.bowlOrder {
		bw := inn.bowlers[pid]
		pInfo := cfg.Players[pid]
		card.Bowlers = append(card.Bowlers, model.BowlingRow{
			PlayerID: pid,
			Name:     playerName(cfg, pid),
			NameBn:   pInfo.NameBn,
			PhotoURL: pInfo.PhotoSmURL,
			Overs:    FormatOvers(bw.balls),
			Balls:    bw.balls,
			Maidens:  bw.maidens,
			Runs:     bw.runs,
			Wickets:  bw.wickets,
			NoBalls:  bw.noBalls,
			Wides:    bw.wides,
			Econ:     formatRate(bw.runs, bw.balls),
		})
	}
	return card
}
