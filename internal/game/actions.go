package game

import "strconv"

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

func removeIdx(cards []PolicyCard, i int) []PolicyCard {
	out := make([]PolicyCard, 0, len(cards)-1)
	for j, c := range cards {
		if j != i {
			out = append(out, c)
		}
	}
	return out
}

// handleAction is the single entry point for all in-game player actions.
func (r *Room) handleAction(playerID string, data map[string]string) {
	p := r.playerByID(playerID)
	if p == nil || r.Phase == PhaseLobby || r.Phase == PhaseGameOver {
		return
	}
	action := data["action"]

	// Anytime abilities and inbox replies are allowed in any active phase and
	// never pause the game.
	switch action {
	case "scan":
		r.actScan(p, data)
		return
	case "prompt_send":
		r.actPromptSend(p, data)
		return
	case "prompt_answer":
		r.actPromptAnswer(p, data)
		return
	case "sidechannel_send":
		r.actSideSend(p, data)
		return
	case "sidechannel_reply":
		r.actSideReply(p, data)
		return
	case "clam_arm":
		if p.Persona.ID == POyster && !p.AbilityUsed && !p.ClamArmed {
			p.ClamArmed = true
		}
		r.broadcast()
		return
	case "dismiss_private":
		p.Private = nil
		r.broadcast()
		return
	}

	// Reaction-window activation / skip.
	if r.Phase == PhaseWindow {
		if p.ID == r.windowForID {
			switch action {
			case "window_activate":
				r.resolveWindow(true, data)
			case "window_skip":
				r.resolveWindow(false, nil)
			}
		}
		return
	}

	pres := r.president()
	switch r.Phase {
	case PhaseNomination:
		if action == "nominate" && pres != nil && p.ID == pres.ID {
			if t := r.playerByID(data["target"]); t != nil && r.eligibleChancellor(t) {
				r.ChancellorID = t.ID
				r.NomineeName = t.Name
				r.beginVoting()
			}
		}
	case PhaseVoting:
		if action == "vote" && p.Alive && !p.Voted {
			if v := data["vote"]; v == "ja" || v == "nein" {
				p.Vote = v
				p.Voted = true
				if r.allVoted() {
					r.stepPitchWindow()
				} else {
					r.broadcast()
				}
			}
		}
	case PhaseLegPresident:
		if action == "discard" && pres != nil && p.ID == pres.ID {
			idx := atoi(data["idx"])
			if idx >= 0 && idx < len(r.presDraw) {
				r.discard = append(r.discard, r.presDraw[idx])
				r.chanCards = removeIdx(r.presDraw, idx)
				r.presDraw = nil
				r.Phase = PhaseLegChancellor
				r.broadcast()
			}
		}
	case PhaseLegChancellor:
		if action == "enact" && p.ID == r.ChancellorID {
			idx := atoi(data["idx"])
			if idx >= 0 && idx < len(r.chanCards) && len(r.chanCards) == 2 {
				chosen := r.chanCards[idx]
				other := r.chanCards[1-idx]
				r.chanCards = []PolicyCard{chosen, other}
				if h := r.windowEligible("preenact"); h != nil {
					r.armWindow("preenact", h)
					return
				}
				r.afterPreEnact(false)
			}
		}
	case PhaseExecAction:
		if action == "exec_target" && pres != nil && p.ID == pres.ID {
			t := r.playerByID(data["target"])
			if t != nil && t.Alive && t.ID != p.ID {
				switch r.pendingExec {
				case ExecInvestigate:
					r.doInvestigate(t.ID)
				case ExecExecute:
					r.doExecuteTarget(t.ID)
				}
			}
		}
	}
}

// ---------- Anytime abilities ----------

func (r *Room) actScan(p *Player, data map[string]string) {
	if p.Persona.ID != PEcho || p.AbilityUsed || !p.Alive {
		return
	}
	t := r.playerByID(data["target"])
	if t == nil || t.ID == p.ID {
		return
	}
	res := r.probeResult(t)
	p.AbilityUsed = true
	r.addPrivate(p, "Scan — "+t.Name+": "+res, "secret")
	r.broadcast()
}

func (r *Room) actPromptSend(p *Player, data map[string]string) {
	if p.Persona.ID != PChatbot || p.AbilityUsed || !p.Alive {
		return
	}
	t := r.playerByID(data["target"])
	q := data["question"]
	if t == nil || t.ID == p.ID || !t.Alive || q == "" {
		return
	}
	p.AbilityUsed = true
	t.Inbox = &Inbox{Kind: "prompt", FromID: p.ID, FromName: p.Name, Question: q}
	r.broadcast()
}

func (r *Room) actPromptAnswer(p *Player, data map[string]string) {
	if p.Inbox == nil || p.Inbox.Kind != "prompt" {
		return
	}
	ans := data["answer"]
	from := r.playerByID(p.Inbox.FromID)
	if p.Persona.ID == POyster && ans == "refuse" {
		p.AbilityUsed = true
		r.addPrivate(from, "Prompt — "+p.Name+" refused to answer (clammed up).", "warn")
	} else {
		if ans != "yes" && ans != "no" {
			ans = "no"
		}
		r.addPrivate(from, "Prompt — "+p.Name+" answered: "+ans, "secret")
	}
	p.Inbox = nil
	r.broadcast()
}

func (r *Room) actSideSend(p *Player, data map[string]string) {
	if p.Persona.ID != PNewcomer || p.AbilityUsed || !p.Alive {
		return
	}
	t := r.playerByID(data["target"])
	msg := data["message"]
	if t == nil || t.ID == p.ID || !t.Alive || msg == "" {
		return
	}
	p.AbilityUsed = true
	t.Inbox = &Inbox{Kind: "sidechannel", FromID: p.ID, FromName: p.Name, Message: msg}
	r.broadcast()
}

func (r *Room) actSideReply(p *Player, data map[string]string) {
	if p.Inbox == nil || p.Inbox.Kind != "sidechannel" {
		return
	}
	from := r.playerByID(p.Inbox.FromID)
	reply := data["message"]
	if reply != "" {
		r.addPrivate(from, "Side Channel — "+p.Name+" replied: "+reply, "secret")
	}
	p.Inbox = nil
	r.broadcast()
}
