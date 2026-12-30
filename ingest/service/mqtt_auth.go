package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"

	"github.com/gaucho-racing/mapache/ingest/config"
)

type ACLRule struct {
	Permission string `json:"permission"`
	Action     string `json:"action"`
	Topic      string `json:"topic"`
	Retain     *bool  `json:"retain,omitempty"`
}

// MQTTAuth is EMQX's HTTP authentication response. Result is allow or deny;
// ignore is never used, so a client no authenticator accepts is refused.
type MQTTAuth struct {
	Result      string    `json:"result"`
	IsSuperuser bool      `json:"is_superuser"`
	ExpireAt    int64     `json:"expire_at,omitempty"`
	ACL         []ACLRule `json:"acl,omitempty"`
}

func SignalsTopic(keyID string) string { return "ingest/" + keyID + "/signals" }

func FramesTopic(keyID string) string { return "ingest/" + keyID + "/frames" }

func ErrorsTopic(keyID string) string { return "ingest/" + keyID + "/errors" }

// KeyIDFromTopic is the inverse of SignalsTopic and FramesTopic. kind is
// signals or frames.
func KeyIDFromTopic(topic string) (keyID, kind string, ok bool) {
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] != "ingest" || (parts[2] != "signals" && parts[2] != "frames") || !strings.HasPrefix(parts[1], "mpk_") {
		return "", "", false
	}
	return parts[1], parts[2], true
}

var denied = &MQTTAuth{Result: "deny"}

// AuthenticateMQTT decides whether a client may connect to EMQX. Devices
// connect with their key ID as the username and the whole key as the
// password, and may then only publish to their own signals topic and read
// their own errors topic. Ingest's own subscriber is the only superuser.
// EMQX hands a session to whoever reconnects with its client ID, so client IDs
// are namespaced by key ID (or the ingest prefix) to stop session takeover.
func AuthenticateMQTT(ctx context.Context, r *Resolver, username, password, clientID string) (*MQTTAuth, error) {
	if username == config.MQTTUsername {
		if !strings.HasPrefix(clientID, config.MQTTClientIDPrefix) {
			return denied, nil
		}
		if config.MQTTPassword != "" && subtle.ConstantTimeCompare([]byte(password), []byte(config.MQTTPassword)) == 1 {
			return &MQTTAuth{Result: "allow", IsSuperuser: true}, nil
		}
		return denied, nil
	}
	keyID, _, ok := strings.Cut(password, ".")
	if !ok || keyID != username || !ownsClientID(keyID, clientID) {
		return denied, nil
	}
	id, err := r.Introspect(ctx, password)
	if err != nil {
		return deniedUnlessUnavailable(err)
	}
	up, err := r.ResolveKeyID(ctx, id.KeyID)
	if err != nil {
		return deniedUnlessUnavailable(err)
	}
	if up.EntityID != id.EntityID {
		return denied, nil
	}
	noRetain := false
	auth := &MQTTAuth{Result: "allow", ACL: []ACLRule{
		{Permission: "allow", Action: "publish", Topic: SignalsTopic(keyID), Retain: &noRetain},
		{Permission: "allow", Action: "publish", Topic: FramesTopic(keyID), Retain: &noRetain},
		{Permission: "allow", Action: "subscribe", Topic: ErrorsTopic(keyID)},
		{Permission: "deny", Action: "all", Topic: "#"},
	}}
	if up.KeyExpiresAt != nil {
		auth.ExpireAt = up.KeyExpiresAt.Unix()
	}
	return auth, nil
}

func ownsClientID(keyID, clientID string) bool {
	return clientID == keyID || strings.HasPrefix(clientID, keyID+"-")
}

func deniedUnlessUnavailable(err error) (*MQTTAuth, error) {
	if errors.Is(err, ErrUnavailable) {
		return nil, err
	}
	return denied, nil
}
