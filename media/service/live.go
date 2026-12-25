package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/pkg/credential"
	"github.com/livekit/protocol/auth"
)

var ErrLiveDisabled = errors.New("live video is not set up on this server")

// LiveToken lets a LiveKit client join one vehicle's live room.
type LiveToken struct {
	URL       string    `json:"url"`
	Room      string    `json:"room"`
	Identity  string    `json:"identity"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// LiveRoom names a vehicle's room after its organization too, so a member
// who names another organization's vehicle under their own lands in an
// empty room rather than that vehicle's stream.
func LiveRoom(orgID, vehicleID string) string {
	return orgID + "." + vehicleID
}

// PublishToken lets a device stream camera and microphone for the vehicle its
// key uploads for. A device publishing again replaces its earlier session.
func PublishToken(up *credential.Uploader) (*LiveToken, error) {
	return liveToken(up.DeviceID, LiveRoom(up.OrgID, up.VehicleID), &auth.VideoGrant{
		CanPublishSources: []string{"camera", "microphone"},
		CanSubscribe:      new(false),
		CanPublishData:    new(false),
	})
}

// WatchToken lets a member watch a vehicle's room without publishing. Viewers
// are hidden from the device, and each gets its own identity so one person
// can watch from several tabs.
func WatchToken(entityID, orgID, vehicleID string) (*LiveToken, error) {
	if !strings.HasPrefix(vehicleID, "veh_") {
		return nil, &ValidationError{Message: "vehicle must be a vehicle ID"}
	}
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return nil, err
	}
	return liveToken(entityID+"."+hex.EncodeToString(suffix), LiveRoom(orgID, vehicleID), &auth.VideoGrant{
		CanPublish:     new(false),
		CanPublishData: new(false),
		CanSubscribe:   new(true),
		Hidden:         true,
	})
}

func liveToken(identity, room string, grant *auth.VideoGrant) (*LiveToken, error) {
	if !config.LiveEnabled() {
		return nil, ErrLiveDisabled
	}
	grant.RoomJoin = true
	grant.Room = room
	expiresAt := time.Now().Add(config.LiveTokenTTL)
	token, err := auth.NewAccessToken(config.LiveKitAPIKey, config.LiveKitAPISecret).
		SetIdentity(identity).
		SetValidFor(config.LiveTokenTTL).
		SetVideoGrant(grant).
		ToJWT()
	if err != nil {
		return nil, err
	}
	return &LiveToken{URL: config.LiveKitURL, Room: room, Identity: identity, Token: token, ExpiresAt: expiresAt}, nil
}
