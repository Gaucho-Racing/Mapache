package sim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/packets"
)

func TestScenarioOptions(t *testing.T) {
	for _, args := range [][]string{
		{"-hz", "0"}, {"-hz", "3"}, {"-scenario", "unknown"}, {"-duration", "1ms"},
		{"-history", "8"}, {"-history", "1", "-duration", "30s"}, {"-preview", "-rotate-key"},
		{"-preview", "-duration", "30m"}, {"unexpected"},
		{"-offset", "1h"}, {"-history", "1", "-offset", "24h"}, {"-history", "1", "-offset", "-1m"},
	} {
		if _, err := ParseOptions(args, io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	shifted, err := ParseOptions([]string{"-history", "1", "-offset", "1h"}, io.Discard)
	if err != nil || shifted.Offset != time.Hour || !strings.Contains(shifted.queryURL(10310), "range=6h") {
		t.Fatalf("shifted history: %+v %v", shifted, err)
	}
	o, err := ParseOptions(nil, io.Discard)
	if err != nil || o.Hz != 10 || o.Duration != 0 || o.Days != 0 || o.Scenario != "practice" {
		t.Fatalf("defaults: %+v %v", o, err)
	}
	o, err = ParseOptions([]string{"-scenario", "query", "-preview"}, io.Discard)
	if err != nil || !o.preview || o.Duration != queryLap {
		t.Fatalf("preview: %+v %v", o, err)
	}
	var previewOut bytes.Buffer
	if err := preview(t.Context(), &previewOut, time.Unix(0, 0), o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(previewOut.String(), "9256 readings") || !strings.Contains(previewOut.String(), "5.1s") {
		t.Error(previewOut.String())
	}
	for _, days := range []int{0, 3} {
		o.Days = days
		link, err := url.Parse(o.queryURL(10310))
		if err != nil {
			t.Fatal(err)
		}
		params := link.Query()
		if (params.Get("live") == "true") != (days == 0) || !json.Valid([]byte(params.Get("queries"))) || !strings.Contains(params.Get("queries"), "max:sim.pack_current") {
			t.Error("unexpected prefilled query", link)
		}
	}
}

func TestQueryScenario(t *testing.T) {
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, hz := range []int{1, 2, 5, 10, 20, 25, 50} {
		t.Run(fmt.Sprintf("%dHz", hz), func(t *testing.T) {
			o := Options{Hz: hz, Days: 1, Duration: 2 * queryLap, Scenario: "query"}
			b, err := o.generate(t.Context(), start)
			if err != nil {
				t.Fatal(err)
			}
			byTime := map[int64]map[string]float64{}
			for _, r := range b.Signals {
				if byTime[r.TS] == nil {
					byTime[r.TS] = map[string]float64{}
				}
				if _, exists := byTime[r.TS][r.Name]; exists {
					t.Fatalf("duplicate %s", r.Name)
				}
				byTime[r.TS][r.Name] = r.Value
			}
			if len(byTime) != 132*hz {
				t.Fatalf("wrong frame count %d", len(byTime))
			}
			for elapsed := time.Duration(0); elapsed < o.Duration; elapsed += o.period() {
				frame := byTime[start.Add(elapsed).UnixMicro()]
				phase := elapsed % queryLap
				if frame["sim.lap"] != float64(elapsed/queryLap+1) {
					t.Fatalf("wrong lap at %v", elapsed)
				}
				speed, ok := frame["sim.speed"]
				if ok != (phase < 15*time.Second || phase >= 20*time.Second) || (ok && speed != frame["phone.gps.speed"]) {
					t.Fatalf("speed at %v", elapsed)
				}
				temp, ok := frame["sim.motor_temp"]
				if ok != (elapsed%time.Second == 0) || (ok && temp != frame["inverter.motor_temp"]) {
					t.Fatalf("temperature at %v", elapsed)
				}
				want := 0.0
				if phase == 35*time.Second {
					want = 150
				}
				if math.Abs(frame["sim.pack_current"]-frame["bcu.pack_current"]-want) > 1e-6 {
					t.Fatalf("current at %v", elapsed)
				}
			}
		})
	}
}

// Exercise the real MQTT encoder and QoS handshake without a Mapache stack.
func TestStreamMQTT(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	listener.SetDeadline(deadline)
	o := Options{Hz: 20, Duration: 400 * time.Millisecond, Scenario: "query"}
	done := make(chan error, 1)
	go func() { done <- stream(ctx, listener.Addr().String(), "mpk_test.secret", o) }()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(deadline)
	read := func(want byte) *packets.ControlPacket {
		t.Helper()
		for {
			p, err := packets.ReadPacket(conn)
			if err != nil {
				t.Fatal(err)
			}
			if p.Type == packets.PINGREQ {
				if _, err := packets.NewControlPacket(packets.PINGRESP).WriteTo(conn); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if p.Type != want {
				t.Fatalf("got %s, want type %d", p.PacketType(), want)
			}
			return p
		}
	}
	send := func(p *packets.ControlPacket) {
		t.Helper()
		if _, err := p.WriteTo(conn); err != nil {
			t.Fatal(err)
		}
	}
	read(packets.CONNECT)
	send(packets.NewControlPacket(packets.CONNACK))
	sub := read(packets.SUBSCRIBE)
	ack := packets.NewControlPacket(packets.SUBACK)
	ack.Content.(*packets.Suback).PacketID = sub.PacketID()
	ack.Content.(*packets.Suback).Reasons = []byte{1}
	send(ack)
	var received []reading
	var want batch
	for len(received) == 0 || len(received) < len(want.Signals) {
		pub := read(packets.PUBLISH).Content.(*packets.Publish)
		if pub.Topic != "ingest/mpk_test/signals" || pub.QoS != 1 {
			t.Fatalf("topic %s, QoS %d", pub.Topic, pub.QoS)
		}
		var got batch
		if err := json.Unmarshal(pub.Payload, &got); err != nil || len(got.Signals) == 0 {
			t.Fatalf("missing MQTT readings: %v", err)
		}
		if len(received) == 0 {
			want, err = o.generate(ctx, time.UnixMicro(got.Signals[0].TS))
			if err != nil {
				t.Fatal(err)
			}
			// Hold the first acknowledgement for several sampling periods.
			time.Sleep(4 * o.period())
		}
		received = append(received, got.Signals...)
		ack := packets.NewControlPacket(packets.PUBACK)
		ack.Content.(*packets.Puback).PacketID = pub.PacketID
		send(ack)
	}
	read(packets.DISCONNECT)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(received, want.Signals) {
		t.Fatalf("MQTT stream differs from offline run (%d vs %d readings)", len(received), len(want.Signals))
	}
}
