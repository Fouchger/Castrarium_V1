// Package irc is a minimal IRC client for the Grabber module's instant-grab
// engine (#391): just enough to connect, join a channel, keep the
// connection alive, and hand the caller every PRIVMSG line seen on it. Not
// a general-purpose IRC library -- trackers' own announce bots need
// nothing beyond this.
package irc

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"time"
)

// Config is one tracker's connection details (mirrors db.IrcDefinition,
// kept separate so this package has no dependency on internal/db).
type Config struct {
	Server        string
	Port          int
	TLS           bool
	Channel       string
	Nick          string
	InviteCommand string // sent as a raw line after joining, if set (e.g. an invite-bot command)
}

// Run connects to cfg's server, joins its channel, and calls onAnnounce for
// every PRIVMSG line seen on that channel. It reconnects with backoff on
// any connection error, and returns only when ctx is canceled.
func Run(ctx context.Context, cfg Config, onAnnounce func(line string)) {
	backoff := 5 * time.Second
	const maxBackoff = 5 * time.Minute

	for ctx.Err() == nil {
		if err := runOnce(ctx, cfg, onAnnounce); err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < maxBackoff {
				backoff *= 2
			}
			continue
		}
		backoff = 5 * time.Second
	}
}

func runOnce(ctx context.Context, cfg Config, onAnnounce func(line string)) error {
	addr := fmt.Sprintf("%s:%d", cfg.Server, cfg.Port)
	dialer := &net.Dialer{Timeout: 30 * time.Second}

	var conn net.Conn
	var err error
	if cfg.TLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: cfg.Server})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connecting to %s: %w", addr, err)
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	writeLine(conn, "NICK "+cfg.Nick)
	writeLine(conn, "USER "+cfg.Nick+" 0 * :"+cfg.Nick)

	joined := false
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimRight(scanner.Text(), "\r\n")
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "PING ") {
			writeLine(conn, "PONG "+strings.TrimPrefix(line, "PING "))
			continue
		}

		// Numeric 001 = RPL_WELCOME: registration finished, safe to join.
		if !joined && strings.Contains(line, " 001 ") {
			writeLine(conn, "JOIN "+cfg.Channel)
			if cfg.InviteCommand != "" {
				writeLine(conn, cfg.InviteCommand)
			}
			joined = true
			continue
		}

		if msg, ok := parsePrivmsg(line, cfg.Channel); ok {
			onAnnounce(msg)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return fmt.Errorf("connection to %s closed", addr)
}

// parsePrivmsg extracts the trailing text of a PRIVMSG targeted at channel,
// e.g. ":bot!user@host PRIVMSG #channel :New Torrent: ..." -> "New Torrent: ...".
func parsePrivmsg(line, channel string) (string, bool) {
	idx := strings.Index(line, "PRIVMSG "+channel+" :")
	if idx == -1 {
		return "", false
	}
	return line[idx+len("PRIVMSG "+channel+" :"):], true
}

func writeLine(conn net.Conn, line string) {
	_, _ = conn.Write([]byte(line + "\r\n"))
}
