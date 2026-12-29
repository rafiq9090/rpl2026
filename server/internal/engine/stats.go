package engine

import (
	"fmt"
	"sort"

	"rpl-live-score/internal/model"
)

type playerAgg struct {
	player       model.PlayerInfo
	team         model.TeamSummary
	matches      map[string]bool
	batInnings   int
	runs         int
	balls        int
	fours        int
	sixes        int
	highest      int
	bowlInnings  int
	ballsBowled  int
	runsConceded int
	wickets      int
	bestWkts     int
	bestRuns     int
}

// ComputeLeaderboards aggregates season batting & bowling leaderboards, excluding Super Overs.
func ComputeLeaderboards(
	teams map[string]model.TeamSummary,
	players map[string]model.PlayerInfo,
	matches []model.MatchLiveSnapshot,
	minBallsSR int,
	minOversEcon int,
) model.Leaderboards {
	aggs := map[string]*playerAgg{}
	getAgg := func(pid string) *playerAgg {
		if a, ok := aggs[pid]; ok {
			return a
		}
		p := players[pid]
		a := &playerAgg{
			player:   p,
			team:     teams[p.TeamID],
			matches:  map[string]bool{},
			bestRuns: 999,
		}
		aggs[pid] = a
		return a
	}

	for _, m := range matches {
		if m.Status != "LIVE" && m.Status != "INNINGS_BREAK" && m.Status != "COMPLETED" {
			continue
		}
		for _, inn := range m.Innings {
			if inn.IsSuperOver {
				continue
			}
			for _, b := range inn.Batters {
				a := getAgg(b.PlayerID)
				a.matches[m.MatchID] = true
				a.batInnings++
				a.runs += b.Runs
				a.balls += b.Balls
				a.fours += b.Fours
				a.sixes += b.Sixes
				if b.Runs > a.highest {
					a.highest = b.Runs
				}
			}
			for _, bw := range inn.Bowlers {
				a := getAgg(bw.PlayerID)
				a.matches[m.MatchID] = true
				a.bowlInnings++
				a.ballsBowled += bw.Balls
				a.runsConceded += bw.Runs
				a.wickets += bw.Wickets
				if bw.Wickets > a.bestWkts || (bw.Wickets == a.bestWkts && bw.Runs < a.bestRuns) {
					a.bestWkts = bw.Wickets
					a.bestRuns = bw.Runs
				}
			}
		}
	}

	all := make([]model.LeaderboardEntry, 0, len(aggs))
	for pid, a := range aggs {
		bestBowl := "-"
		if a.bowlInnings > 0 {
			bestBowl = fmt.Sprintf("%d/%d", a.bestWkts, a.bestRuns)
		}
		all = append(all, model.LeaderboardEntry{
			PlayerID: pid,
			Name:     a.player.Name,
			NameBn:   a.player.NameBn,
			PhotoURL: a.player.PhotoSmURL,
			Team:     a.team,
			Matches:  len(a.matches),
			Innings:  a.batInnings,
			Runs:     a.runs,
			Balls:    a.balls,
			Fours:    a.fours,
			Sixes:    a.sixes,
			Highest:  a.highest,
			SR:       formatSR(a.runs, a.balls),
			Wickets:  a.wickets,
			Overs:    FormatOvers(a.ballsBowled),
			Econ:     formatRate(a.runsConceded, a.ballsBowled),
			BestBowl: bestBowl,
		})
	}

	lb := model.Leaderboards{
		MostRuns:       []model.LeaderboardEntry{},
		MostWickets:    []model.LeaderboardEntry{},
		BestStrikeRate: []model.LeaderboardEntry{},
		BestEconomy:    []model.LeaderboardEntry{},
		MostSixes:      []model.LeaderboardEntry{},
		MostFours:      []model.LeaderboardEntry{},
		HighestScore:   []model.LeaderboardEntry{},
	}

	// Most Runs
	runsList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Runs > 0 })
	sort.Slice(runsList, func(i, j int) bool {
		if runsList[i].Runs != runsList[j].Runs {
			return runsList[i].Runs > runsList[j].Runs
		}
		return runsList[i].Balls < runsList[j].Balls
	})
	lb.MostRuns = limitTop(runsList, 10)

	// Most Wickets
	wktsList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Wickets > 0 })
	sort.Slice(wktsList, func(i, j int) bool {
		if wktsList[i].Wickets != wktsList[j].Wickets {
			return wktsList[i].Wickets > wktsList[j].Wickets
		}
		return aggs[wktsList[i].PlayerID].runsConceded < aggs[wktsList[j].PlayerID].runsConceded
	})
	lb.MostWickets = limitTop(wktsList, 10)

	// Best Strike Rate
	srList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Balls >= minBallsSR })
	sort.Slice(srList, func(i, j int) bool {
		si := float64(srList[i].Runs) / float64(srList[i].Balls)
		sj := float64(srList[j].Runs) / float64(srList[j].Balls)
		return si > sj
	})
	lb.BestStrikeRate = limitTop(srList, 10)

	// Best Economy
	econList := filterCopy(all, func(e model.LeaderboardEntry) bool { return aggs[e.PlayerID].ballsBowled >= minOversEcon*6 })
	sort.Slice(econList, func(i, j int) bool {
		ai := aggs[econList[i].PlayerID]
		aj := aggs[econList[j].PlayerID]
		ei := float64(ai.runsConceded) / float64(ai.ballsBowled)
		ej := float64(aj.runsConceded) / float64(aj.ballsBowled)
		return ei < ej
	})
	lb.BestEconomy = limitTop(econList, 10)

	// Most Sixes
	sixList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Sixes > 0 })
	sort.Slice(sixList, func(i, j int) bool { return sixList[i].Sixes > sixList[j].Sixes })
	lb.MostSixes = limitTop(sixList, 10)

	// Most Fours
	fourList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Fours > 0 })
	sort.Slice(fourList, func(i, j int) bool { return fourList[i].Fours > fourList[j].Fours })
	lb.MostFours = limitTop(fourList, 10)

	// Highest Score
	hsList := filterCopy(all, func(e model.LeaderboardEntry) bool { return e.Highest > 0 })
	sort.Slice(hsList, func(i, j int) bool { return hsList[i].Highest > hsList[j].Highest })
	lb.HighestScore = limitTop(hsList, 10)

	return lb
}

// ComputePlayerStats aggregates season batting & bowling stats for a single player without Top-10 truncation.
func ComputePlayerStats(
	teams map[string]model.TeamSummary,
	players map[string]model.PlayerInfo,
	matches []model.MatchLiveSnapshot,
	playerID string,
) *model.LeaderboardEntry {
	var a *playerAgg
	for _, m := range matches {
		if m.Status != "LIVE" && m.Status != "INNINGS_BREAK" && m.Status != "COMPLETED" {
			continue
		}
		for _, inn := range m.Innings {
			if inn.IsSuperOver {
				continue
			}
			for _, b := range inn.Batters {
				if b.PlayerID != playerID {
					continue
				}
				if a == nil {
					p := players[playerID]
					a = &playerAgg{player: p, team: teams[p.TeamID], matches: map[string]bool{}, bestRuns: 999}
				}
				a.matches[m.MatchID] = true
				a.batInnings++
				a.runs += b.Runs
				a.balls += b.Balls
				a.fours += b.Fours
				a.sixes += b.Sixes
				if b.Runs > a.highest {
					a.highest = b.Runs
				}
			}
			for _, bw := range inn.Bowlers {
				if bw.PlayerID != playerID {
					continue
				}
				if a == nil {
					p := players[playerID]
					a = &playerAgg{player: p, team: teams[p.TeamID], matches: map[string]bool{}, bestRuns: 999}
				}
				a.matches[m.MatchID] = true
				a.bowlInnings++
				a.ballsBowled += bw.Balls
				a.runsConceded += bw.Runs
				a.wickets += bw.Wickets
				if bw.Wickets > a.bestWkts || (bw.Wickets == a.bestWkts && bw.Runs < a.bestRuns) {
					a.bestWkts = bw.Wickets
					a.bestRuns = bw.Runs
				}
			}
		}
	}
	if a == nil {
		return nil
	}
	bestBowl := "-"
	if a.bowlInnings > 0 {
		bestBowl = fmt.Sprintf("%d/%d", a.bestWkts, a.bestRuns)
	}
	entry := model.LeaderboardEntry{
		PlayerID: playerID,
		Name:     a.player.Name,
		NameBn:   a.player.NameBn,
		PhotoURL: a.player.PhotoSmURL,
		Team:     a.team,
		Matches:  len(a.matches),
		Innings:  a.batInnings,
		Runs:     a.runs,
		Balls:    a.balls,
		Fours:    a.fours,
		Sixes:    a.sixes,
		Highest:  a.highest,
		SR:       formatSR(a.runs, a.balls),
		Wickets:  a.wickets,
		Overs:    FormatOvers(a.ballsBowled),
		Econ:     formatRate(a.runsConceded, a.ballsBowled),
		BestBowl: bestBowl,
	}
	return &entry
}

func filterCopy(in []model.LeaderboardEntry, fn func(model.LeaderboardEntry) bool) []model.LeaderboardEntry {
	var out []model.LeaderboardEntry
	for _, e := range in {
		if fn(e) {
			out = append(out, e)
		}
	}
	return out
}

func limitTop(in []model.LeaderboardEntry, n int) []model.LeaderboardEntry {
	if len(in) > n {
		return in[:n]
	}
	return in
}
