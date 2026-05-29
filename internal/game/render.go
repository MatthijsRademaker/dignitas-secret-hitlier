package game

import (
	"fmt"
	"html"
	"strings"
)

func esc(s string) string { return html.EscapeString(s) }

// broadcast renders the #app container for every connected player and pushes it
// over their WebSocket. Called only from the room goroutine, so it is safe.
func (r *Room) broadcast() {
	for _, p := range r.Players {
		if p.Conn != nil {
			_ = p.Conn.WriteText(r.renderApp(p))
		}
	}
}

func (r *Room) renderTo(p *Player) {
	if p.Conn != nil {
		_ = p.Conn.WriteText(r.renderApp(p))
	}
}

// RenderPage returns the full HTML document for an HTTP page load.
func (r *Room) RenderPage(p *Player) string {
	return `<!doctype html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1, maximum-scale=1">` +
		`<title>Secret Personas</title>` +
		`<link rel="stylesheet" href="/static/style.css">` +
		`<script src="/static/htmx.min.js"></script>` +
		`<script src="/static/ws.js"></script></head><body>` +
		`<div id="conn" class="conn">connecting…</div>` +
		`<div hx-ext="ws" ws-connect="/room/` + r.ID + `/ws">` +
		r.renderApp(p) +
		`</div>` +
		`<script>
		document.body.addEventListener('htmx:wsOpen', function(){var c=document.getElementById('conn');if(c){c.textContent='connected';c.className='conn ok';}});
		document.body.addEventListener('htmx:wsClose', function(){var c=document.getElementById('conn');if(c){c.textContent='reconnecting…';c.className='conn bad';}});
		</script>` +
		`</body></html>`
}

func (r *Room) renderApp(me *Player) string {
	var b strings.Builder
	b.WriteString(`<div id="app">`)

	switch {
	case r.Phase == PhaseLobby:
		r.renderLobby(&b, me)
	case r.Phase == PhaseGameOver:
		r.renderGameOver(&b, me)
	default:
		r.renderGame(&b, me)
	}

	b.WriteString(`</div>`)
	return b.String()
}

// ---------- Lobby ----------

func (r *Room) renderLobby(b *strings.Builder, me *Player) {
	b.WriteString(`<header class="hdr"><h1>Secret Personas</h1><p class="sub">Lobby</p></header>`)
	b.WriteString(`<section class="card"><h2>Join link</h2>`)
	b.WriteString(`<p class="muted">Share this page's URL (room <code>` + esc(r.ID) + `</code>) with everyone. Open it on each phone.</p></section>`)

	// Name form.
	b.WriteString(`<section class="card"><h2>Your name</h2>`)
	b.WriteString(`<form ws-send class="row">`)
	b.WriteString(`<input type="hidden" name="action" value="setname">`)
	b.WriteString(`<input class="txt" name="name" maxlength="20" placeholder="Type your name" value="` + esc(me.Name) + `">`)
	b.WriteString(`<button class="btn" type="submit">Save</button></form></section>`)

	// Player list.
	b.WriteString(fmt.Sprintf(`<section class="card"><h2>Players (%d / 5–10)</h2><ul class="players">`, len(r.Players)))
	for _, p := range r.Players {
		tag := ""
		if p.ID == r.HostID {
			tag = ` <span class="pill">host</span>`
		}
		you := ""
		if p.ID == me.ID {
			you = ` <span class="pill you">you</span>`
		}
		off := ""
		if p.Conn == nil {
			off = ` <span class="pill off">offline</span>`
		}
		name := p.Name
		if name == "" {
			name = "(unnamed)"
		}
		b.WriteString(`<li>` + esc(name) + tag + you + off + `</li>`)
	}
	b.WriteString(`</ul></section>`)

	// Host start control.
	if me.ID == r.HostID {
		n := len(r.Players)
		if n >= 5 && n <= 10 {
			b.WriteString(`<form ws-send><input type="hidden" name="action" value="start">`)
			b.WriteString(`<button class="btn big go" type="submit">Start game</button></form>`)
		} else {
			b.WriteString(`<button class="btn big" disabled>Need 5–10 players (have ` + fmt.Sprint(n) + `)</button>`)
		}
	} else {
		b.WriteString(`<p class="muted">Waiting for the host to start…</p>`)
	}
}

// ---------- Game ----------

func (r *Room) renderGame(b *strings.Builder, me *Player) {
	if r.Banner != "" {
		b.WriteString(`<div class="banner">` + esc(r.Banner) + `</div>`)
	}
	r.renderIdentity(b, me)
	r.renderTracks(b)
	r.renderTurnInfo(b)
	r.renderActionArea(b, me)
	r.renderPlayers(b, me)
	r.renderPrivate(b, me)
	r.renderInbox(b, me)
	r.renderAnytime(b, me)
}

func roleClass(role Role) string {
	if role == RoleLiberal {
		return "lib"
	}
	return "fasc"
}

func (r *Room) renderIdentity(b *strings.Builder, me *Player) {
	used := "available"
	usedCls := "ok"
	if me.AbilityUsed {
		used = "used"
		usedCls = "spent"
	}
	b.WriteString(`<section class="card identity ` + roleClass(me.Role) + `">`)
	b.WriteString(`<div class="role">` + esc(string(me.Role)) + `</div>`)
	b.WriteString(`<div class="persona">` + esc(me.Persona.Name) + ` <span class="muted">(` + esc(me.Persona.Person) + `)</span></div>`)
	b.WriteString(`<div class="ability"><b>` + esc(me.Persona.Ability) + `</b> — ` + esc(me.Persona.Desc) + `</div>`)
	b.WriteString(`<div class="abil-status ` + usedCls + `">Ability: ` + used + `</div>`)
	if !me.Alive {
		b.WriteString(`<div class="dead-note">You are dead. You observe but cannot act.</div>`)
	}
	b.WriteString(`</section>`)

	// Fascist knowledge.
	known := r.fascistKnowledge(me)
	if known != "" {
		b.WriteString(`<section class="card know"><h2>Fascist intel</h2>` + known + `</section>`)
	}
}

func (r *Room) fascistKnowledge(me *Player) string {
	if me.Role == RoleLiberal {
		return ""
	}
	n := len(r.Players)
	var parts []string
	if me.Role == RoleFascist {
		for _, p := range r.Players {
			if p.ID == me.ID {
				continue
			}
			if p.Role == RoleFascist {
				parts = append(parts, esc(p.Name)+" — Fascist")
			} else if p.Role == RoleHitler {
				parts = append(parts, esc(p.Name)+" — Hitler")
			}
		}
	} else if me.Role == RoleHitler {
		if n <= 6 {
			for _, p := range r.Players {
				if p.Role == RoleFascist {
					parts = append(parts, esc(p.Name)+" — Fascist")
				}
			}
		} else {
			return `<p class="muted">You are Hitler. You do not know your Fascists (7+ players).</p>`
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return `<ul class="intel"><li>` + strings.Join(parts, `</li><li>`) + `</li></ul>`
}

func (r *Room) renderTracks(b *strings.Builder) {
	n := len(r.Players)
	b.WriteString(`<section class="card tracks">`)
	// Liberal track (5).
	b.WriteString(`<div class="track lib"><span class="tlabel">Liberal</span><div class="slots">`)
	for i := 1; i <= 5; i++ {
		fill := ""
		if i <= r.LibTrack {
			fill = " on"
		}
		b.WriteString(`<span class="slot` + fill + `"></span>`)
	}
	b.WriteString(`</div></div>`)
	// Fascist track (6) with power markers.
	b.WriteString(`<div class="track fasc"><span class="tlabel">Fascist</span><div class="slots">`)
	for i := 1; i <= 6; i++ {
		fill := ""
		if i <= r.FascTrack {
			fill = " on"
		}
		mark := ""
		switch execActionFor(n, i) {
		case ExecInvestigate:
			mark = "🔍"
		case ExecPeek:
			mark = "👁"
		case ExecExecute:
			mark = "💀"
		}
		b.WriteString(`<span class="slot` + fill + `"><i class="pw">` + mark + `</i></span>`)
	}
	b.WriteString(`</div></div>`)
	// Election tracker.
	warn := ""
	if r.Tracker >= 2 {
		warn = " warn"
	}
	b.WriteString(`<div class="track tracker` + warn + `"><span class="tlabel">Failed elections</span><div class="slots">`)
	for i := 1; i <= 3; i++ {
		fill := ""
		if i <= r.Tracker {
			fill = " on"
		}
		b.WriteString(`<span class="slot dot` + fill + `"></span>`)
	}
	b.WriteString(`</div></div>`)
	if r.Tracker >= 2 {
		b.WriteString(`<p class="warntext">One more failed election triggers a chaos policy.</p>`)
	}
	b.WriteString(`</section>`)
}

func (r *Room) renderTurnInfo(b *strings.Builder) {
	pres := r.president()
	dir := "→ clockwise"
	if r.direction < 0 {
		dir = "← counter-clockwise"
	}
	b.WriteString(`<section class="card turn">`)
	if pres != nil {
		b.WriteString(`<div>President: <b>` + esc(pres.Name) + `</b></div>`)
	}
	if r.NomineeName != "" {
		b.WriteString(`<div>Chancellor nominee: <b>` + esc(r.NomineeName) + `</b></div>`)
	}
	b.WriteString(`<div class="muted">Order: ` + dir + `</div>`)
	b.WriteString(`</section>`)
}

func (r *Room) renderActionArea(b *strings.Builder, me *Player) {
	switch r.Phase {
	case PhaseWindow:
		r.renderWindow(b, me)
	case PhaseNomination:
		r.renderNomination(b, me)
	case PhaseVoting:
		r.renderVoting(b, me)
	case PhaseLegPresident:
		r.renderLegPresident(b, me)
	case PhaseLegChancellor:
		r.renderLegChancellor(b, me)
	case PhaseExecAction:
		r.renderExec(b, me)
	}
}

func waiting(b *strings.Builder, msg string) {
	b.WriteString(`<section class="card act wait"><p>` + esc(msg) + `</p></section>`)
}

func (r *Room) renderNomination(b *strings.Builder, me *Player) {
	pres := r.president()
	if pres == nil {
		return
	}
	if me.ID == pres.ID {
		b.WriteString(`<section class="card act"><h2>Nominate a Chancellor</h2><div class="choices">`)
		for _, p := range r.Players {
			if r.eligibleChancellor(p) {
				b.WriteString(`<form ws-send><input type="hidden" name="action" value="nominate"><input type="hidden" name="target" value="` + p.ID + `"><button class="btn choice" type="submit">` + esc(p.Name) + `</button></form>`)
			}
		}
		b.WriteString(`</div></section>`)
	} else {
		waiting(b, pres.Name+" is choosing a Chancellor…")
	}
}

func (r *Room) renderVoting(b *strings.Builder, me *Player) {
	if r.showVotes {
		return // results shown in player list
	}
	if !me.Alive {
		waiting(b, "Voting in progress…")
		return
	}
	b.WriteString(`<section class="card act"><h2>Vote on this government</h2>`)
	b.WriteString(`<div class="muted">President <b>` + esc(r.president().Name) + `</b> · Chancellor <b>` + esc(r.NomineeName) + `</b></div>`)
	if me.Voted {
		b.WriteString(`<p class="voted">You voted <b>` + strings.ToUpper(me.Vote) + `</b>. Waiting for others…</p>`)
	} else {
		b.WriteString(`<div class="votebtns">`)
		b.WriteString(`<form ws-send><input type="hidden" name="action" value="vote"><input type="hidden" name="vote" value="ja"><button class="btn big ja" type="submit">JA</button></form>`)
		b.WriteString(`<form ws-send><input type="hidden" name="action" value="vote"><input type="hidden" name="vote" value="nein"><button class="btn big nein" type="submit">NEIN</button></form>`)
		b.WriteString(`</div>`)
	}
	b.WriteString(`</section>`)
}

func cardChip(c PolicyCard) string {
	cls := "lib"
	if c == PolicyFascist {
		cls = "fasc"
	}
	return `<span class="chip ` + cls + `">` + string(c) + `</span>`
}

func (r *Room) renderLegPresident(b *strings.Builder, me *Player) {
	pres := r.president()
	if me.ID == pres.ID {
		b.WriteString(`<section class="card act"><h2>Discard one policy</h2><p class="muted">The other two go to the Chancellor.</p><div class="cards">`)
		for i, c := range r.presDraw {
			b.WriteString(`<form ws-send class="cardpick">` + cardChip(c) + `<input type="hidden" name="action" value="discard"><input type="hidden" name="idx" value="` + fmt.Sprint(i) + `"><button class="btn small" type="submit">Discard</button></form>`)
		}
		b.WriteString(`</div></section>`)
	} else {
		waiting(b, pres.Name+" is reviewing policies…")
	}
}

func (r *Room) renderLegChancellor(b *strings.Builder, me *Player) {
	if me.ID == r.ChancellorID {
		b.WriteString(`<section class="card act"><h2>Enact one policy</h2><div class="cards">`)
		for i, c := range r.chanCards {
			b.WriteString(`<form ws-send class="cardpick">` + cardChip(c) + `<input type="hidden" name="action" value="enact"><input type="hidden" name="idx" value="` + fmt.Sprint(i) + `"><button class="btn small" type="submit">Enact</button></form>`)
		}
		b.WriteString(`</div></section>`)
	} else {
		waiting(b, "The Chancellor is choosing a policy…")
	}
}

func (r *Room) renderExec(b *strings.Builder, me *Player) {
	pres := r.president()
	label := map[ExecAction]string{ExecInvestigate: "Investigate a player", ExecExecute: "Execute a player"}[r.pendingExec]
	if me.ID == pres.ID {
		b.WriteString(`<section class="card act"><h2>` + esc(label) + `</h2><div class="choices">`)
		for _, p := range r.Players {
			if p.Alive && p.ID != pres.ID {
				b.WriteString(`<form ws-send><input type="hidden" name="action" value="exec_target"><input type="hidden" name="target" value="` + p.ID + `"><button class="btn choice" type="submit">` + esc(p.Name) + `</button></form>`)
			}
		}
		b.WriteString(`</div></section>`)
	} else {
		waiting(b, pres.Name+" is performing an executive action…")
	}
}

// ---------- Reaction window ----------

func (r *Room) renderWindow(b *strings.Builder, me *Player) {
	if me.ID != r.windowForID {
		b.WriteString(`<section class="card act wait window-other"><p>Resolving…</p><div class="cdbar"><span></span></div></section>`)
		return
	}
	holder := me
	title, desc, needsTarget := windowPrompt(r.windowKind, holder)
	b.WriteString(`<section class="card act window-mine"><h2>` + esc(title) + `</h2><p class="muted">` + esc(desc) + `</p>`)
	b.WriteString(`<div class="cdbar"><span></span></div>`)
	if needsTarget {
		b.WriteString(`<form ws-send class="row"><input type="hidden" name="action" value="window_activate"><select class="txt" name="target">`)
		for _, p := range r.Players {
			if r.windowKind == "preexec" {
				if p.Alive {
					b.WriteString(`<option value="` + p.ID + `">` + esc(p.Name) + `</option>`)
				}
			} else { // pitch: any living player
				if p.Alive {
					b.WriteString(`<option value="` + p.ID + `">` + esc(p.Name) + `</option>`)
				}
			}
		}
		b.WriteString(`</select><button class="btn go" type="submit">Activate</button></form>`)
	} else {
		b.WriteString(`<form ws-send><input type="hidden" name="action" value="window_activate"><button class="btn go big" type="submit">Activate</button></form>`)
	}
	b.WriteString(`<form ws-send><input type="hidden" name="action" value="window_skip"><button class="btn ghost" type="submit">Skip</button></form>`)
	b.WriteString(`</section>`)
}

func windowPrompt(kind string, h *Player) (title, desc string, needsTarget bool) {
	a := h.Persona.Ability
	switch kind {
	case "prenom":
		return a + " — block election?", "Block this election entirely. The tracker advances and the turn passes on.", false
	case "pitch":
		return a + " — flip a vote?", "Choose a player; their vote is flipped before results are revealed.", true
	case "postfail":
		return a + " — force a re-vote?", "The same government is voted on again; the tracker does not advance.", false
	case "chaos":
		return a + " — undo chaos policy?", "Remove the just-enacted chaos policy from the track.", false
	case "preleg_stylist":
		return a + " — reshuffle deck?", "Reshuffle the policy draw pile before legislation.", false
	case "preleg_gm":
		return a + " — peek at deck?", "Privately view the top 3 policy cards.", false
	case "preenact":
		return a + " — veto policy?", "Discard both remaining cards. Counts as a failed election.", false
	case "postpolicy":
		return a + " — undo policy?", "Remove the just-enacted policy from the track.", false
	case "preexec":
		return a + " — protect someone?", "Choose a player to protect from this execution (may be yourself).", true
	case "postexec":
		return a + " — undo the action?", "Retract an investigation, or revive an executed player.", false
	case "endturn":
		return a + " — reverse turn order?", "Reverse the presidential rotation.", false
	}
	return a, "", false
}

// ---------- Players, private, inbox, anytime ----------

func (r *Room) renderPlayers(b *strings.Builder, me *Player) {
	pres := r.president()
	reveal := r.Phase == PhaseGameOver
	b.WriteString(`<section class="card"><h2>Players</h2><ul class="players game">`)
	for _, p := range r.Players {
		cls := ""
		if !p.Alive {
			cls = " dead"
		}
		b.WriteString(`<li class="` + strings.TrimSpace(cls) + `"><span class="pname">` + esc(p.Name) + `</span>`)
		if pres != nil && p.ID == pres.ID {
			b.WriteString(` <span class="pill pres">P</span>`)
		}
		if p.ID == r.ChancellorID && r.ChancellorID != "" {
			b.WriteString(` <span class="pill chan">C</span>`)
		}
		if p.ID == me.ID {
			b.WriteString(` <span class="pill you">you</span>`)
		}
		if p.Conn == nil {
			b.WriteString(` <span class="pill off">offline</span>`)
		}
		// Vote reveal.
		if r.showVotes && p.Alive {
			v := r.lastVotes[p.ID]
			if p.Persona.ID == POyster {
				b.WriteString(` <span class="vote hidden">🤐</span>`)
			} else if v != "" {
				b.WriteString(` <span class="vote ` + v + `">` + strings.ToUpper(v) + `</span>`)
			}
		}
		// Reveal dead / endgame identities.
		if !p.Alive || reveal {
			ab := "unused"
			if p.AbilityUsed {
				ab = "used"
			}
			b.WriteString(`<div class="reveal">` + esc(string(p.Role)) + ` · ` + esc(p.Persona.Name) + ` · ` + esc(p.Persona.Ability) + ` (` + ab + `)</div>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	if r.showVotes && r.lastVoteRes != "" {
		b.WriteString(`<div class="voteres ` + r.lastVoteRes + `">Election ` + r.lastVoteRes + `</div>`)
	}
	b.WriteString(`</section>`)
}

func (r *Room) renderPrivate(b *strings.Builder, me *Player) {
	if len(me.Private) == 0 {
		return
	}
	b.WriteString(`<section class="card secret"><h2>For your eyes only</h2>`)
	for _, n := range me.Private {
		b.WriteString(`<div class="note ` + n.Kind + `">` + esc(n.Text) + `</div>`)
	}
	b.WriteString(`<form ws-send><input type="hidden" name="action" value="dismiss_private"><button class="btn ghost small" type="submit">Dismiss</button></form></section>`)
}

func (r *Room) renderInbox(b *strings.Builder, me *Player) {
	if me.Inbox == nil {
		return
	}
	in := me.Inbox
	b.WriteString(`<section class="card inbox">`)
	if in.Kind == "prompt" {
		b.WriteString(`<h2>Someone asks you</h2><p class="q">` + esc(in.Question) + `</p><div class="votebtns">`)
		b.WriteString(`<form ws-send><input type="hidden" name="action" value="prompt_answer"><input type="hidden" name="answer" value="yes"><button class="btn ja" type="submit">Yes</button></form>`)
		b.WriteString(`<form ws-send><input type="hidden" name="action" value="prompt_answer"><input type="hidden" name="answer" value="no"><button class="btn nein" type="submit">No</button></form>`)
		if me.Persona.ID == POyster && !me.AbilityUsed {
			b.WriteString(`<form ws-send><input type="hidden" name="action" value="prompt_answer"><input type="hidden" name="answer" value="refuse"><button class="btn ghost" type="submit">Refuse (Clam Up)</button></form>`)
		}
		b.WriteString(`</div>`)
	} else if in.Kind == "sidechannel" {
		b.WriteString(`<h2>Private message from ` + esc(in.FromName) + `</h2><p class="q">` + esc(in.Message) + `</p>`)
		b.WriteString(`<form ws-send class="row"><input type="hidden" name="action" value="sidechannel_reply"><input class="txt" name="message" maxlength="120" placeholder="Reply (optional)…"><button class="btn" type="submit">Send</button></form>`)
	}
	b.WriteString(`</section>`)
}

func (r *Room) renderAnytime(b *strings.Builder, me *Player) {
	if !me.Alive {
		return
	}
	others := func() string {
		var sb strings.Builder
		for _, p := range r.Players {
			if p.Alive && p.ID != me.ID {
				sb.WriteString(`<option value="` + p.ID + `">` + esc(p.Name) + `</option>`)
			}
		}
		return sb.String()
	}

	switch me.Persona.ID {
	case PEcho:
		if me.AbilityUsed {
			return
		}
		b.WriteString(`<section class="card anytime"><h2>Scan</h2><form ws-send class="row"><input type="hidden" name="action" value="scan"><select class="txt" name="target">` + others() + `</select><button class="btn" type="submit">Scan</button></form></section>`)
	case PChatbot:
		if me.AbilityUsed {
			return
		}
		b.WriteString(`<section class="card anytime"><h2>Prompt</h2><form ws-send class="col"><input type="hidden" name="action" value="prompt_send"><select class="txt" name="target">` + others() + `</select><input class="txt" name="question" maxlength="120" placeholder="Yes/no question…"><button class="btn" type="submit">Ask</button></form></section>`)
	case PNewcomer:
		if me.AbilityUsed {
			return
		}
		b.WriteString(`<section class="card anytime"><h2>Side Channel</h2><form ws-send class="col"><input type="hidden" name="action" value="sidechannel_send"><select class="txt" name="target">` + others() + `</select><input class="txt" name="message" maxlength="120" placeholder="Private message…"><button class="btn" type="submit">Send</button></form></section>`)
	case POyster:
		if me.AbilityUsed {
			return
		}
		if me.ClamArmed {
			b.WriteString(`<section class="card anytime"><h2>Clam Up</h2><p class="muted">Armed — the next probe against you will be refused.</p></section>`)
		} else {
			b.WriteString(`<section class="card anytime"><h2>Clam Up</h2><form ws-send><input type="hidden" name="action" value="clam_arm"><button class="btn" type="submit">Refuse the next probe</button></form></section>`)
		}
	}
}

// ---------- Game over ----------

func (r *Room) renderGameOver(b *strings.Builder, me *Player) {
	win := "fasc"
	if r.Winner == TeamLiberal {
		win = "lib"
	}
	b.WriteString(`<section class="card gameover ` + win + `"><h1>` + esc(string(r.Winner)) + `s win</h1><p>` + esc(r.WinReason) + `</p></section>`)
	b.WriteString(`<section class="card"><h2>Full reveal</h2><ul class="players game">`)
	for _, p := range r.Players {
		ab := "unused"
		if p.AbilityUsed {
			ab = "used"
		}
		alive := ""
		if !p.Alive {
			alive = ` <span class="pill off">dead</span>`
		}
		b.WriteString(`<li><span class="pname">` + esc(p.Name) + `</span>` + alive +
			`<div class="reveal">` + esc(string(p.Role)) + ` · ` + esc(p.Persona.Name) + ` (` + esc(p.Persona.Person) + `) · ` + esc(p.Persona.Ability) + ` (` + ab + `)</div></li>`)
	}
	b.WriteString(`</ul></section>`)
}
