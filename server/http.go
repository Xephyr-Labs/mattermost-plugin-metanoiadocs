package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

func (p *Plugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if r.Method == http.MethodPost && r.URL.Path == "/notify" {
		p.notify(w, r)
		return
	}
	// Set by Mattermost itself, after it has checked the session and, for writes, the CSRF token.
	userID := r.Header.Get("Mattermost-User-Id")
	if userID == "" {
		http.Error(w, "Sign in to Mattermost first.", http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /connect":
		p.connect(w, r, userID)
	case "GET /connect/done":
		p.connectDone(w, r, userID)
	case "GET /api/status":
		_, err := p.account(userID)
		reply(w, map[string]any{"docsUrl": p.config().DocsURL, "connected": err == nil})
	case "GET /api/preview":
		var out json.RawMessage
		p.pass(w, p.as(userID, http.MethodGet, "/api/chat/v1/preview?url="+url.QueryEscape(r.URL.Query().Get("url")), nil, &out), &out)
	case "POST /api/open":
		var in struct {
			Path string `json:"path"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var out json.RawMessage
		p.pass(w, p.as(userID, http.MethodPost, "/api/chat/v1/ticket", in, &out), &out)
	case "POST /api/new":
		var in struct {
			Title string `json:"title"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		out, err := p.blankPage(userID, in.Title)
		p.pass(w, err, out)
	case "POST /dialog/task":
		p.submit(w, r, userID, p.makeTask)
	case "POST /dialog/page":
		p.submit(w, r, userID, p.makePage)
	default:
		http.NotFound(w, r)
	}
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Plugin) pass(w http.ResponseWriter, err error, out any) {
	if err == nil {
		reply(w, out)
		return
	}
	status := http.StatusBadGateway
	var e docsError
	if errors.Is(err, errNotConnected) {
		status = http.StatusPreconditionRequired // the web side offers to connect
	} else if errors.As(err, &e) && e.status == http.StatusNotFound {
		status = http.StatusNotFound
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (p *Plugin) connect(w http.ResponseWriter, r *http.Request, userID string) {
	if !p.config().ready() {
		page(w, "Not set up yet", "Ask an admin to add the MetanoiaDocs address in the plugin's settings.")
		return
	}
	state, err := p.newState(userID)
	if err != nil {
		page(w, "Something went wrong", "Try connecting again.")
		return
	}
	http.Redirect(w, r, p.config().DocsURL+"/connect/chat?state="+state, http.StatusSeeOther)
}

func (p *Plugin) connectDone(w http.ResponseWriter, r *http.Request, userID string) {
	if !p.takeState(r.URL.Query().Get("state"), userID) {
		page(w, "This link has expired", "Go back to Mattermost and connect again.")
		return
	}
	var got struct {
		Token string `json:"token"`
		User  struct{ ID, Name string }
	}
	if err := p.docs(http.MethodPost, "/api/chat/token", "", map[string]string{"code": r.URL.Query().Get("code")}, &got); err != nil {
		page(w, "Could not connect", err.Error())
		return
	}
	// One link each way: drop this person's old one here and, best effort, over there.
	_ = p.as(userID, http.MethodDelete, "/api/chat/v1/link", nil, nil)
	p.forgetAccount(userID)
	if err := p.saveAccount(userID, account{Token: got.Token, DocsUserID: got.User.ID, Name: got.User.Name}); err != nil {
		p.API.LogError("Could not save the MetanoiaDocs link", "error", err.Error())
		page(w, "Could not connect", "Mattermost could not save the connection. Try again.")
		return
	}
	p.API.PublishWebSocketEvent("connected", map[string]any{}, &model.WebsocketBroadcast{UserId: userID})
	p.dm(userID, "Your MetanoiaDocs account is connected. Mentions and new assignments will arrive here. To stop them, type `/docs notifications off`.")
	page(w, "Connected", "You can close this tab and go back to Mattermost.")
}

func page(w http.ResponseWriter, title, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%[1]s</title><style>:root{color-scheme:light dark}body{font:16px/1.5 system-ui,sans-serif;max-width:26rem;margin:12vh auto;padding:0 1.25rem}h1{font-size:1.375rem}</style><h1>%[1]s</h1><p>%[2]s</p></html>`, html.EscapeString(title), html.EscapeString(text))
}

func (p *Plugin) notify(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil || !signed(p.config().Secret, r.Header.Get("X-Metanoia-Timestamp"), r.Header.Get("X-Metanoia-Signature"), body, p.now()) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var n struct{ ID, UserID, Title, Body, URL string }
	if json.Unmarshal(body, &n) != nil || n.UserID == "" || n.Title == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	owner, appErr := p.API.KVGet(docsUserKey(n.UserID))
	if appErr != nil {
		http.Error(w, "try again", http.StatusServiceUnavailable)
		return
	}
	if owner == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if a, err := p.account(string(owner)); err != nil || a.Muted {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// A retry after a lost answer must not send the same message twice.
	if n.ID != "" {
		sum := docsUserKey("sent:" + n.ID)
		if fresh, appErr := p.API.KVSetWithOptions(sum, []byte{1}, model.PluginKVSetOptions{Atomic: true, OldValue: nil, ExpireInSeconds: 3600}); appErr == nil && !fresh {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	p.dm(string(owner), notice(n.Title, n.Body, n.URL))
	w.WriteHeader(http.StatusNoContent)
}

func (p *Plugin) dm(userID, message string) {
	ch, appErr := p.API.GetDirectChannel(userID, p.botID)
	if appErr != nil {
		p.API.LogWarn("No direct channel", "error", appErr.Error())
		return
	}
	if _, appErr := p.API.CreatePost(&model.Post{UserId: p.botID, ChannelId: ch.Id, Message: message}); appErr != nil {
		p.API.LogWarn("Could not send a direct message", "error", appErr.Error())
	}
}
