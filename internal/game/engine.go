package game

import (
	"fmt"
	"math/rand"
	"time"
)

var windowSeconds = 10 * time.Second

// ---------- Game start ----------

func (r *Room) startGame() {
	n := len(r.Players)
	lib, fasc := roleDistribution(n)

	roles := make([]Role, 0, n)
	for i := 0; i < lib; i++ {
		roles = append(roles, RoleLiberal)
	}
	for i := 0; i < fasc; i++ {
		roles = append(roles, RoleFascist)
	}
	roles = append(roles, RoleHitler)
	rand.Shuffle(len(roles), func(i, j int) { roles[i], roles[j] = roles[j], roles[i] })

	// Pick N distinct personas.
	pool := make([]Persona, len(Personas))
	copy(pool, Personas)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	chosen := pool[:n]

	for i, p := range r.Players {
		p.Role = roles[i]
		p.Persona = chosen[i]
		p.Alive = true
		p.AbilityUsed = false
		p.SecondWindUsed = false
		p.ClamArmed = false
		p.Private = nil
		p.Inbox = nil
	}

	// Policy deck: 6 Liberal, 11 Fascist.
	r.deck = nil
	for i := 0; i < 6; i++ {
		r.deck = append(r.deck, PolicyLiberal)
	}
	for i := 0; i < 11; i++ {
		r.deck = append(r.deck, PolicyFascist)
	}
	r.shuffleDeck()
	r.discard = nil

	r.LibTrack, r.FascTrack, r.Tracker = 0, 0, 0
	r.direction = 1
	r.lastElectedPresidentID, r.lastElectedChancellorID = "", ""
	r.presidentIdx = rand.Intn(n)
	r.Started = true

	r.stepStartTurn()
}

// ---------- Deck helpers ----------

func (r *Room) shuffleDeck() {
	rand.Shuffle(len(r.deck), func(i, j int) { r.deck[i], r.deck[j] = r.deck[j], r.deck[i] })
}

func (r *Room) ensureDeck(min int) {
	if len(r.deck) < min {
		r.deck = append(r.deck, r.discard...)
		r.discard = nil
		r.shuffleDeck()
	}
}

// drawTop pops one card from the top (end) of the deck.
func (r *Room) drawTop() PolicyCard {
	c := r.deck[len(r.deck)-1]
	r.deck = r.deck[:len(r.deck)-1]
	return c
}

// top3 returns up to the next 3 cards in draw order without removing them.
func (r *Room) top3() []PolicyCard {
	out := []PolicyCard{}
	for i := 0; i < 3 && i < len(r.deck); i++ {
		out = append(out, r.deck[len(r.deck)-1-i])
	}
	return out
}

// ---------- Turn flow ----------

func (r *Room) stepStartTurn() {
	r.Phase = PhaseStartTurn
	r.ChancellorID = ""
	r.NomineeName = ""
	r.presDraw = nil
	r.chanCards = nil
	pres := r.president()
	if pres != nil {
		r.Banner = pres.Name + " is President."
	}
	// Window 1: pre-nomination (Roadworks).
	if h := r.windowEligible("prenom"); h != nil {
		r.armWindow("prenom", h)
		return
	}
	r.beginNomination()
}

func (r *Room) beginNomination() {
	r.Phase = PhaseNomination
	r.broadcast()
}

// eligibleChancellor reports whether p may be nominated by the current president.
func (r *Room) eligibleChancellor(p *Player) bool {
	if !p.Alive {
		return false
	}
	if p.ID == r.president().ID {
		return false
	}
	if p.ID == r.lastElectedChancellorID {
		return false
	}
	if len(r.Players) >= 6 && p.ID == r.lastElectedPresidentID {
		return false
	}
	return true
}

func (r *Room) beginVoting() {
	for _, p := range r.Players {
		p.Vote = ""
		p.Voted = false
	}
	r.showVotes = false
	r.lastVoteRes = ""
	r.lastVotes = map[string]string{}
	r.Phase = PhaseVoting
	r.broadcast()
}

func (r *Room) allVoted() bool {
	for _, p := range r.Players {
		if p.Alive && !p.Voted {
			return false
		}
	}
	return true
}

func (r *Room) stepPitchWindow() {
	// Window 2: Pitch flips a vote after all votes are in, before reveal.
	if h := r.windowEligible("pitch"); h != nil {
		r.armWindow("pitch", h)
		return
	}
	r.revealVote()
}

func (r *Room) revealVote() {
	r.showVotes = true
	ja, nein := 0, 0
	for _, p := range r.Players {
		if !p.Alive {
			continue
		}
		r.lastVotes[p.ID] = p.Vote
		if p.Vote == "ja" {
			ja++
		} else {
			nein++
		}
	}
	if ja > nein {
		r.lastVoteRes = "passed"
		r.lastElectedPresidentID = r.president().ID
		r.lastElectedChancellorID = r.ChancellorID
		r.Tracker = 0
		// Hitler chancellor win.
		if r.FascTrack >= 3 {
			if c := r.chancellor(); c != nil && c.Role == RoleHitler {
				r.gameOver(TeamFascist, "Hitler was elected Chancellor with 3+ Fascist policies enacted.")
				return
			}
		}
		r.Banner = "Election passed."
		r.stepPreLegStylist()
		return
	}
	r.lastVoteRes = "failed"
	r.Banner = "Election failed."
	// Window 3: post-failed-vote (Goose re-vote).
	if h := r.windowEligible("postfail"); h != nil {
		r.armWindow("postfail", h)
		return
	}
	r.failOrBlockAdvance()
}

// failOrBlockAdvance advances the election tracker and triggers chaos at 3.
func (r *Room) failOrBlockAdvance() {
	r.Tracker++
	if r.Tracker >= 3 {
		r.doChaos()
		return
	}
	r.finishTurn()
}

func (r *Room) doChaos() {
	r.ensureDeck(1)
	card := r.drawTop()
	r.placePolicy(card)
	r.lastEnacted = card
	r.lastEnactedChaos = true
	r.Tracker = 0
	r.lastElectedPresidentID, r.lastElectedChancellorID = "", ""
	r.Banner = "Three failed elections: chaos policy enacted (" + string(card) + ")."
	if r.checkPolicyWin() {
		return
	}
	// Window 4: post-chaos (Duckling rollback).
	if h := r.windowEligible("chaos"); h != nil {
		r.armWindow("chaos", h)
		return
	}
	r.finishTurn()
}

func (r *Room) stepPreLegStylist() {
	// Window 5a: Stylist reshuffle.
	if h := r.windowEligible("preleg_stylist"); h != nil {
		r.armWindow("preleg_stylist", h)
		return
	}
	r.stepPreLegGamemaster()
}

func (r *Room) stepPreLegGamemaster() {
	// Window 5b: Gamemaster foresight.
	if h := r.windowEligible("preleg_gm"); h != nil {
		r.armWindow("preleg_gm", h)
		return
	}
	r.beginLegislation()
}

func (r *Room) beginLegislation() {
	r.ensureDeck(3)
	r.presDraw = []PolicyCard{r.drawTop(), r.drawTop(), r.drawTop()}
	r.Phase = PhaseLegPresident
	r.Banner = r.president().Name + " is legislating."
	r.broadcast()
}

func (r *Room) placePolicy(c PolicyCard) {
	if c == PolicyLiberal {
		r.LibTrack++
	} else {
		r.FascTrack++
	}
}

func (r *Room) enactChosen(c PolicyCard) {
	r.placePolicy(c)
	r.lastEnacted = c
	r.lastEnactedChaos = false
	r.Banner = string(c) + " policy enacted."
	if r.checkPolicyWin() {
		return
	}
	// Window 7: post-policy (Duckling rollback).
	if h := r.windowEligible("postpolicy"); h != nil {
		r.armWindow("postpolicy", h)
		return
	}
	r.proceedAfterEnact()
}

func (r *Room) proceedAfterEnact() {
	if r.lastEnacted == PolicyFascist {
		act := execActionFor(len(r.Players), r.FascTrack)
		if act != ExecNone {
			r.startExec(act)
			return
		}
	}
	r.finishTurn()
}

func (r *Room) rollbackLastPolicy() {
	if r.lastEnacted == PolicyLiberal && r.LibTrack > 0 {
		r.LibTrack--
	} else if r.lastEnacted == PolicyFascist && r.FascTrack > 0 {
		r.FascTrack--
	}
	r.discard = append(r.discard, r.lastEnacted)
}

// ---------- Executive actions ----------

func (r *Room) startExec(act ExecAction) {
	r.pendingExec = act
	if act == ExecPeek {
		cards := r.top3()
		txt := "Policy Peek (top of deck): "
		for i, c := range cards {
			if i > 0 {
				txt += ", "
			}
			txt += string(c)
		}
		r.addPrivate(r.president(), txt, "secret")
		r.Banner = r.president().Name + " peeked at the deck."
		r.finishTurn()
		return
	}
	r.Phase = PhaseExecAction
	r.broadcast()
}

// probeResult returns what an investigator sees for a target, applying
// Traveller (flip), Pitch (jargon), and Oyster (refuse) effects.
func (r *Room) probeResult(target *Player) string {
	if target.Persona.ID == POyster && target.ClamArmed {
		target.ClamArmed = false
		target.AbilityUsed = true
		return "REFUSED (the Oyster clammed up)"
	}
	if target.Persona.ID == PPitch {
		return "inconclusive — only corporate jargon"
	}
	team := target.Role.Team()
	if target.Persona.ID == PTraveller {
		if team == TeamLiberal {
			team = TeamFascist
		} else {
			team = TeamLiberal
		}
	}
	return string(team)
}

func (r *Room) doInvestigate(targetID string) {
	pres := r.president()
	target := r.playerByID(targetID)
	if target == nil {
		return
	}
	res := r.probeResult(target)
	r.addPrivate(pres, "Investigation — "+target.Name+": "+res, "secret")
	r.lastInvestID = target.ID
	r.lastInvestByID = pres.ID
	r.Banner = pres.Name + " investigated " + target.Name + "."
	r.stepPostExec()
}

func (r *Room) doExecuteTarget(targetID string) {
	r.execTargetID = targetID
	// Window 8: pre-execution (Survivor bunker).
	if h := r.windowEligible("preexec"); h != nil {
		r.armWindow("preexec", h)
		return
	}
	r.execResolve()
}

func (r *Room) execResolve() {
	target := r.playerByID(r.execTargetID)
	if target == nil {
		r.finishTurn()
		return
	}
	switch {
	case r.protectedID == target.ID:
		r.protectedID = ""
		r.Banner = target.Name + " was protected by the Bunker and survives."
	case target.Persona.ID == PMarathoner && !target.SecondWindUsed:
		target.SecondWindUsed = true
		r.Banner = target.Name + " was targeted but survived. (Second Wind?)"
	default:
		target.Alive = false
		r.Banner = fmt.Sprintf("%s was executed. They were %s.", target.Name, target.Role)
		if target.Role == RoleHitler {
			r.gameOver(TeamLiberal, "Hitler ("+target.Name+") was executed.")
			return
		}
	}
	r.protectedID = ""
	r.stepPostExec()
}

func (r *Room) stepPostExec() {
	// Window 9: post-executive-action (Duckling rollback).
	if h := r.windowEligible("postexec"); h != nil {
		r.armWindow("postexec", h)
		return
	}
	r.finishTurn()
}

// ---------- End of turn ----------

func (r *Room) finishTurn() {
	if r.Phase == PhaseGameOver {
		return
	}
	// Window 10: end of turn (Stylist reverse order).
	if h := r.windowEligible("endturn"); h != nil {
		r.armWindow("endturn", h)
		return
	}
	r.advancePresident()
}

func (r *Room) advancePresident() {
	if r.livingCount() < 1 {
		return
	}
	r.presidentIdx = r.nextPresidentIdx(r.presidentIdx)
	r.stepStartTurn()
}

// ---------- Win conditions ----------

func (r *Room) checkPolicyWin() bool {
	if r.LibTrack >= 5 {
		r.gameOver(TeamLiberal, "Five Liberal policies were enacted.")
		return true
	}
	if r.FascTrack >= 6 {
		r.gameOver(TeamFascist, "Six Fascist policies were enacted.")
		return true
	}
	return false
}

func (r *Room) gameOver(team Team, reason string) {
	r.Winner = team
	r.WinReason = reason
	r.Phase = PhaseGameOver
	r.broadcast()
}

// ---------- Reaction windows ----------

var windowPersonaID = map[string]string{
	"prenom":         PRenovation,
	"pitch":          PPitch,
	"postfail":       PGoose,
	"chaos":          PDuckling,
	"preleg_stylist": PStylist,
	"preleg_gm":      PGamemaster,
	"preenact":       PGoose,
	"postpolicy":     PDuckling,
	"preexec":        PSurvivor,
	"postexec":       PDuckling,
	"endturn":        PStylist,
}

// windowEligible returns the living holder of the relevant persona if they have
// an unused ability, else nil (so the window is skipped).
func (r *Room) windowEligible(kind string) *Player {
	pid := windowPersonaID[kind]
	h := r.personaHolder(pid)
	if h == nil || h.AbilityUsed {
		return nil
	}
	return h
}

func (r *Room) armWindow(kind string, holder *Player) {
	r.Phase = PhaseWindow
	r.windowKind = kind
	r.windowForID = holder.ID
	r.windowSeq++
	seq := r.windowSeq
	r.windowDeadline = time.Now().Add(windowSeconds)
	r.broadcast()
	time.AfterFunc(windowSeconds, func() {
		r.cmds <- command{kind: "window_timeout", seq: seq}
	})
}

// resolveWindow ends the current window (by timeout, skip, or activation) and
// dispatches to the per-window continuation.
func (r *Room) resolveWindow(activated bool, data map[string]string) {
	kind := r.windowKind
	r.windowSeq++ // invalidate any pending timer
	r.windowKind = ""
	r.windowForID = ""

	switch kind {
	case "prenom":
		r.afterPreNom(activated)
	case "pitch":
		r.afterPitch(activated, data)
	case "postfail":
		r.afterPostfail(activated)
	case "chaos":
		r.afterChaos(activated)
	case "preleg_stylist":
		r.afterPreLegStylist(activated)
	case "preleg_gm":
		r.afterPreLegGamemaster(activated)
	case "preenact":
		r.afterPreEnact(activated)
	case "postpolicy":
		r.afterPostPolicy(activated)
	case "preexec":
		r.afterPreExec(activated, data)
	case "postexec":
		r.afterPostExec(activated)
	case "endturn":
		r.afterEndTurn(activated)
	}
}

func (r *Room) markUsed(personaID string) {
	if h := r.personaHolder(personaID); h != nil {
		h.AbilityUsed = true
	}
}

func (r *Room) afterPreNom(act bool) {
	if act {
		r.markUsed(PRenovation)
		r.Banner = "Roadworks: this election was blocked."
		r.failOrBlockAdvance()
		return
	}
	r.beginNomination()
}

func (r *Room) afterPitch(act bool, data map[string]string) {
	if act {
		if t := r.playerByID(data["target"]); t != nil && t.Alive {
			if t.Vote == "ja" {
				t.Vote = "nein"
			} else {
				t.Vote = "ja"
			}
		}
		r.markUsed(PPitch)
	}
	r.revealVote()
}

func (r *Room) afterPostfail(act bool) {
	if act {
		r.markUsed(PGoose)
		r.Banner = "Override: a re-vote was forced."
		r.beginVoting()
		return
	}
	r.failOrBlockAdvance()
}

func (r *Room) afterChaos(act bool) {
	if act {
		r.markUsed(PDuckling)
		r.rollbackLastPolicy()
		r.Banner = "Rollback: the chaos policy was undone."
	}
	r.finishTurn()
}

func (r *Room) afterPreLegStylist(act bool) {
	if act {
		r.markUsed(PStylist)
		r.shuffleDeck()
		r.Banner = "Reflow: the policy deck was reshuffled."
	}
	r.stepPreLegGamemaster()
}

func (r *Room) afterPreLegGamemaster(act bool) {
	if act {
		r.markUsed(PGamemaster)
		gm := r.personaHolder(PGamemaster)
		cards := r.top3()
		txt := "Foresight (top of deck): "
		for i, c := range cards {
			if i > 0 {
				txt += ", "
			}
			txt += string(c)
		}
		r.addPrivate(gm, txt, "secret")
	}
	r.beginLegislation()
}

func (r *Room) afterPreEnact(act bool) {
	if act {
		r.markUsed(PGoose)
		// veto: discard both remaining cards, tracker advances.
		r.discard = append(r.discard, r.chanCards...)
		r.chanCards = nil
		r.Banner = "Override: the policy was vetoed."
		r.failOrBlockAdvance()
		return
	}
	// not vetoed: enact the card the chancellor chose (stored in chanCards[0]).
	chosen := r.chanCards[0]
	r.discard = append(r.discard, r.chanCards[1:]...)
	r.chanCards = nil
	r.enactChosen(chosen)
}

func (r *Room) afterPostPolicy(act bool) {
	if act {
		r.markUsed(PDuckling)
		r.rollbackLastPolicy()
		r.Banner = "Rollback: the enacted policy was undone."
		r.finishTurn()
		return
	}
	r.proceedAfterEnact()
}

func (r *Room) afterPreExec(act bool, data map[string]string) {
	if act {
		r.markUsed(PSurvivor)
		r.protectedID = data["target"]
		if t := r.playerByID(r.protectedID); t != nil {
			r.Banner = "Bunker: " + t.Name + " is protected this round."
		}
	}
	r.execResolve()
}

func (r *Room) afterPostExec(act bool) {
	if act {
		r.markUsed(PDuckling)
		if r.pendingExec == ExecInvestigate {
			if pres := r.playerByID(r.lastInvestByID); pres != nil {
				r.addPrivate(pres, "Rollback: your last investigation result is REDACTED.", "warn")
			}
		} else if r.pendingExec == ExecExecute {
			if t := r.playerByID(r.execTargetID); t != nil && !t.Alive {
				t.Alive = true
				r.Banner = "Rollback: " + t.Name + " was revived."
			}
		}
	}
	r.finishTurn()
}

func (r *Room) afterEndTurn(act bool) {
	if act {
		r.markUsed(PStylist)
		r.direction = -r.direction
		r.Banner = "Reflow: turn order reversed."
	}
	r.advancePresident()
}

// ---------- Private notes ----------

func (r *Room) addPrivate(p *Player, text, kind string) {
	if p == nil {
		return
	}
	p.Private = append(p.Private, PrivateNote{Text: text, Kind: kind})
}
