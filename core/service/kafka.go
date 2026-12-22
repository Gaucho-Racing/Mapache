package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/pkg/permission"
)

var (
	ErrKafkaOff         = errors.New("kafka ingest is not available on this deployment")
	ErrKafkaUnavailable = errors.New("could not update kafka topics right now; retry")
)

var ingestClient = &http.Client{Timeout: 30 * time.Second}

// EnableKafka creates the connection's Kafka topics and ACLs through ingest,
// then marks Kafka on. Calling it again recreates anything missing.
func EnableKafka(actor Actor, orgID, vehicleID, deviceID string) (*Connection, error) {
	if err := requireActiveVehicle(actor, orgID, vehicleID); err != nil {
		return nil, err
	}
	conn, err := getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	if err := provisionKafka(conn.APIKeyID); err != nil {
		return nil, err
	}
	err = database.DB.Exec(`UPDATE core.device_vehicles SET kafka_enabled_at = COALESCE(kafka_enabled_at, now())
		WHERE device_id = ? AND vehicle_id = ?`, deviceID, vehicleID).Error
	if err != nil {
		return nil, fmt.Errorf("enable kafka: %w", err)
	}
	return getConnection(database.DB, orgID, vehicleID, deviceID)
}

// DisableKafka revokes the key's Kafka access, then marks Kafka off. Its topics
// stay until the key is retired, so turning Kafka on again reuses them. It
// works on archived vehicles, like disconnecting.
func DisableKafka(actor Actor, orgID, vehicleID, deviceID string) (*Connection, error) {
	if _, err := requirePermission(database.DB, orgID, actor, permission.DevicesManage); err != nil {
		return nil, err
	}
	if _, err := getVehicle(database.DB, orgID, vehicleID); err != nil {
		return nil, err
	}
	conn, err := getConnection(database.DB, orgID, vehicleID, deviceID)
	if err != nil {
		return nil, err
	}
	if err := kafkaKeyRequest(http.MethodDelete, conn.APIKeyID, "/access"); err != nil {
		return nil, err
	}
	err = database.DB.Exec(`UPDATE core.device_vehicles SET kafka_enabled_at = NULL
		WHERE device_id = ? AND vehicle_id = ?`, deviceID, vehicleID).Error
	if err != nil {
		return nil, fmt.Errorf("disable kafka: %w", err)
	}
	return getConnection(database.DB, orgID, vehicleID, deviceID)
}

// releaseKafka deletes a retired key's topics. Its key is already revoked, so
// a failure only leaves idle topics behind; it is logged rather than returned.
func releaseKafka(keyID string) {
	if err := kafkaKeyRequest(http.MethodDelete, keyID, ""); err != nil {
		slog.Error("delete kafka topics of a retired key", "key_id", keyID, "error", err)
	}
}

func provisionKafka(keyID string) error { return kafkaKeyRequest(http.MethodPut, keyID, "") }

func kafkaKeyRequest(method, keyID, suffix string) error {
	ctx, cancel := context.WithTimeout(context.Background(), ingestClient.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, config.IngestServiceURL+"/internal/kafka/keys/"+url.PathEscape(keyID)+suffix, nil)
	if err != nil {
		return err
	}
	resp, err := ingestClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKafkaUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return ErrKafkaOff
	default:
		return fmt.Errorf("%w: ingest returned %d", ErrKafkaUnavailable, resp.StatusCode)
	}
}
