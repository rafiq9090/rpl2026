package engine

import (
	"fmt"
	"sort"

	"rpl-live-score/internal/model"
)

// ComputeStandings calculates the ICC-compliant Points Table and Net Run Rate (NRR).
// Super Overs and NO_RESULT / ABANDONED matches are handled per ICC rules:
// - Super Over innings (IsSuperOver == true) are strictly excluded from NRR.
// - All-out innings count full allocated quota balls (AllocatedOvers * 6).
// - Abandoned/No-Result matches split 1 point each with 0 runs and 0 balls added to NRR.
func ComputeStandings(seasonID string, teams []model.TeamSummary, matches []model.MatchLiveSnapshot) []model.StandingRow {
	rows := make(map[string]*model.StandingRow, len(teams))
	h2h := make(map[string]map[string]int) // winner -> loser -> wins

	for _, t := range teams {
		rows[t.ID] = &model.StandingRow{
			SeasonID:   seasonID,
			TeamID:     t.ID,
			GroupName:  t.GroupName,
			Team:       t,
			NRRDisplay: "+0.000",
			Form:       []string{},
		}
		h2h[t.ID] = map[string]int{}
	}

	// Sort matches chronologically for accurate Last-5 form
	ordered := append([]model.MatchLiveSnapshot(nil), matches...)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ScheduledAt < ordered[j].ScheduledAt
	})

	for _, m := range ordered {
		if m.Stage != "" && m.Stage != "GROUP" {
			continue
		}
		if m.Status != "COMPLETED" && m.Status != "ABANDONED" {
			continue
		}
		ra := rows[m.TeamA.ID]
		rb := rows[m.TeamB.ID]
		if ra == nil || rb == nil {
			continue
		}

		ra.Played++
		rb.Played++

		if m.Status == "ABANDONED" || m.ResultType == "NO_RESULT" || m.ResultSummary == "No Result" {
			ra.NoResult++
			rb.NoResult++
			ra.Points++
			rb.Points++
			ra.Form = appendForm(ra.Form, "NR")
			rb.Form = appendForm(rb.Form, "NR")
			continue
		}

		if m.WinnerTeamID == "" && (m.ResultType == "TIE" || m.ResultSummary == "Match Tied") {
			ra.Tied++
			rb.Tied++
			ra.Points++
			rb.Points++
			ra.Form = appendForm(ra.Form, "T")
			rb.Form = appendForm(rb.Form, "T")
		} else if m.WinnerTeamID == m.TeamA.ID {
			ra.Won++
			ra.Points += 2
			rb.Lost++
			ra.Form = appendForm(ra.Form, "W")
			rb.Form = appendForm(rb.Form, "L")
			h2h[m.TeamA.ID][m.TeamB.ID]++
		} else if m.WinnerTeamID == m.TeamB.ID {
			rb.Won++
			rb.Points += 2
			ra.Lost++
			rb.Form = appendForm(rb.Form, "W")
			ra.Form = appendForm(ra.Form, "L")
			h2h[m.TeamB.ID][m.TeamA.ID]++
		}

		// Accumulate NRR from regular innings only (exclude Super Overs)
		for _, inn := range m.Innings {
			if inn.IsSuperOver {
				continue
			}
			batRow := rows[inn.BattingTeamID]
			bowlRow := rows[inn.BowlingTeamID]
			if batRow == nil || bowlRow == nil {
				continue
			}
			balls := inn.Balls
			if inn.IsAllOut && inn.AllocatedOvers > 0 {
				balls = inn.AllocatedOvers * 6
			}
			batRow.RunsFor += inn.Runs
			batRow.BallsFaced += balls
			bowlRow.RunsAgainst += inn.Runs
			bowlRow.BallsBowled += balls
		}
	}

	out := make([]model.StandingRow, 0, len(rows))
	for _, r := range rows {
		var forRate, againstRate float64
		if r.BallsFaced > 0 {
			forRate = float64(r.RunsFor) / (float64(r.BallsFaced) / 6.0)
		}
		if r.BallsBowled > 0 {
			againstRate = float64(r.RunsAgainst) / (float64(r.BallsBowled) / 6.0)
		}
		r.NRR = forRate - againstRate
		sign := "+"
		if r.NRR < 0 {
			sign = ""
		}
		r.NRRDisplay = fmt.Sprintf("%s%.3f", sign, r.NRR)
		out = append(out, *r)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		if out[i].NRR != out[j].NRR {
			return out[i].NRR > out[j].NRR
		}
		if out[i].Won != out[j].Won {
			return out[i].Won > out[j].Won
		}
		if h2h[out[i].TeamID][out[j].TeamID] != h2h[out[j].TeamID][out[i].TeamID] {
			return h2h[out[i].TeamID][out[j].TeamID] > h2h[out[j].TeamID][out[i].TeamID]
		}
		return out[i].Team.Name < out[j].Team.Name
	})

	return out
}

func appendForm(form []string, res string) []string {
	form = append(form, res)
	if len(form) > 5 {
		return form[len(form)-5:]
	}
	return form
}
