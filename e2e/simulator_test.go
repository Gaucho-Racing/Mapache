package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/gaucho-racing/mapache/simulator/sim"
)

func TestSimulatorIntegration(t *testing.T) {
	if (baseURL != "http://localhost:20310" && baseURL != "http://127.0.0.1:20310") || (mqttAddr != "localhost:11883" && mqttAddr != "127.0.0.1:11883") {
		t.Skip("the development simulator is restricted to the local e2e stack")
	}
	org, car, device, connection, owner := connectedDevice(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	report := sim.CheckE2E(ctx, org.ID, car.ID, device.ID, owner.Token, connection.APIKey)
	for _, check := range report.Checks {
		t.Logf("%s: %s", check.Name, check.Detail)
	}
	if !report.Passed || report.Readings != 18732 {
		t.Fatalf("integration check failed after %d readings", report.Readings)
	}
}
