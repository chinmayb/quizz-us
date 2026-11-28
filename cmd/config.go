package cmd

import (
	log "log/slog"
	"os"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	port     *int
	grpcPort *int
	logLevel *string
)

// defaultHTTPPort returns the $PORT env var (set by hosts such as Render) when
// it is a valid port number, otherwise 8080. The --port flag still overrides it.
func defaultHTTPPort() int {
	if p, err := strconv.Atoi(os.Getenv("PORT")); err == nil && p > 0 && p < 65536 {
		return p
	}
	return 8080
}

// registerFlags defines the serve command's flags. It must run before cobra
// parses the command line (i.e. from init), otherwise cobra reports
// "unknown flag" for --port and friends.
func registerFlags(cmd *cobra.Command) {
	port = cmd.Flags().Int("port", defaultHTTPPort(), "http port (default: $PORT or 8080)")
	grpcPort = cmd.Flags().Int("grpc-port", 9090, "grpc port")
	logLevel = cmd.Flags().String("log-level", "info", "log level (debug, info, warn, error)")
}

func logParser(level string) log.Leveler {
	switch level {
	case "debug":
		return log.LevelDebug
	case "info":
		return log.LevelInfo
	case "warn":
		return log.LevelWarn
	case "error":
		return log.LevelError
	default:
		return log.LevelInfo
	}
}
