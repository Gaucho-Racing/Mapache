package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gaucho-racing/mapache/query/service"
	"github.com/gin-gonic/gin"
)

const (
	maxLiveQueries = 8
	// reauthEvery is how long a connection lasts without a fresh access
	// token, a little over a token's lifetime.
	reauthEvery = 16 * time.Minute
)

type clientMessage struct {
	Type  string `json:"type"`
	Token string `json:"token"`
	service.LiveRequest
}

type serverMessage struct {
	Type    string `json:"type"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message,omitempty"`
	Query   string `json:"query,omitempty"`
	Pos     *int   `json:"pos,omitempty"`
}

// Live is a WebSocket for live queries. The first message must be
// {"type":"auth","token":...}; then the client sends subscribe and
// unsubscribe messages and re-authenticates before its token expires.
// Authentication is by token rather than cookie, so any origin may connect.
func Live(c *gin.Context) {
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
		CompressionMode:    websocket.CompressionContextTakeover,
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	s := &liveConn{conn: conn, org: c.Param("org"), vehicle: c.Param("vehicle"), queries: map[string]context.CancelFunc{}}
	status, reason := s.serve(ctx)
	cancel()
	s.wg.Wait()
	conn.Close(status, reason)
}

type liveConn struct {
	conn         *websocket.Conn
	org, vehicle string
	wg           sync.WaitGroup
	mu           sync.Mutex
	queries      map[string]context.CancelFunc
}

func (s *liveConn) write(ctx context.Context, v any) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, s.conn, v)
}

func (s *liveConn) authenticate(ctx context.Context, token string) (websocket.StatusCode, string) {
	_, status, msg := authorize(ctx, token, s.org, s.vehicle)
	switch status {
	case 0:
		return 0, ""
	case http.StatusServiceUnavailable:
		return websocket.StatusTryAgainLater, msg
	}
	return websocket.StatusPolicyViolation, msg
}

func (s *liveConn) serve(ctx context.Context) (websocket.StatusCode, string) {
	authCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	var first clientMessage
	err := wsjson.Read(authCtx, s.conn, &first)
	cancel()
	if err != nil || first.Type != "auth" {
		return websocket.StatusPolicyViolation, "send {\"type\":\"auth\",\"token\":...} first"
	}
	if status, msg := s.authenticate(ctx, first.Token); status != 0 {
		return status, msg
	}
	if err := s.write(ctx, serverMessage{Type: "ready"}); err != nil {
		return websocket.StatusGoingAway, ""
	}

	deadline := time.Now().Add(reauthEvery)
	for {
		readCtx, cancel := context.WithDeadline(ctx, deadline)
		var m clientMessage
		err := wsjson.Read(readCtx, s.conn, &m)
		cancel()
		switch {
		case err == nil:
		case errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil:
			return websocket.StatusPolicyViolation, "access token expired; reconnect"
		case websocket.CloseStatus(err) != -1 || ctx.Err() != nil:
			return websocket.StatusNormalClosure, ""
		default:
			var syntax *json.SyntaxError
			if errors.As(err, &syntax) {
				return websocket.StatusUnsupportedData, "messages must be JSON"
			}
			return websocket.StatusNormalClosure, ""
		}
		switch m.Type {
		case "auth":
			if status, msg := s.authenticate(ctx, m.Token); status != 0 {
				return status, msg
			}
			deadline = time.Now().Add(reauthEvery)
		case "subscribe":
			s.subscribe(ctx, m.LiveRequest)
		case "unsubscribe":
			s.stop(m.LiveRequest.ID)
		default:
			_ = s.write(ctx, serverMessage{Type: "error", ID: m.LiveRequest.ID, Message: "unknown message type " + m.Type})
		}
	}
}

func (s *liveConn) stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.queries[id]; ok {
		cancel()
		delete(s.queries, id)
	}
}

func (s *liveConn) subscribe(ctx context.Context, req service.LiveRequest) {
	q, err := service.ParseLive(req)
	if err != nil {
		s.reportError(ctx, req.ID, err)
		return
	}
	s.stop(req.ID)
	s.mu.Lock()
	if len(s.queries) >= maxLiveQueries {
		s.mu.Unlock()
		_ = s.write(ctx, serverMessage{Type: "error", ID: req.ID, Message: "a connection may run 8 live queries at once"})
		return
	}
	qctx, cancel := context.WithCancel(ctx)
	s.queries[req.ID] = cancel
	s.mu.Unlock()

	s.wg.Go(func() {
		defer s.stop(req.ID)
		err := q.Run(qctx, hub, s.org, s.vehicle, func(u *service.LiveUpdate) error { return s.write(qctx, u) })
		if err != nil && qctx.Err() == nil {
			s.reportError(ctx, req.ID, err)
		}
	})
}

func (s *liveConn) reportError(ctx context.Context, id string, err error) {
	msg := serverMessage{Type: "error", ID: id}
	var invalid *service.ValidationError
	if errors.As(err, &invalid) {
		msg.Message, msg.Query, msg.Pos = invalid.Message, invalid.Query, invalid.Pos
	} else {
		slog.Error("live query", "error", err)
		msg.Message = "this live query stopped; retry later"
	}
	_ = s.write(ctx, msg)
}
