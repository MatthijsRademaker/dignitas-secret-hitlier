package server

import (
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"net/http"

	"secrethitler/internal/game"
	"secrethitler/internal/ws"
)

type Server struct {
	Hub *game.Hub
}

func New(h *game.Hub) *Server { return &Server{Hub: h} }

const cookieName = "pid"

func playerID(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		return c.Value
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: id, Path: "/", HttpOnly: true, MaxAge: 86400})
	return id
}

// Root creates a room and redirects to it.
func (s *Server) Root(w http.ResponseWriter, r *http.Request) {
	room := s.Hub.CreateRoom()
	http.Redirect(w, r, "/room/"+room.ID, http.StatusSeeOther)
}

// RoomPage joins (or reconnects) and renders the full page.
func (s *Server) RoomPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	room := s.Hub.Room(id)
	if room == nil {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(errPage("Room not found", "That room does not exist. Go to the start page to create a new one.")))
		return
	}
	pid := playerID(w, r)
	p := room.SubmitJoin(pid, "")
	if p == nil {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(errPage("Cannot join", "This room is full or the game has already started.")))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(room.RenderPage(p)))
}

// WS upgrades the connection and pumps client messages into the room.
func (s *Server) WS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	room := s.Hub.Room(id)
	if room == nil {
		http.Error(w, "no room", http.StatusNotFound)
		return
	}
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		http.Error(w, "no session", http.StatusBadRequest)
		return
	}
	pid := c.Value
	conn, err := ws.Upgrade(w, r)
	if err != nil {
		return
	}
	room.SubmitConnect(pid, conn)
	go func() {
		for {
			msg, err := conn.ReadMessage()
			if err != nil {
				room.SubmitClosed(pid, conn)
				return
			}
			if data := parseMsg(msg); data != nil {
				room.SubmitWS(pid, data)
			}
		}
	}()
}

// parseMsg converts an htmx-ws JSON message into a flat string map, dropping
// the HEADERS object the extension adds.
func parseMsg(s string) map[string]string {
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil
	}
	out := map[string]string{}
	for k, v := range raw {
		if k == "HEADERS" {
			continue
		}
		if str, ok := v.(string); ok {
			out[k] = str
		}
	}
	return out
}

func errPage(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<link rel="stylesheet" href="/static/style.css"></head><body>` +
		`<div id="app"><section class="card"><h1>` + title + `</h1><p>` + body + `</p>` +
		`<a class="btn" href="/">New game</a></section></div></body></html>`
}
