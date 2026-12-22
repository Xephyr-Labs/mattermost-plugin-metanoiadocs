package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

var markup = regexp.MustCompile("([\\\\`*_\\[\\]~|<>#])")

// plain makes someone else's text safe inside a message: no formatting, no links, and no @here or @name pings.
func plain(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(markup.ReplaceAllString(s, "\\$1"), "@", "@\u200b")
}

func notice(title, body, url string) string {
	out := "**" + plain(title) + "**"
	if b := plain(body); b != "" && !strings.Contains(plain(title), b) {
		out += "\n> " + b
	}
	return out + "\n[Open in MetanoiaDocs](" + url + ")"
}

// transcript writes messages out as markdown, oldest first, skipping join notices and deleted ones.
func transcript(posts []*model.Post, name func(string) string) string {
	var b strings.Builder
	for _, m := range posts {
		if m.DeleteAt != 0 || m.IsSystemMessage() || (strings.TrimSpace(m.Message) == "" && len(m.FileIds) == 0) {
			continue
		}
		fmt.Fprintf(&b, "**%s** · %s\n\n%s\n\n", plain(name(m.UserId)), time.UnixMilli(m.CreateAt).UTC().Format("2 Jan 2006, 15:04 UTC"), strings.TrimSpace(m.Message))
		if n := len(m.FileIds); n > 0 {
			fmt.Fprintf(&b, "_%d attached file(s): see the conversation._\n\n", n)
		}
	}
	return strings.TrimSpace(b.String())
}
