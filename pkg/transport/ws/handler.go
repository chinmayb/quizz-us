package ws

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	log "log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/websocket"

	pb "github.com/chinmayb/quizz-us/gen/go/api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

// defaultAllowedOrigins are always accepted (local development and the
// original production frontend). Extra origins come from ALLOWED_ORIGINS.
var defaultAllowedOrigins = []string{
	"http://localhost:8090", // dev frontend
	"http://localhost:8080", // server port
	"http://localhost:3001", // frontend dev server
	"http://127.0.0.1:8080", // server IP
	"http://127.0.0.1:3001", // frontend dev server
	"https://quizz.us",      // production frontend
}

// allowedOrigins builds the origin allowlist from the defaults plus a
// comma-separated list (typically the ALLOWED_ORIGINS env var).
func allowedOrigins(extra string) map[string]bool {
	allowed := make(map[string]bool, len(defaultAllowedOrigins))
	for _, o := range defaultAllowedOrigins {
		allowed[o] = true
	}
	for _, o := range strings.Split(extra, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			allowed[o] = true
		}
	}
	return allowed
}

// checkOrigin reports whether a WebSocket upgrade from the request's Origin is
// permitted by the allowlist.
func checkOrigin(allowed map[string]bool, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" { // Allow file:// origins (when opening HTML files directly)
		return true
	}
	if allowed[origin] {
		return true
	}
	// For development, allow requests made directly against the local server
	return r.Host == "127.0.0.1:8080" || r.Host == "localhost:8080"
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return checkOrigin(allowedOrigins(os.Getenv("ALLOWED_ORIGINS")), r)
	},
}

// WSHandler is a websocket handler, that returns the mux object for handling web socket request
// this interacts with the grpc stream backend to return the question & answer from the user
func WSHandler(ctx context.Context, log log.Logger, client pb.GamesClient) *http.ServeMux {
	httpMux := http.NewServeMux()
	// Health check for hosting platforms (e.g. Render) and keep-warm pings
	httpMux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	httpMux.HandleFunc("/playws", func(w http.ResponseWriter, r *http.Request) {
		// Upgrade HTTP connection to WebSocket
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Error("Failed to upgrade WebSocket", "err", err)
			return
		}
		defer func() {
			if err := ws.Close(); err != nil {
				log.Error("failed to close websocket", "reason", err)
			}
		}()

		// Start Play when the user joins the game & UI hits the websocket
		stream, err := client.Play(ctx)
		if err != nil {
			log.Info("Failed to initiate gRPC stream: %v", "err", err)
			return
		}
		done := make(chan struct{})

		// Goroutine: user -> WebSocket -> game grpc stream
		go func() {
			defer close(done)
			for {
				// read messages from web socket
				_, data, err := ws.ReadMessage()
				if err != nil {
					log.Error("WebSocket read error", "reason", err)
					if closeErr := stream.CloseSend(); closeErr != nil {
						log.Error("failed to close grpc stream", "reason", closeErr)
					}
					return
				}

				gamePlay, err := parseWebSocketMessage(data)
				if err != nil {
					log.Error("invalid websocket payload", "reason", err)
					if writeErr := writeWebSocketError(ws, err.Error()); writeErr != nil {
						log.Error("failed to send error to websocket client", "reason", writeErr)
						if closeErr := stream.CloseSend(); closeErr != nil {
							log.Error("failed to close grpc stream", "reason", closeErr)
						}
						return
					}
					continue
				}

				if err := stream.Send(gamePlay); err != nil {
					log.Error("failed to send message to grpc server", "reason", err)
					return
				}
			}
		}()

		// Goroutine: game grpc stream -> WebSocket -> user
		go func() {
			for {
				resp, err := stream.Recv()
				if err != nil {
					// Tell the client why the stream ended when it's a user-facing
					// problem (e.g. unknown game code), before closing.
					if msg, ok := clientFacingStreamError(err); ok {
						if writeErr := writeWebSocketError(ws, msg); writeErr != nil {
							log.Error("failed to send stream error to websocket client", "reason", writeErr)
						}
					}
					if writeErr := writeCloseFrame(ws, "gRPC stream closed"); writeErr != nil {
						log.Error("WebSocket close message error", "reason", writeErr)
					}
					return
				}
				payload, err := buildWebSocketPayload(resp)
				if err != nil {
					log.Error("failed to marshal response payload", "reason", err)
					if writeErr := writeWebSocketError(ws, "internal server error"); writeErr != nil {
						log.Error("failed to notify websocket client about marshal error", "reason", writeErr)
						return
					}
					continue
				}

				err = ws.WriteMessage(websocket.TextMessage, payload)
				if err != nil {
					log.Error("WebSocket write error", "reason", err)
					return
				}
			}
		}()

		<-done
	})
	return httpMux
}

type websocketIncomingMessage struct {
	ID      string                    `json:"id"`
	Code    string                    `json:"code"`
	Name    string                    `json:"name,omitempty"`
	Action  string                    `json:"action,omitempty"`
	Command *websocketIncomingCommand `json:"command,omitempty"`
}

type websocketIncomingCommand struct {
	ID            string `json:"id"`
	PlayerAnswer  string `json:"player_answer,omitempty"`
	Question      string `json:"question,omitempty"`
	CorrectAnswer string `json:"correct_answer,omitempty"`
}

type websocketOutgoingMessage struct {
	ID      string          `json:"id,omitempty"`
	Code    string          `json:"code,omitempty"`
	Action  string          `json:"action,omitempty"`
	Command json.RawMessage `json:"command,omitempty"`
	Summary json.RawMessage `json:"summary,omitempty"`
	Error   *websocketError `json:"error,omitempty"`
}

type websocketError struct {
	Message string `json:"message"`
}

var protoMarshalOptions = protojson.MarshalOptions{
	UseProtoNames: true,
}

func parseWebSocketMessage(data []byte) (*pb.GamePlay, error) {
	var msg websocketIncomingMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}

	if msg.ID == "" {
		return nil, errors.New("player id is required")
	}
	if msg.Code == "" {
		return nil, errors.New("game code is required")
	}

	gamePlay := &pb.GamePlay{
		Id:   msg.ID,
		Code: msg.Code,
		Name: msg.Name,
	}

	if msg.Command != nil {
		gamePlay.Cmd = &pb.GamePlay_Command{Command: &pb.GamePlayCommand{
			Id:            msg.Command.ID,
			PlayerAnswer:  msg.Command.PlayerAnswer,
			Question:      msg.Command.Question,
			CorrectAnswer: msg.Command.CorrectAnswer,
		}}
		return gamePlay, nil
	}

	if msg.Action == "" {
		return nil, errors.New("action or command is required")
	}

	action, err := actionFromString(msg.Action)
	if err != nil {
		return nil, err
	}

	gamePlay.Cmd = &pb.GamePlay_Action{Action: action}

	return gamePlay, nil
}

func buildWebSocketPayload(msg *pb.GamePlay) ([]byte, error) {
	if msg == nil {
		return nil, errors.New("gameplay response is nil")
	}

	out := websocketOutgoingMessage{
		ID:   msg.GetId(),
		Code: msg.GetCode(),
	}

	switch cmd := msg.GetCmd().(type) {
	case *pb.GamePlay_Action:
		out.Action = actionToString(cmd.Action)
	case *pb.GamePlay_Command:
		if cmd.Command != nil {
			raw, err := protoMarshalOptions.Marshal(cmd.Command)
			if err != nil {
				return nil, err
			}
			out.Command = raw
		}
	case *pb.GamePlay_Summary:
		if cmd.Summary != nil {
			raw, err := protoMarshalOptions.Marshal(cmd.Summary)
			if err != nil {
				return nil, err
			}
			out.Summary = raw
		}
	default:
		// no-op for unknown or unset command types
	}

	return json.Marshal(out)
}

func actionFromString(action string) (pb.GamePlayAction, error) {
	normalized := strings.ToUpper(strings.TrimSpace(action))
	switch normalized {
	case "JOIN":
		return pb.GamePlayAction_JOIN, nil
	case "HEARTBEAT":
		return pb.GamePlayAction_HEARTBEAT, nil
	case "BEGIN":
		return pb.GamePlayAction_BEGIN, nil
	case "END":
		return pb.GamePlayAction_END, nil
	case "UNKNOWN", "":
		return pb.GamePlayAction_UNKNOWN, nil
	default:
		return pb.GamePlayAction_UNKNOWN, errors.New("unsupported action: " + action)
	}
}

func actionToString(action pb.GamePlayAction) string {
	if name, ok := pb.GamePlayAction_name[int32(action)]; ok {
		return name
	}
	return "UNKNOWN"
}

// clientFacingStreamError returns the message to show a player when the gRPC
// stream ends with an error. Only a safe set of status codes is forwarded so
// internal errors are never leaked to the browser.
func clientFacingStreamError(err error) (string, bool) {
	if err == nil || errors.Is(err, io.EOF) {
		return "", false
	}
	st, ok := status.FromError(err)
	if !ok {
		return "", false
	}
	switch st.Code() {
	case codes.NotFound, codes.InvalidArgument, codes.PermissionDenied, codes.FailedPrecondition:
		return st.Message(), true
	}
	return "", false
}

// writeCloseFrame sends a normal-closure close frame. The payload must start
// with a 2-byte status code; raw text would be misread as one (a protocol error).
func writeCloseFrame(ws *websocket.Conn, reason string) error {
	return ws.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, reason))
}

func writeWebSocketError(ws *websocket.Conn, message string) error {
	payload, err := json.Marshal(websocketOutgoingMessage{
		Error: &websocketError{Message: message},
	})
	if err != nil {
		return err
	}

	return ws.WriteMessage(websocket.TextMessage, payload)
}
