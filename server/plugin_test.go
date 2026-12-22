package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/stretchr/testify/mock"
)

const secret = "0123456789abcdef0123456789abcdef"

func sign(ts, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "." + body))
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestSigned(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ts := "1800000000"
	ok := sign(ts, "body")
	for name, c := range map[string]struct {
		secret, ts, sig, body string
		want                  bool
	}{
		"good":        {secret, ts, ok, "body", true},
		"other body":  {secret, ts, ok, "evil", false},
		"other time":  {secret, "1800000001", ok, "body", false},
		"old":         {secret, "1799999000", sign("1799999000", "body"), "body", false},
		"no secret":   {"", ts, ok, "body", false},
		"not a clock": {secret, "x", ok, "body", false},
	} {
		if got := signed(c.secret, c.ts, c.sig, []byte(c.body), now); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestTokenIsSealed(t *testing.T) {
	s, err := seal(secret, "mtc_x")
	if err != nil || strings.Contains(s, "mtc_") {
		t.Fatal(s, err)
	}
	if got, err := open(secret, s); err != nil || got != "mtc_x" {
		t.Fatal(got, err)
	}
	if _, err := open(secret+"!", s); err == nil {
		t.Fatal("opened with another secret")
	}
}

func TestPostID(t *testing.T) {
	id := "abcdefghijklmnopqrstuvwxyz"
	for in, want := range map[string]string{id: id, "https://chat.example/team/pl/" + id: id, "https://chat.example/_redirect/pl/" + id + "/": id, "https://chat.example/x/" + id: "", "short": "", "": ""} {
		if got := postID(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestPlainCannotPingOrFormat(t *testing.T) {
	got := plain("@channel [x](http://evil) **b**\nnext")
	if strings.Contains(got, "@channel") || strings.Contains(got, "[x]") || strings.Contains(got, "\n") || strings.Contains(got, " **b") {
		t.Fatal(got)
	}
}

func TestTranscript(t *testing.T) {
	got := transcript([]*model.Post{
		{UserId: "a", Message: "first"},
		{UserId: "b", Message: "joined", Type: model.PostTypeJoinChannel},
		{UserId: "b", Message: "gone", DeleteAt: 1},
		{UserId: "b", Message: "", FileIds: []string{"f"}},
	}, strings.ToUpper)
	if !strings.Contains(got, "**A**") || !strings.Contains(got, "first") || strings.Contains(got, "joined") || strings.Contains(got, "gone") || !strings.Contains(got, "1 attached") {
		t.Fatal(got)
	}
}

// The two doors that must stay shut: a caller nobody signed in, and a message the caller may not read.
func TestDoors(t *testing.T) {
	api := &plugintest.API{}
	defer api.AssertExpectations(t)
	p := &Plugin{conf: configuration{DocsURL: "https://docs.example", Secret: secret}}
	p.SetAPI(api)

	for _, path := range []string{"/connect", "/api/preview", "/connect/done"} {
		w := httptest.NewRecorder()
		p.ServeHTTP(nil, w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(`{"userId":"d","title":"t"}`))
	r.Header.Set("X-Metanoia-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	r.Header.Set("X-Metanoia-Signature", "sha256=00")
	p.ServeHTTP(nil, w, r)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("unsigned notify: %d", w.Code)
	}

	id := "abcdefghijklmnopqrstuvwxyz"
	api.On("GetPost", id).Return(&model.Post{Id: id, ChannelId: "private"}, nil)
	api.On("HasPermissionToChannel", "u", "private", model.PermissionReadChannel).Return(false)
	if post, _ := p.readable("u", id); post != nil {
		t.Error("read a message in a channel the person is not in")
	}
}

func TestStateBelongsToOnePersonOnce(t *testing.T) {
	api := &plugintest.API{}
	p := &Plugin{}
	p.SetAPI(api)
	state := strings.Repeat("a", 48)
	api.On("KVGet", "state_"+state).Return([]byte("amy"), nil)
	if p.takeState(state, "bob") {
		t.Fatal("someone else finished the link")
	}
	api.On("KVSetWithOptions", "state_"+state, mock.Anything, mock.Anything).Return(true, nil).Once()
	api.On("KVSetWithOptions", "state_"+state, mock.Anything, mock.Anything).Return(false, nil)
	if !p.takeState(state, "amy") || p.takeState(state, "amy") {
		t.Fatal("state must work exactly once")
	}
}
