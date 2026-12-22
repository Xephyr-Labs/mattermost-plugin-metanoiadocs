package main

import (
	"net/url"
	"strings"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	pluginID = "com.metanoiadocs.mattermost"
	command  = "docs"
)

type configuration struct {
	DocsURL string
	Secret  string
}

// Plugin connects one Mattermost server to one MetanoiaDocs workspace. It keeps
// no copy of either: each person's requests go to MetanoiaDocs as that person.
type Plugin struct {
	plugin.MattermostPlugin

	mu    sync.RWMutex
	conf  configuration
	botID string
}

func (p *Plugin) config() configuration {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.conf
}

func (c configuration) ready() bool {
	u, err := url.Parse(c.DocsURL)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && len(c.Secret) >= 24
}

func (p *Plugin) OnConfigurationChange() error {
	var c configuration
	if err := p.API.LoadPluginConfiguration(&c); err != nil {
		return err
	}
	c.DocsURL = strings.TrimRight(strings.TrimSpace(c.DocsURL), "/")
	c.Secret = strings.TrimSpace(c.Secret)
	p.mu.Lock()
	p.conf = c
	p.mu.Unlock()
	return nil
}

func (p *Plugin) OnActivate() error {
	id, err := p.API.EnsureBotUser(&model.Bot{Username: "metanoiadocs", DisplayName: "MetanoiaDocs", Description: "Mentions and assignments from MetanoiaDocs."})
	if err != nil {
		return err
	}
	p.botID = id
	return p.API.RegisterCommand(&model.Command{
		Trigger: command, AutoComplete: true, DisplayName: "MetanoiaDocs",
		AutoCompleteDesc: "Make tasks and pages, and connect your account.",
		AutoCompleteHint: "[task|page|connect|disconnect|notifications]",
		AutocompleteData: autocomplete(),
	})
}

func main() {
	plugin.ClientMain(&Plugin{})
}
