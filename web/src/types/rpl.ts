export interface TeamSummary {
  id: string;
  name: string;
  nameBn: string;
  shortName: string;
  groupName: string;
  primaryHex: string;
  logoUrl: string;
  bannerUrl?: string;
}

export interface PlayerInfo {
  id: string;
  teamId: string;
  name: string;
  nameBn: string;
  role: string;
  category: string;
  address: string;
  battingHand: string;
  bowlingStyle: string;
  photoSmUrl: string;
  photoMdUrl: string;
  isCaptain: boolean;
  isWk: boolean;
}

export interface BallChip {
  seq: number;
  overLabel: string;
  chip: string;
  kind: 'dot' | 'run' | 'four' | 'six' | 'wicket' | 'extra';
}

export interface LiveBatter {
  playerId: string;
  name: string;
  nameBn: string;
  photoUrl: string;
  runs: number;
  balls: number;
  fours: number;
  sixes: number;
  sr: string;
  onStrike: boolean;
}

export interface LiveBowler {
  playerId: string;
  name: string;
  nameBn: string;
  photoUrl: string;
  overs: string;
  maidens: number;
  runs: number;
  wickets: number;
  econ: string;
}

export interface BattingRow {
  playerId: string;
  name: string;
  nameBn: string;
  photoUrl: string;
  status: string;
  howOut: string;
  runs: number;
  balls: number;
  fours: number;
  sixes: number;
  sr: string;
}

export interface BowlingRow {
  playerId: string;
  name: string;
  nameBn: string;
  photoUrl: string;
  overs: string;
  balls: number;
  maidens: number;
  runs: number;
  wickets: number;
  noBalls: number;
  wides: number;
  econ: string;
}

export interface InningsCard {
  inningsNumber: number;
  isSuperOver: boolean;
  battingTeamId: string;
  bowlingTeamId: string;
  battingTeam: TeamSummary;
  bowlingTeam: TeamSummary;
  runs: number;
  wickets: number;
  balls: number;
  overs: string;
  allocatedOvers: number;
  isCompleted: boolean;
  isAllOut: boolean;
  target?: number;
  extras: {
    total: number;
    byes: number;
    legByes: number;
    wides: number;
    noBalls: number;
    penalty: number;
  };
  batters: BattingRow[];
  didNotBat?: { playerId: string; name: string; nameBn: string }[];
  bowlers: BowlingRow[];
  fallOfWickets?: {
    wicketNum: number;
    score: number;
    playerId: string;
    name: string;
    nameBn: string;
    over: string;
  }[];
}

export interface CommentaryEntry {
  seq: number;
  innings: number;
  overLabel: string;
  text: string;
  customNote?: string;
  badges?: string[];
  kind: string;
}

export interface OverSummary {
  innings: number;
  overNumber: number;
  bowlerId: string;
  bowlerName: string;
  runsInOver: number;
  wickets: number;
  isCompleted: boolean;
  balls: BallChip[];
}

export interface MatchLiveSnapshot {
  matchId: string;
  seasonId: string;
  matchNumber: number;
  revision: number;
  lastSeq: number;
  status: 'UPCOMING' | 'TOSS' | 'LIVE' | 'INNINGS_BREAK' | 'COMPLETED' | 'ABANDONED';
  stage: string;
  groupName: string;
  venue: string;
  scheduledAt: number;
  oversLimit: number;
  maxOversPerBowler: number;
  tossSummary: string;
  resultType?: string;
  resultSummary: string;
  winnerTeamId?: string;
  potmPlayerId?: string;
  currentInnings: number;
  isFreeHit: boolean;
  needsOpeners: boolean;
  needsBowler: boolean;
  lastCompletedOverBowlerId?: string;
  target?: number;
  equation?: string;
  crr: string;
  rrr?: string;
  teamA: TeamSummary;
  teamB: TeamSummary;
  teamAXi: string[];
  teamBXi: string[];
  battingTeam: TeamSummary;
  bowlingTeam: TeamSummary;
  score: { runs: number; wickets: number; overs: string; balls: number };
  batters: LiveBatter[];
  bowler?: LiveBowler;
  partnership?: { runs: number; balls: number };
  lastWicket?: {
    playerId: string;
    name: string;
    nameBn: string;
    runs: number;
    balls: number;
    howOut: string;
    scoreAtFall: string;
    over: string;
  };
  recentBalls: BallChip[];
  flashEvent: { seq: number; type: string; label: string };
  innings: InningsCard[];
  recentCommentary: CommentaryEntry[];
  oversGrid: OverSummary[];
  retiredHurtIds?: string[];
}

export interface TickerItem {
  matchId: string;
  matchNumber: number;
  stage: string;
  groupName: string;
  status: string;
  venue: string;
  scheduledAt: number;
  revision: number;
  teamA: TeamSummary;
  teamB: TeamSummary;
  teamAScore: string;
  teamAOvers: string;
  teamBScore: string;
  teamBOvers: string;
  statusLine: string;
  recentChips?: BallChip[];
}

export interface StandingRow {
  seasonId: string;
  teamId: string;
  groupName: string;
  team: TeamSummary;
  played: number;
  won: number;
  lost: number;
  tied: number;
  noResult: number;
  points: number;
  nrr: number;
  nrrDisplay: string;
  form: string[];
}

export interface LeaderboardEntry {
  playerId: string;
  name: string;
  nameBn: string;
  photoUrl: string;
  team: TeamSummary;
  matches: number;
  innings: number;
  runs: number;
  balls: number;
  fours: number;
  sixes: number;
  highest: number;
  sr: string;
  wickets: number;
  overs: string;
  econ: string;
  bestBowl: string;
}

export interface Leaderboards {
  mostRuns: LeaderboardEntry[];
  mostWickets: LeaderboardEntry[];
  bestStrikeRate: LeaderboardEntry[];
  bestEconomy: LeaderboardEntry[];
  mostSixes: LeaderboardEntry[];
  mostFours: LeaderboardEntry[];
  highestScore: LeaderboardEntry[];
}

export interface Sponsor {
  id: string;
  seasonId: string;
  name: string;
  tagline: string;
  mediaType: 'IMAGE' | 'VIDEO';
  imageUrl: string;
  posterUrl?: string;
  linkUrl: string;
  placement: 'ALL' | 'HOME' | 'SIDEBAR' | 'MATCH' | 'OVERLAY';
  sortOrder: number;
  isActive: boolean;
}

export interface BootstrapData {
  season: { id: string; name: string; nameBn: string; formatType: string };
  teams: TeamSummary[];
  ticker: TickerItem[];
  standings: StandingRow[];
  leaderboards: Leaderboards;
  sponsors?: Sponsor[];
}

export interface AuthUser {
  id: string;
  username: string;
  displayName: string;
  role: 'ADMIN' | 'SCORER';
}
