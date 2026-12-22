package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

var client = &http.Client{
	Timeout: 15 * time.Second,
	// The secret travels in a header, so it must never follow a redirect elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type docsError struct {
	status  int
	message string
}

func (e docsError) Error() string { return e.message }

type made struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Visibility string `json:"visibility"`
}

type choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// docs calls MetanoiaDocs, as one person when token is set.
func (p *Plugin) docs(method, path, token string, in, out any) error {
	c := p.config()
	if !c.ready() {
		return docsError{0, "MetanoiaDocs is not set up yet. Ask an admin to add its address in the plugin's settings."}
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.DocsURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Chat-Secret", c.Secret)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		p.API.LogWarn("MetanoiaDocs did not answer", "error", err.Error())
		return docsError{0, "MetanoiaDocs did not answer. Try again in a moment."}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var e struct{ Error string }
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("MetanoiaDocs answered with an error (%d).", res.StatusCode)
		}
		return docsError{res.StatusCode, e.Error}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// as calls MetanoiaDocs as a linked person. A 401 means the link was removed on the other side.
func (p *Plugin) as(userID, method, path string, in, out any) error {
	a, err := p.account(userID)
	if err != nil {
		return err
	}
	err = p.docs(method, path, a.Token, in, out)
	if e, ok := err.(docsError); ok && e.status == http.StatusUnauthorized {
		return errNotConnected
	}
	return err
}
