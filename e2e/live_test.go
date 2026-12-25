package e2e

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Matches the LiveKit keys media gets in docker-compose.yaml.
const (
	liveKitURL       = "ws://localhost:7880"
	liveKitAPIKey    = "mapache-local"
	liveKitAPISecret = "mapache-local-livekit-secret-0123456789"
)

type liveToken struct {
	URL       string    `json:"url"`
	Room      string    `json:"room"`
	Identity  string    `json:"identity"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type liveGrant struct {
	RoomJoin          bool     `json:"roomJoin"`
	Room              string   `json:"room"`
	CanPublish        *bool    `json:"canPublish"`
	CanSubscribe      *bool    `json:"canSubscribe"`
	CanPublishData    *bool    `json:"canPublishData"`
	CanPublishSources []string `json:"canPublishSources"`
	Hidden            bool     `json:"hidden"`
}

type liveClaims struct {
	Issuer  string    `json:"iss"`
	Subject string    `json:"sub"`
	Expiry  int64     `json:"exp"`
	Video   liveGrant `json:"video"`
}

func watchPath(o org, vehicleID string) string {
	return "/api/media/orgs/" + o.ID + "/vehicles/" + vehicleID + "/live/watch"
}

// liveTokenClaims checks a token's HS256 signature against the LiveKit
// secret, as LiveKit would, and returns its claims.
func liveTokenClaims(t *testing.T, token string) liveClaims {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	mac := hmac.New(sha256.New, []byte(liveKitAPISecret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		t.Fatalf("token signature does not verify with the LiveKit secret")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode token payload: %v", err)
	}
	var claims liveClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("decode token claims %s: %v", payload, err)
	}
	if claims.Issuer != liveKitAPIKey {
		t.Errorf("iss = %q, want %q", claims.Issuer, liveKitAPIKey)
	}
	if exp := time.Unix(claims.Expiry, 0); exp.Before(time.Now()) || exp.After(time.Now().Add(2*time.Hour)) {
		t.Errorf("exp = %v", exp)
	}
	return claims
}

func TestLiveTokens(t *testing.T) {
	o, v, d, key, owner := connectedDevice(t)
	room := o.ID + "." + v.ID

	var publish liveToken
	call(t, http.MethodPost, "/api/media/live/publish", nil, key.APIKey).expect(t, http.StatusOK).decode(t, &publish)
	if publish.URL != liveKitURL || publish.Room != room || publish.Identity != d.ID {
		t.Fatalf("publish token = %+v", publish)
	}
	claims := liveTokenClaims(t, publish.Token)
	g := claims.Video
	if claims.Subject != d.ID || !g.RoomJoin || g.Room != room || g.Hidden {
		t.Errorf("publish claims = %+v", claims)
	}
	if strings.Join(g.CanPublishSources, ",") != "camera,microphone" || g.CanSubscribe == nil || *g.CanSubscribe || g.CanPublishData == nil || *g.CanPublishData {
		t.Errorf("publish grant = %+v", g)
	}
	call(t, http.MethodPost, "/api/media/live/publish", nil, deviceToken(t, key.APIKey)).expect(t, http.StatusOK)

	member := join(t, o, owner)
	var first, second liveToken
	call(t, http.MethodPost, watchPath(o, v.ID), nil, member.Token).expect(t, http.StatusOK).decode(t, &first)
	call(t, http.MethodPost, watchPath(o, v.ID), nil, member.Token).expect(t, http.StatusOK).decode(t, &second)
	if first.Room != room || !strings.HasPrefix(first.Identity, member.ID+".") || first.Identity == second.Identity {
		t.Fatalf("watch tokens = %+v, %+v", first, second)
	}
	claims = liveTokenClaims(t, first.Token)
	g = claims.Video
	if claims.Subject != first.Identity || !g.RoomJoin || g.Room != room || !g.Hidden || len(g.CanPublishSources) != 0 {
		t.Errorf("watch claims = %+v", claims)
	}
	if g.CanPublish == nil || *g.CanPublish || g.CanPublishData == nil || *g.CanPublishData || g.CanSubscribe == nil || !*g.CanSubscribe {
		t.Errorf("watch grant = %+v", g)
	}

	call(t, http.MethodPost, "/api/media/live/publish", nil, owner.Token).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, "/api/media/live/publish", nil, "").expect(t, http.StatusUnauthorized)
	call(t, http.MethodPost, watchPath(o, v.ID), nil, key.APIKey).expect(t, http.StatusForbidden)
	call(t, http.MethodPost, watchPath(o, "gr26"), nil, member.Token).expect(t, http.StatusBadRequest)

	outsider := newUser(t)
	call(t, http.MethodPost, watchPath(o, v.ID), nil, outsider.Token).expect(t, http.StatusNotFound)

	// Naming another organization's vehicle under your own only reaches an
	// empty room of your own organization.
	elsewhere := createOrg(t, outsider)
	var stray liveToken
	call(t, http.MethodPost, watchPath(elsewhere, v.ID), nil, outsider.Token).expect(t, http.StatusOK).decode(t, &stray)
	if stray.Room == room {
		t.Errorf("outsider reached the vehicle's room %q", stray.Room)
	}
}
