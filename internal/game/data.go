package game

// Team is the hidden allegiance layer.
type Team string

const (
	TeamLiberal Team = "Liberal"
	TeamFascist Team = "Fascist"
)

// Role is the secret role dealt at game start.
type Role string

const (
	RoleLiberal Role = "Liberal"
	RoleFascist Role = "Fascist"
	RoleHitler  Role = "Hitler"
)

// Team derives the allegiance from a role (Hitler counts as Fascist).
func (r Role) Team() Team {
	if r == RoleLiberal {
		return TeamLiberal
	}
	return TeamFascist
}

// PolicyCard is a single policy in the deck / on a track.
type PolicyCard string

const (
	PolicyLiberal PolicyCard = "Liberal"
	PolicyFascist PolicyCard = "Fascist"
)

// Persona IDs (stable slugs used by the engine to drive ability logic).
const (
	PDuckling   = "duckling"
	PMarathoner = "marathoner"
	PGamemaster = "gamemaster"
	PStylist    = "stylist"
	PNewcomer   = "newcomer"
	PTraveller  = "traveller"
	PGoose      = "goose"
	PSurvivor   = "survivor"
	POyster     = "oyster"
	PChatbot    = "chatbot"
	PRenovation = "renovation"
	PEcho       = "echo"
	PPitch      = "pitch"
)

// Persona is one of the 13 named characters.
type Persona struct {
	ID      string
	Name    string // "The Duckling"
	Person  string // "Lars"
	Ability string // "Rollback"
	Type    string // human-readable type label
	Desc    string // shown on the player's identity card
}

// Personas is the full roster. Order is irrelevant; selection is random.
var Personas = []Persona{
	{PDuckling, "The Duckling", "Lars", "Rollback", "1x timed",
		"Once per game, undo the last enacted policy or the last executive action (revives an executed player; retracts an investigation)."},
	{PMarathoner, "The Marathoner", "Max", "Second Wind", "passive",
		"The first time you are executed, you survive. The second time, you die normally."},
	{PGamemaster, "The Gamemaster", "Jesper", "Foresight", "1x timed",
		"Once per game, before legislation, secretly look at the top 3 policy cards."},
	{PStylist, "The Stylist", "Jan", "Reflow", "1x timed",
		"Once per game, either reshuffle the policy deck (before legislation) or reverse the turn order (end of turn)."},
	{PNewcomer, "The Newcomer", "Stefan", "Side Channel", "1x anytime",
		"Once per game, send a private message to one player; they may reply once. Hidden from everyone else."},
	{PTraveller, "The Traveller", "Sietze", "Off the Radar", "passive",
		"Whenever you are investigated, the investigator sees the opposite team. You never appear as you are."},
	{PGoose, "The Goose", "Marinus", "Override", "1x timed",
		"Once per game, veto the current policy before it is enacted, or force a re-vote after a failed election. Honk."},
	{PSurvivor, "The Survivor", "Sven", "Bunker", "1x timed",
		"Once per game, protect one player (may be yourself) from the current execution."},
	{POyster, "The Oyster", "Lennard", "Clam Up", "passive + 1x",
		"Your vote is always hidden. Once per game, refuse to answer an investigation, Scan, or Prompt aimed at you."},
	{PChatbot, "The Chatbot", "Matthijs", "Prompt", "1x anytime",
		"Once per game, ask one player a yes/no question. They must answer honestly, only to you."},
	{PRenovation, "The Renovation", "Ruurd", "Roadworks", "1x timed",
		"Once per game, before a nomination, block this election entirely. The tracker advances and the turn passes on."},
	{PEcho, "The Echo", "Suzanne", "Scan", "1x anytime",
		"Once per game, view one player's team card (Liberal or Fascist)."},
	{PPitch, "The Pitch", "Meike", "The Deal", "1x timed + passive",
		"Once per game during voting, flip one player's vote. Whenever you are investigated, the investigator only reads jargon."},
}

func personaByID(id string) Persona {
	for _, p := range Personas {
		if p.ID == id {
			return p
		}
	}
	return Persona{}
}

// roleDistribution returns (liberals, fascists, hitler=1) for a player count.
// Standard Secret Hitler table for 5-10 players.
func roleDistribution(n int) (lib, fasc int) {
	switch n {
	case 5:
		return 3, 1
	case 6:
		return 4, 1
	case 7:
		return 4, 2
	case 8:
		return 5, 2
	case 9:
		return 5, 3
	case 10:
		return 6, 3
	default:
		// Clamp to nearest supported; the lobby prevents <5 or >10.
		if n < 5 {
			return 3, 1
		}
		return 6, 3
	}
}

// ExecAction is an executive power triggered by a fascist policy.
type ExecAction string

const (
	ExecNone        ExecAction = ""
	ExecInvestigate ExecAction = "investigate"
	ExecPeek        ExecAction = "peek"
	ExecExecute     ExecAction = "execute"
)

// execActionFor returns the executive action for the given fascist-track
// position (1-based) and player count, per the standard board.
func execActionFor(playerCount, fascistCount int) ExecAction {
	switch {
	case playerCount <= 6:
		switch fascistCount {
		case 3:
			return ExecPeek
		case 4, 5:
			return ExecExecute
		}
	case playerCount <= 8:
		switch fascistCount {
		case 2:
			return ExecInvestigate
		case 3:
			return ExecPeek
		case 4, 5:
			return ExecExecute
		}
	default: // 9-10
		switch fascistCount {
		case 1, 2:
			return ExecInvestigate
		case 3:
			return ExecPeek
		case 4, 5:
			return ExecExecute
		}
	}
	return ExecNone
}
