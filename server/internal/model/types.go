package model

// TeamSummary is the compact team representation used in snapshots, tickers, and standings.
type TeamSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	NameBn     string `json:"nameBn"`
	ShortName  string `json:"shortName"`
	GroupName  string `json:"groupName"`
	PrimaryHex string `json:"primaryHex"`
	LogoURL    string `json:"logoUrl"`
	BannerURL  string `json:"bannerUrl,omitempty"`
}

// PlayerInfo holds player metadata used by the engine, squads, and profiles.
type PlayerInfo struct {
	ID           string `json:"id"`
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

// MatchConfig provides the immutable match metadata needed by ComputeMatchState.
type MatchConfig struct {
	MatchID           string                `json:"matchId"`
	SeasonID          string                `json:"seasonId"`
	MatchNumber       int                   `json:"matchNumber"`
	Stage             string                `json:"stage"`
	GroupName         string                `json:"groupName"`
	Venue             string                `json:"venue"`
	ScheduledAt       int64                 `json:"scheduledAt"`
	OversLimit        int                   `json:"oversLimit"`
	MaxOversPerBowler int                   `json:"maxOversPerBowler"`
	Status            string                `json:"status"`
	Revision          int64                 `json:"revision"`
	LastSeq           int64                 `json:"lastSeq"`
	TossWinnerID      string                `json:"tossWinnerId"`
	TossDecision      string                `json:"tossDecision"`
	WinnerTeamID      string                `json:"winnerTeamId"`
	ResultType        string                `json:"resultType"`
	ResultSummary     string                `json:"resultSummary"`
	PotmPlayerID      string                `json:"potmPlayerId"`
	TeamA             TeamSummary           `json:"teamA"`
	TeamB             TeamSummary           `json:"teamB"`
	TeamAXI           []string              `json:"teamAXi"`
	TeamBXI           []string              `json:"teamBXi"`
	Players           map[string]PlayerInfo `json:"-"`
}

// MatchEvent represents a single event-sourced row in match_events.
type MatchEvent struct {
	ID                string `json:"id"`
	MatchID           string `json:"matchId"`
	Seq               int64  `json:"seq"`
	Kind              string `json:"kind"`
	Innings           int    `json:"innings"`
	IsSuperOver       bool   `json:"isSuperOver"`
	StrikerID         string `json:"strikerId,omitempty"`
	NonStrikerID      string `json:"nonStrikerId,omitempty"`
	BowlerID          string `json:"bowlerId,omitempty"`
	RunsOffBat        int    `json:"runsOffBat"`
	PenaltyType       string `json:"penaltyType"` // none | wd | nb
	PenaltyRuns       int    `json:"penaltyRuns"`
	ByeType           string `json:"byeType"` // none | bye | lb
	ByeRuns           int    `json:"byeRuns"`
	IsWicket          bool   `json:"isWicket"`
	WicketType        string `json:"wicketType,omitempty"`
	DismissedPlayerID string `json:"dismissedPlayerId,omitempty"`
	FielderID         string `json:"fielderId,omitempty"`
	NextBatterID      string `json:"nextBatterId,omitempty"`
	NextBatterEnd     string `json:"nextBatterEnd,omitempty"` // striker | non_striker
	CustomNote        string `json:"customNote,omitempty"`
	PayloadJSON       string `json:"payloadJson,omitempty"`
	CreatedAt         int64  `json:"createdAt"`
}

type ScoreSummary struct {
	Runs    int    `json:"runs"`
	Wickets int    `json:"wickets"`
	Overs   string `json:"overs"`
	Balls   int    `json:"balls"`
}

type LiveBatter struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	NameBn   string `json:"nameBn"`
	PhotoURL string `json:"photoUrl"`
	Runs     int    `json:"runs"`
	Balls    int    `json:"balls"`
	Fours    int    `json:"fours"`
	Sixes    int    `json:"sixes"`
	SR       string `json:"sr"`
	OnStrike bool   `json:"onStrike"`
}

type LiveBowler struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	NameBn   string `json:"nameBn"`
	PhotoURL string `json:"photoUrl"`
	Overs    string `json:"overs"`
	Maidens  int    `json:"maidens"`
	Runs     int    `json:"runs"`
	Wickets  int    `json:"wickets"`
	Econ     string `json:"econ"`
}

type Partnership struct {
	Runs  int `json:"runs"`
	Balls int `json:"balls"`
}

type LastWicket struct {
	PlayerID    string `json:"playerId"`
	Name        string `json:"name"`
	NameBn      string `json:"nameBn"`
	Runs        int    `json:"runs"`
	Balls       int    `json:"balls"`
	HowOut      string `json:"howOut"`
	ScoreAtFall string `json:"scoreAtFall"`
	Over        string `json:"over"`
}

type BallChip struct {
	Seq       int64  `json:"seq"`
	OverLabel string `json:"overLabel"`
	Chip      string `json:"chip"`
	Kind      string `json:"kind"` // dot | run | four | six | wicket | extra
}

type FlashEvent struct {
	Seq   int64  `json:"seq"`
	Type  string `json:"type"` // NONE | FOUR | SIX | WICKET | FIFTY | HUNDRED
	Label string `json:"label"`
}

type BattingRow struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	NameBn   string `json:"nameBn"`
	PhotoURL string `json:"photoUrl"`
	Status   string `json:"status"` // NOT_OUT | OUT | RETIRED_HURT | DNB
	HowOut   string `json:"howOut"`
	Runs     int    `json:"runs"`
	Balls    int    `json:"balls"`
	Fours    int    `json:"fours"`
	Sixes    int    `json:"sixes"`
	SR       string `json:"sr"`
}

type BowlingRow struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	NameBn   string `json:"nameBn"`
	PhotoURL string `json:"photoUrl"`
	Overs    string `json:"overs"`
	Balls    int    `json:"balls"`
	Maidens  int    `json:"maidens"`
	Runs     int    `json:"runs"`
	Wickets  int    `json:"wickets"`
	NoBalls  int    `json:"noBalls"`
	Wides    int    `json:"wides"`
	Econ     string `json:"econ"`
}

type ExtrasBreakdown struct {
	Total   int `json:"total"`
	Byes    int `json:"byes"`
	LegByes int `json:"legByes"`
	Wides   int `json:"wides"`
	NoBalls int `json:"noBalls"`
	Penalty int `json:"penalty"`
}

type FallOfWicket struct {
	WicketNum int    `json:"wicketNum"`
	Score     int    `json:"score"`
	PlayerID  string `json:"playerId"`
	Name      string `json:"name"`
	NameBn    string `json:"nameBn"`
	Over      string `json:"over"`
}

type DidNotBatPlayer struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	NameBn   string `json:"nameBn"`
}

type InningsCard struct {
	InningsNumber  int               `json:"inningsNumber"`
	IsSuperOver    bool              `json:"isSuperOver"`
	BattingTeamID  string            `json:"battingTeamId"`
	BowlingTeamID  string            `json:"bowlingTeamId"`
	BattingTeam    TeamSummary       `json:"battingTeam"`
	BowlingTeam    TeamSummary       `json:"bowlingTeam"`
	Runs           int               `json:"runs"`
	Wickets        int               `json:"wickets"`
	Balls          int               `json:"balls"`
	Overs          string            `json:"overs"`
	AllocatedOvers int               `json:"allocatedOvers"`
	IsCompleted    bool              `json:"isCompleted"`
	IsAllOut       bool              `json:"isAllOut"`
	Target         int               `json:"target,omitempty"`
	Extras         ExtrasBreakdown   `json:"extras"`
	Batters        []BattingRow      `json:"batters"`
	DidNotBat      []DidNotBatPlayer `json:"didNotBat"`
	Bowlers        []BowlingRow      `json:"bowlers"`
	FallOfWickets  []FallOfWicket    `json:"fallOfWickets"`
}

type CommentaryEntry struct {
	Seq        int64    `json:"seq"`
	Innings    int      `json:"innings"`
	OverLabel  string   `json:"overLabel"`
	Text       string   `json:"text"`
	CustomNote string   `json:"customNote,omitempty"`
	Badges     []string `json:"badges,omitempty"`
	Kind       string   `json:"kind"` // dot | run | four | six | wicket | extra | admin
}

type OverSummary struct {
	Innings     int        `json:"innings"`
	OverNumber  int        `json:"overNumber"`
	BowlerID    string     `json:"bowlerId"`
	BowlerName  string     `json:"bowlerName"`
	RunsInOver  int        `json:"runsInOver"`
	Wickets     int        `json:"wickets"`
	IsCompleted bool       `json:"isCompleted"`
	Balls       []BallChip `json:"balls"`
}

type MatchLiveSnapshot struct {
	MatchID                   string            `json:"matchId"`
	SeasonID                  string            `json:"seasonId"`
	MatchNumber               int               `json:"matchNumber"`
	Revision                  int64             `json:"revision"`
	LastSeq                   int64             `json:"lastSeq"`
	Status                    string            `json:"status"`
	Stage                     string            `json:"stage"`
	GroupName                 string            `json:"groupName"`
	Venue                     string            `json:"venue"`
	ScheduledAt               int64             `json:"scheduledAt"`
	OversLimit                int               `json:"oversLimit"`
	MaxOversPerBowler         int               `json:"maxOversPerBowler"`
	TossSummary               string            `json:"tossSummary"`
	ResultType                string            `json:"resultType,omitempty"`
	ResultSummary             string            `json:"resultSummary"`
	WinnerTeamID              string            `json:"winnerTeamId,omitempty"`
	PotmPlayerID              string            `json:"potmPlayerId,omitempty"`
	CurrentInnings            int               `json:"currentInnings"`
	IsFreeHit                 bool              `json:"isFreeHit"`
	NeedsOpeners              bool              `json:"needsOpeners"`
	NeedsBowler               bool              `json:"needsBowler"`
	LastCompletedOverBowlerID string            `json:"lastCompletedOverBowlerId,omitempty"`
	Target                    int               `json:"target,omitempty"`
	Equation                  string            `json:"equation,omitempty"`
	CRR                       string            `json:"crr"`
	RRR                       string            `json:"rrr,omitempty"`
	TeamA                     TeamSummary       `json:"teamA"`
	TeamB                     TeamSummary       `json:"teamB"`
	TeamAXI                   []string          `json:"teamAXi"`
	TeamBXI                   []string          `json:"teamBXi"`
	BattingTeam               TeamSummary       `json:"battingTeam"`
	BowlingTeam               TeamSummary       `json:"bowlingTeam"`
	Score                     ScoreSummary      `json:"score"`
	Batters                   []LiveBatter      `json:"batters"`
	Bowler                    *LiveBowler       `json:"bowler,omitempty"`
	Partnership               *Partnership      `json:"partnership,omitempty"`
	LastWicket                *LastWicket       `json:"lastWicket,omitempty"`
	RecentBalls               []BallChip        `json:"recentBalls"`
	FlashEvent                FlashEvent        `json:"flashEvent"`
	Innings                   []InningsCard     `json:"innings"`
	RecentCommentary          []CommentaryEntry `json:"recentCommentary"`
	OversGrid                 []OverSummary     `json:"oversGrid"`
	RetiredHurtIDs            []string          `json:"retiredHurtIds,omitempty"`
}

// TickerItem is the compact ~400-byte match card emitted on /api/tournament/stream.
type TickerItem struct {
	MatchID       string      `json:"matchId"`
	MatchNumber   int         `json:"matchNumber"`
	Stage         string      `json:"stage"`
	GroupName     string      `json:"groupName"`
	Status        string      `json:"status"`
	Venue         string      `json:"venue"`
	ScheduledAt   int64       `json:"scheduledAt"`
	Revision      int64       `json:"revision"`
	TeamA         TeamSummary `json:"teamA"`
	TeamB         TeamSummary `json:"teamB"`
	TeamAScore    string      `json:"teamAScore"`
	TeamAOvers    string      `json:"teamAOvers"`
	TeamBScore    string      `json:"teamBScore"`
	TeamBOvers    string      `json:"teamBOvers"`
	StatusLine    string      `json:"statusLine"`
	RecentChips   []BallChip  `json:"recentChips,omitempty"`
}

type StandingRow struct {
	SeasonID    string      `json:"seasonId"`
	TeamID      string      `json:"teamId"`
	GroupName   string      `json:"groupName"`
	Team        TeamSummary `json:"team"`
	Played      int         `json:"played"`
	Won         int         `json:"won"`
	Lost        int         `json:"lost"`
	Tied        int         `json:"tied"`
	NoResult    int         `json:"noResult"`
	Points      int         `json:"points"`
	RunsFor     int         `json:"runsFor"`
	BallsFaced  int         `json:"ballsFaced"`
	RunsAgainst int         `json:"runsAgainst"`
	BallsBowled int         `json:"ballsBowled"`
	NRR         float64     `json:"nrr"`
	NRRDisplay  string      `json:"nrrDisplay"`
	Form        []string    `json:"form"`
}

type LeaderboardEntry struct {
	PlayerID string      `json:"playerId"`
	Name     string      `json:"name"`
	NameBn   string      `json:"nameBn"`
	PhotoURL string      `json:"photoUrl"`
	Team     TeamSummary `json:"team"`
	Matches  int         `json:"matches"`
	Innings  int         `json:"innings"`
	Runs     int         `json:"runs"`
	Balls    int         `json:"balls"`
	Fours    int         `json:"fours"`
	Sixes    int         `json:"sixes"`
	Highest  int         `json:"highest"`
	SR       string      `json:"sr"`
	Wickets  int         `json:"wickets"`
	Overs    string      `json:"overs"`
	Econ     string      `json:"econ"`
	BestBowl string      `json:"bestBowl"`
}

type Leaderboards struct {
	MostRuns       []LeaderboardEntry `json:"mostRuns"`
	MostWickets    []LeaderboardEntry `json:"mostWickets"`
	BestStrikeRate []LeaderboardEntry `json:"bestStrikeRate"`
	BestEconomy    []LeaderboardEntry `json:"bestEconomy"`
	MostSixes      []LeaderboardEntry `json:"mostSixes"`
	MostFours      []LeaderboardEntry `json:"mostFours"`
	HighestScore   []LeaderboardEntry `json:"highestScore"`
}

type Sponsor struct {
	ID        string `json:"id"`
	SeasonID  string `json:"seasonId"`
	Name      string `json:"name"`
	Tagline   string `json:"tagline"`
	MediaType string `json:"mediaType"` // IMAGE | VIDEO
	ImageURL  string `json:"imageUrl"`
	PosterURL string `json:"posterUrl"`
	LinkURL   string `json:"linkUrl"`
	Placement string `json:"placement"` // ALL | HOME | SIDEBAR | MATCH | OVERLAY
	SortOrder int    `json:"sortOrder"`
	IsActive  bool   `json:"isActive"`
}
