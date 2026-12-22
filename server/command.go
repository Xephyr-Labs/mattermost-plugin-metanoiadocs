package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

func (p *Plugin) now() time.Time { return time.Now() }

func autocomplete() *model.AutocompleteData {
	root := model.NewAutocompleteData(command, "[command]", "Make tasks and pages, and connect your account.")
	for _, c := range [][3]string{
		{"new", "[title]", "Start a blank page, visible only to you"},
		{"task", "[message link]", "Make a task, linked to a message if you paste its link"},
		{"page", "[message link]", "Save a message or its whole thread as a page"},
		{"connect", "", "Connect your MetanoiaDocs account"},
		{"disconnect", "", "Disconnect your MetanoiaDocs account"},
		{"notifications", "[on|off]", "Turn direct messages for mentions and assignments on or off"},
	} {
		root.AddCommand(model.NewAutocompleteData(c[0], c[1], c[2]))
	}
	return root
}

const help = "**MetanoiaDocs**\n" +
	"* `/docs new [title]` starts a blank page, visible only to you\n" +
	"* `/docs task [message link]` makes a task\n" +
	"* `/docs page <message link>` saves a message or its thread as a page\n" +
	"* `/docs connect` and `/docs disconnect` manage your account\n" +
	"* `/docs notifications on` or `off` controls direct messages\n\n" +
	"On a computer, point at a message and use its **Message actions** menu (the grid icon)."

func (p *Plugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	words := strings.Fields(args.Command)
	verb, rest := "", ""
	if len(words) > 1 {
		verb = strings.ToLower(words[1])
	}
	if len(words) > 2 {
		rest = words[2]
	}
	say := func(text string) (*model.CommandResponse, *model.AppError) {
		return &model.CommandResponse{ResponseType: model.CommandResponseTypeEphemeral, Text: text}, nil
	}
	switch verb {
	case "connect":
		return say(p.connectText())
	case "disconnect":
		_ = p.as(args.UserId, http.MethodDelete, "/api/chat/v1/link", nil, nil)
		p.forgetAccount(args.UserId)
		p.API.PublishWebSocketEvent("connected", map[string]any{}, &model.WebsocketBroadcast{UserId: args.UserId})
		return say("Your MetanoiaDocs account is disconnected.")
	case "notifications":
		a, err := p.account(args.UserId)
		if err != nil {
			return say(p.explain(err))
		}
		if rest != "on" && rest != "off" {
			return say("Type `/docs notifications on` or `/docs notifications off`.")
		}
		a.Muted = rest == "off"
		if err := p.saveAccount(args.UserId, a); err != nil {
			return say("Could not save that. Try again.")
		}
		if a.Muted {
			return say("Direct messages from MetanoiaDocs are off. Your MetanoiaDocs inbox still has everything.")
		}
		return say("Direct messages from MetanoiaDocs are on.")
	case "new":
		// The web and desktop apps open the page beside the chat instead (webapp/src/index.tsx).
		got, err := p.blankPage(args.UserId, strings.Join(words[2:], " "))
		if err != nil {
			return say(p.explain(err))
		}
		return say("Created [" + plain(got.Title) + "](" + got.URL + "). Only you can see it until you share it.")
	case "task", "page":
		if text := p.openDialog(args, verb, rest); text != "" {
			return say(text)
		}
		return &model.CommandResponse{}, nil
	}
	return say(help)
}

func (p *Plugin) connectText() string {
	return "[Connect your MetanoiaDocs account](" + p.siteURL() + "/plugins/" + pluginID + "/connect)"
}

func (p *Plugin) siteURL() string {
	if c := p.API.GetConfig(); c.ServiceSettings.SiteURL != nil {
		return strings.TrimRight(*c.ServiceSettings.SiteURL, "/")
	}
	return ""
}

func (p *Plugin) explain(err error) string {
	if errors.Is(err, errNotConnected) {
		return "Connect your account first: " + p.connectText()
	}
	return err.Error()
}

var idPattern = regexp.MustCompile(`(?:^|/pl/)([a-z0-9]{26})/?$`)

// postID reads a message link, or a bare message id.
func postID(s string) string {
	if m := idPattern.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// readable returns a message only if this person can read the channel it is in.
func (p *Plugin) readable(userID, id string) (*model.Post, *model.Channel) {
	post, appErr := p.API.GetPost(id)
	if appErr != nil || post.DeleteAt != 0 || !p.API.HasPermissionToChannel(userID, post.ChannelId, model.PermissionReadChannel) {
		return nil, nil
	}
	ch, appErr := p.API.GetChannel(post.ChannelId)
	if appErr != nil {
		return nil, nil
	}
	return post, ch
}

func (p *Plugin) permalink(id string) string { return p.siteURL() + "/_redirect/pl/" + id }

func options(cs []choice) []*model.PostActionOptions {
	out := make([]*model.PostActionOptions, 0, len(cs))
	for _, c := range cs {
		out = append(out, &model.PostActionOptions{Text: c.Name, Value: c.ID})
	}
	return out
}

// openDialog shows the task or page form: the same one from the message menu, the command and the phone apps.
func (p *Plugin) openDialog(args *model.CommandArgs, kind, link string) string {
	var post *model.Post
	if link != "" {
		if post, _ = p.readable(args.UserId, postID(link)); post == nil {
			return "That is not a link to a message you can read. Use **Copy Link** on the message, then paste it here."
		}
	} else if kind == "page" {
		return "Paste a message link after the command: `/docs page <message link>`. **Copy Link** is in the message's menu."
	}
	var opts struct{ Projects, Folders []choice }
	if err := p.as(args.UserId, http.MethodGet, "/api/chat/v1/options", nil, &opts); err != nil {
		return p.explain(err)
	}
	state := ""
	if post != nil {
		state = post.Id
	}
	d := model.Dialog{State: state, NotifyOnCancel: false}
	path := "/dialog/" + kind
	if kind == "task" {
		if len(opts.Projects) == 0 {
			return "MetanoiaDocs has no projects yet. Make one there first."
		}
		d.Title, d.SubmitLabel = "Make a task", "Create task"
		// The title starts empty on purpose: a message can be private, a task never is.
		d.IntroductionText = "Everyone in MetanoiaDocs can see tasks. The message itself is not copied, only a link to it."
		if post == nil {
			d.IntroductionText = "Everyone in MetanoiaDocs can see tasks."
		}
		d.Elements = []model.DialogElement{
			{DisplayName: "Title", Name: "title", Type: "text", MaxLength: 150},
			{DisplayName: "Project", Name: "project", Type: "select", Options: options(opts.Projects)},
			{DisplayName: "Assign to me", Name: "mine", Type: "bool", Optional: true, Placeholder: "I will do this"},
		}
	} else {
		d.Title, d.SubmitLabel = "Save to MetanoiaDocs", "Save page"
		d.Elements = []model.DialogElement{
			{DisplayName: "Title", Name: "title", Type: "text", MaxLength: 150},
			{DisplayName: "What to save", Name: "what", Type: "radio", Default: "thread", Options: []*model.PostActionOptions{{Text: "The whole thread", Value: "thread"}, {Text: "Only this message", Value: "message"}}},
			{DisplayName: "Who can see it", Name: "who", Type: "radio", Default: "private", Options: []*model.PostActionOptions{{Text: "Only me", Value: "private"}, {Text: "Everyone in MetanoiaDocs", Value: "team"}}},
			{DisplayName: "Folder", Name: "folder", Type: "select", Optional: true, Options: options(opts.Folders)},
		}
	}
	if post != nil {
		d.Elements = append(d.Elements, model.DialogElement{DisplayName: "Reply in the thread", Name: "reply", Type: "bool", Optional: true, Placeholder: "Post the link where everyone in the channel sees it"})
	}
	if appErr := p.API.OpenInteractiveDialog(model.OpenDialogRequest{TriggerId: args.TriggerId, URL: "/plugins/" + pluginID + path, Dialog: d}); appErr != nil {
		p.API.LogWarn("Could not open the form", "error", appErr.Error())
		return "Could not open the form. Try again."
	}
	return ""
}

type maker func(userID string, post *model.Post, ch *model.Channel, form map[string]any) (made, error)

func text(form map[string]any, key string) string {
	s, _ := form[key].(string)
	return strings.TrimSpace(s)
}

func (p *Plugin) submit(w http.ResponseWriter, r *http.Request, userID string, make maker) {
	var in model.SubmitDialogRequest
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var post *model.Post
	var ch *model.Channel
	if in.State != "" { // asked again: the form came back from the browser
		if post, ch = p.readable(userID, in.State); post == nil {
			reply(w, model.SubmitDialogResponse{Error: "You can no longer read that message."})
			return
		}
	}
	if text(in.Submission, "title") == "" {
		reply(w, model.SubmitDialogResponse{Errors: map[string]string{"title": "Give it a title."}})
		return
	}
	got, err := make(userID, post, ch, in.Submission)
	if err != nil {
		reply(w, model.SubmitDialogResponse{Error: strings.TrimPrefix(p.explain(err), "Connect your account first: ")})
		return
	}
	done := "Created [" + plain(got.Title) + "](" + got.URL + ") in MetanoiaDocs."
	if yes, _ := in.Submission["reply"].(bool); yes && post != nil && p.API.HasPermissionToChannel(userID, post.ChannelId, model.PermissionCreatePost) {
		root := post.RootId
		if root == "" {
			root = post.Id
		}
		if _, appErr := p.API.CreatePost(&model.Post{UserId: userID, ChannelId: post.ChannelId, RootId: root, Message: done}); appErr == nil {
			reply(w, model.SubmitDialogResponse{})
			return
		}
	}
	p.API.SendEphemeralPost(userID, &model.Post{UserId: p.botID, ChannelId: in.ChannelId, Message: done})
	reply(w, model.SubmitDialogResponse{})
}

func (p *Plugin) makeTask(userID string, post *model.Post, _ *model.Channel, form map[string]any) (made, error) {
	mine, _ := form["mine"].(bool)
	in := map[string]any{"title": text(form, "title"), "projectId": text(form, "project"), "assignToMe": mine}
	if post != nil {
		in["sourceUrl"] = p.permalink(post.Id)
	}
	var out made
	err := p.as(userID, http.MethodPost, "/api/chat/v1/tasks", in, &out)
	return out, err
}

func (p *Plugin) blankPage(userID, title string) (made, error) {
	if title = strings.TrimSpace(title); title == "" {
		title = "Untitled"
	}
	var out made
	err := p.as(userID, http.MethodPost, "/api/chat/v1/pages", map[string]any{"title": title, "visibility": "private"}, &out)
	return out, err
}

func (p *Plugin) makePage(userID string, post *model.Post, _ *model.Channel, form map[string]any) (made, error) {
	var out made
	if post == nil {
		return out, errors.New("Start from a message.")
	}
	posts := []*model.Post{post}
	if text(form, "what") == "thread" {
		list, appErr := p.API.GetPostThread(post.Id)
		if appErr != nil {
			return out, errors.New("Could not read the thread. Try again.")
		}
		list.SortByCreateAt()
		all := list.ToSlice()
		slices.Reverse(all) // Mattermost sorts newest first
		posts = all
	}
	names := map[string]string{}
	name := func(id string) string {
		if names[id] == "" {
			names[id] = "Someone"
			if u, appErr := p.API.GetUser(id); appErr == nil {
				names[id] = u.GetDisplayName(model.ShowNicknameFullName)
			}
		}
		return names[id]
	}
	visibility := "private"
	if text(form, "who") == "team" {
		visibility = "team"
	}
	in := map[string]any{"title": text(form, "title"), "folderId": text(form, "folder"), "visibility": visibility, "sourceUrl": p.permalink(post.Id), "content": transcript(posts, name)}
	err := p.as(userID, http.MethodPost, "/api/chat/v1/pages", in, &out)
	return out, err
}
