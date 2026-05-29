package game

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"secrethitler/internal/ws"
)

// Phase is the current point in the game state machine.
type Phase int

const (
	PhaseLobby Phase = iota
	PhaseStartTurn
	PhaseNomination
	PhaseVoting
	PhaseLegPresident
	PhaseLegChancellor
	PhaseExecAction // waiting for president to pick a target (investigate/execute)
	PhaseWindow     // a reaction window is open
	PhaseGameOver
)

// Player is one seat in a room.
type Player struct {
	ID      string
	Name    string
	Conn    *ws.Conn
	Role    Role
	Persona Persona
	Alive   bool

	// Ability state.
	AbilityUsed    bool // the single active use (timed or anytime) of this persona
	SecondWindUsed bool // Marathoner: already survived once
	ClamArmed      bool // Oyster: refusal armed for the next probe

	// Per-election transient.
	Vote  string // "ja" / "nein" / ""
	Voted bool

	// Private info shown only to this player (HTML-safe text), e.g. investigation
	// results, peeks, scan results, messages. Cleared at sensible points.
	Private []PrivateNote

	// Pending interactive prompt for an anytime ability targeting this player
	// (Prompt question / Side Channel message). Empty when none.
	Inbox *Inbox
}

// PrivateNote is a transient private message on a player's screen.
type PrivateNote struct {
	Text string
	Kind string // "info","warn","secret"
}

// Inbox is an interactive prompt awaiting this player's response.
type Inbox struct {
	Kind     string // "prompt" (yes/no) or "sidechannel" (reply)
	FromName string
	FromID   string
	Question string // for prompt
	Message  string // for sidechannel
}

// Room holds all state for a single game.
type Room struct {
	ID      string
	HostID  string
	Players []*Player // seat order; also the base turn order
	Started bool
	hub     *Hub
	cmds    chan command

	// Board state.
	Phase     Phase
	LibTrack  int
	FascTrack int
	Tracker   int // failed elections (0-3)
	deck      []PolicyCard
	discard   []PolicyCard

	presidentIdx int // seat index of current president
	direction    int // +1 normal, -1 reversed
	ChancellorID string
	NomineeName  string

	lastElectedPresidentID  string
	lastElectedChancellorID string

	// Legislation transient.
	presDraw  []PolicyCard
	chanCards []PolicyCard

	// Last enacted (for Rollback).
	lastEnacted      PolicyCard
	lastEnactedChaos bool

	// Executive transient.
	pendingExec    ExecAction
	lastInvestID   string // who was last investigated (for rollback retraction)
	lastInvestByID string
	execTargetID   string

	// Window state.
	windowKind     string
	windowForID    string
	windowSeq      int
	windowDeadline time.Time

	// Execution protection.
	protectedID string

	// Voting reveal cache for display after an election.
	lastVotes   map[string]string // playerID -> "ja"/"nein"
	showVotes   bool
	lastVoteRes string // "" while none; "passed"/"failed"

	// Game over.
	Winner    Team
	WinReason string

	// Transient banner shown to everyone (phase narration).
	Banner string
}

// Hub owns all rooms.
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

func NewHub() *Hub {
	return &Hub{rooms: map[string]*Room{}}
}

func newID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// CreateRoom makes a new room and starts its command loop.
func (h *Hub) CreateRoom() *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := &Room{
		ID:        newID(4),
		hub:       h,
		cmds:      make(chan command, 64),
		Phase:     PhaseLobby,
		direction: 1,
		lastVotes: map[string]string{},
	}
	h.rooms[r.ID] = r
	go r.loop()
	return r
}

func (h *Hub) Room(id string) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[id]
}

// command is the only way to mutate a room. Everything funnels through loop().
type command struct {
	kind     string // join, connect, setname, start, action, window_timeout, ws_closed
	playerID string
	name     string
	data     map[string]string
	seq      int
	conn     *ws.Conn
	reply    chan *Player // used by join to return the player
	fn       func(*Room)  // used by inspect to read/act synchronously
	done     chan struct{}
}

func (r *Room) loop() {
	for c := range r.cmds {
		r.handle(c)
	}
}

func (r *Room) handle(c command) {
	switch c.kind {
	case "join":
		p := r.playerByID(c.playerID)
		if p == nil {
			if r.Started || len(r.Players) >= 10 {
				if c.reply != nil {
					c.reply <- nil
				}
				return
			}
			p = &Player{ID: c.playerID, Name: c.name, Alive: true}
			r.Players = append(r.Players, p)
			if r.HostID == "" {
				r.HostID = p.ID
			}
		}
		if c.reply != nil {
			c.reply <- p
		}
		r.broadcast()
	case "connect":
		if p := r.playerByID(c.playerID); p != nil {
			p.Conn = c.conn
			r.renderTo(p) // push current state to the (re)connected player
		}
	case "ws_closed":
		if p := r.playerByID(c.playerID); p != nil && p.Conn == c.conn {
			p.Conn = nil
		}
		r.broadcast()
	case "setname":
		if p := r.playerByID(c.playerID); p != nil && !r.Started {
			if c.name != "" {
				p.Name = c.name
			}
		}
		r.broadcast()
	case "start":
		if c.playerID == r.HostID && !r.Started && len(r.Players) >= 5 && len(r.Players) <= 10 {
			r.startGame()
		}
	case "action":
		r.handleAction(c.playerID, c.data)
	case "window_timeout":
		if r.Phase == PhaseWindow && c.seq == r.windowSeq {
			r.resolveWindow(false, nil)
		}
	case "inspect":
		if c.fn != nil {
			c.fn(r)
		}
		if c.done != nil {
			close(c.done)
		}
	}
}

// --- helpers ---

func (r *Room) playerByID(id string) *Player {
	for _, p := range r.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (r *Room) personaHolder(id string) *Player {
	for _, p := range r.Players {
		if p.Alive && p.Persona.ID == id {
			return p
		}
	}
	return nil
}

func (r *Room) president() *Player {
	if r.presidentIdx < 0 || r.presidentIdx >= len(r.Players) {
		return nil
	}
	return r.Players[r.presidentIdx]
}

func (r *Room) chancellor() *Player { return r.playerByID(r.ChancellorID) }

func (r *Room) livingCount() int {
	n := 0
	for _, p := range r.Players {
		if p.Alive {
			n++
		}
	}
	return n
}

// nextPresidentIdx returns the seat index of the next living player from `from`
// in the current direction.
func (r *Room) nextPresidentIdx(from int) int {
	n := len(r.Players)
	for i := 1; i <= n; i++ {
		idx := ((from+r.direction*i)%n + n) % n
		if r.Players[idx].Alive {
			return idx
		}
	}
	return from
}

// --- command submission API used by the server package ---

func (r *Room) Submit(c command) { r.cmds <- c }

// DoSync runs fn inside the room goroutine and waits for it to finish. Safe way
// to read/inspect state from outside without races. Used by tests.
func (r *Room) DoSync(fn func(*Room)) {
	done := make(chan struct{})
	r.cmds <- command{kind: "inspect", fn: fn, done: done}
	<-done
}

func (r *Room) SubmitJoin(playerID, name string) *Player {
	reply := make(chan *Player, 1)
	r.cmds <- command{kind: "join", playerID: playerID, name: name, reply: reply}
	return <-reply
}

func (r *Room) SubmitConnect(playerID string, conn *ws.Conn) {
	r.cmds <- command{kind: "connect", playerID: playerID, conn: conn}
}

func (r *Room) SubmitClosed(playerID string, conn *ws.Conn) {
	r.cmds <- command{kind: "ws_closed", playerID: playerID, conn: conn}
}

func (r *Room) SubmitWS(playerID string, data map[string]string) {
	action := data["action"]
	switch action {
	case "setname":
		r.cmds <- command{kind: "setname", playerID: playerID, name: data["name"]}
	case "start":
		r.cmds <- command{kind: "start", playerID: playerID}
	default:
		r.cmds <- command{kind: "action", playerID: playerID, data: data}
	}
}
