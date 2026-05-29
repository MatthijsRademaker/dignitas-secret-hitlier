package game

import (
	"fmt"
	"testing"
	"time"
)

// snapshot of the fields the bot needs to decide its next move.
type snap struct {
	phase        Phase
	presID       string
	chancellorID string
	windowFor    string
	windowKind   string
	pendingExec  ExecAction
	presDrawN    int
	chanN        int
	nominee      string
	players      []pp
	winner       Team
}
type pp struct {
	id    string
	alive bool
	voted bool
}

func (r *Room) snapshot() snap {
	s := snap{
		phase:        r.Phase,
		chancellorID: r.ChancellorID,
		windowFor:    r.windowForID,
		windowKind:   r.windowKind,
		pendingExec:  r.pendingExec,
		presDrawN:    len(r.presDraw),
		chanN:        len(r.chanCards),
		winner:       r.Winner,
	}
	if pr := r.president(); pr != nil {
		s.presID = pr.ID
		for _, p := range r.Players {
			if r.eligibleChancellor(p) {
				s.nominee = p.ID
				break
			}
		}
	}
	for _, p := range r.Players {
		s.players = append(s.players, pp{p.ID, p.Alive, p.Voted})
	}
	return s
}

func firstLivingOther(s snap, not string) string {
	for _, p := range s.players {
		if p.alive && p.id != not {
			return p.id
		}
	}
	return ""
}

func TestFullGameReachesEnd(t *testing.T) {
	windowSeconds = 20 * time.Millisecond // keep timed windows snappy
	defer func() { windowSeconds = 10 * time.Second }()

	for trial := 0; trial < 60; trial++ {
		n := 5 + trial%6 // cycle 5..10
		hub := NewHub()
		room := hub.CreateRoom()
		ids := []string{}
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("p%d", i)
			ids = append(ids, id)
			if room.SubmitJoin(id, fmt.Sprintf("Player %d", i)) == nil {
				t.Fatalf("join failed for %s", id)
			}
		}
		room.SubmitWS(ids[0], map[string]string{"action": "start"})

		ended := false
		for step := 0; step < 4000; step++ {
			var s snap
			room.DoSync(func(rr *Room) { s = rr.snapshot() })

			if s.phase == PhaseGameOver {
				if s.winner != TeamLiberal && s.winner != TeamFascist {
					t.Fatalf("game over with no winner")
				}
				ended = true
				break
			}

			switch s.phase {
			case PhaseWindow:
				// Let the holder skip; non-holders never get the window.
				if s.windowFor != "" {
					room.SubmitWS(s.windowFor, map[string]string{"action": "window_skip"})
				} else {
					time.Sleep(2 * time.Millisecond)
				}
			case PhaseNomination:
				room.SubmitWS(s.presID, map[string]string{"action": "nominate", "target": s.nominee})
			case PhaseVoting:
				for _, p := range s.players {
					if p.alive && !p.voted {
						room.SubmitWS(p.id, map[string]string{"action": "vote", "vote": "ja"})
					}
				}
			case PhaseLegPresident:
				room.SubmitWS(s.presID, map[string]string{"action": "discard", "idx": "0"})
			case PhaseLegChancellor:
				room.SubmitWS(s.chancellorID, map[string]string{"action": "enact", "idx": "0"})
			case PhaseExecAction:
				room.SubmitWS(s.presID, map[string]string{"action": "exec_target", "target": firstLivingOther(s, s.presID)})
			default:
				time.Sleep(2 * time.Millisecond)
			}
			// tiny yield so timed windows can fire when nobody acts
			if s.phase == PhaseWindow {
				time.Sleep(time.Millisecond)
			}
		}
		if !ended {
			t.Fatalf("trial %d: game did not reach an end within step budget", trial)
		}
	}
}
