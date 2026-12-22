package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// account is one person's link. The token is useless without the shared secret,
// and is still encrypted at rest with a key derived from it.
type account struct {
	Token      string `json:"token"`
	DocsUserID string `json:"docs_user_id"`
	Name       string `json:"name"`
	Muted      bool   `json:"muted"`
}

var errNotConnected = errors.New("not connected")

func accountKey(userID string) string { return "acct_" + userID }

// Docs ids are not a fixed shape, and plugin keys are limited to 150 characters.
func docsUserKey(docsUserID string) string {
	sum := sha256.Sum256([]byte(docsUserID))
	return "docs_" + hex.EncodeToString(sum[:16])
}

func aead(secret string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("metanoiadocs-token:" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func seal(secret, plain string) (string, error) {
	g, err := aead(secret)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func open(secret, sealed string) (string, error) {
	g, err := aead(secret)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < g.NonceSize() {
		return "", errors.New("unreadable token")
	}
	plain, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], nil)
	return string(plain), err
}

func (p *Plugin) saveAccount(userID string, a account) error {
	sealed, err := seal(p.config().Secret, a.Token)
	if err != nil {
		return err
	}
	a.Token = sealed
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if appErr := p.API.KVSet(accountKey(userID), raw); appErr != nil {
		return appErr
	}
	if appErr := p.API.KVSet(docsUserKey(a.DocsUserID), []byte(userID)); appErr != nil {
		return appErr
	}
	return nil
}

func (p *Plugin) account(userID string) (account, error) {
	raw, appErr := p.API.KVGet(accountKey(userID))
	if appErr != nil {
		return account{}, appErr
	}
	if raw == nil {
		return account{}, errNotConnected
	}
	var a account
	if err := json.Unmarshal(raw, &a); err != nil {
		return account{}, err
	}
	token, err := open(p.config().Secret, a.Token)
	if err != nil { // the secret was regenerated: the link is gone, so say so
		return account{}, errNotConnected
	}
	a.Token = token
	return a, nil
}

func (p *Plugin) forgetAccount(userID string) {
	if raw, _ := p.API.KVGet(accountKey(userID)); raw != nil {
		var a account
		if json.Unmarshal(raw, &a) == nil {
			// Only if it still points here: the docs account may have moved to someone else since.
			if owner, _ := p.API.KVGet(docsUserKey(a.DocsUserID)); string(owner) == userID {
				_ = p.API.KVDelete(docsUserKey(a.DocsUserID))
			}
		}
	}
	_ = p.API.KVDelete(accountKey(userID))
}

// newState ties a trip to MetanoiaDocs and back to the person who started it.
func (p *Plugin) newState(userID string) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	state := hex.EncodeToString(raw)
	if appErr := p.API.KVSetWithExpiry("state_"+state, []byte(userID), 600); appErr != nil {
		return "", appErr
	}
	return state, nil
}

func (p *Plugin) takeState(state, userID string) bool {
	if len(state) != 48 {
		return false
	}
	owner, appErr := p.API.KVGet("state_" + state)
	if appErr != nil || owner == nil || string(owner) != userID {
		return false
	}
	// Delete only if still there, so the same link cannot be finished twice at once.
	ok, appErr := p.API.KVSetWithOptions("state_"+state, nil, model.PluginKVSetOptions{Atomic: true, OldValue: owner})
	return appErr == nil && ok
}

// signed checks that a notification came from the MetanoiaDocs holding our secret, in the last five minutes.
func signed(secret, timestamp, signature string, body []byte, now time.Time) bool {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || secret == "" {
		return false
	}
	if age := now.Unix() - ts; age > 300 || age < -300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return hmac.Equal([]byte("sha256="+hex.EncodeToString(mac.Sum(nil))), []byte(signature))
}
