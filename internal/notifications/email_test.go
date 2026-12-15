package notifications

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestBuildMIMEMessage(t *testing.T) {
	msg := string(buildMIMEMessage("from@example.com", "to@example.com", "Test subject", "Test body"))

	for _, want := range []string{
		"From: from@example.com",
		"To: to@example.com",
		"Subject: Test subject",
		"Test body",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q:\n%s", want, msg)
		}
	}
}

func TestLogEmailSender_NeverErrors(t *testing.T) {
	sender := NewLogEmailSender(slog.Default())
	if err := sender.Send(context.Background(), "to@example.com", "subject", "body"); err != nil {
		t.Errorf("Send() returned error: %v", err)
	}
}

// fakeSMTPServer is a minimal SMTP server: just enough protocol to accept one message and record
// it, so SMTPEmailSender's real wire behavior is actually exercised, not assumed.
type fakeSMTPServer struct {
	addr     string
	received chan string // the DATA payload
}

func newFakeSMTPServer(t *testing.T) *fakeSMTPServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	srv := &fakeSMTPServer{addr: ln.Addr().String(), received: make(chan string, 1)}

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		r := bufio.NewReader(conn)

		w("220 fake.smtp ready")
		var dataLines []string
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")

			if inData {
				if line == "." {
					srv.received <- strings.Join(dataLines, "\n")
					w("250 OK")
					inData = false
					continue
				}
				dataLines = append(dataLines, line)
				continue
			}

			switch {
			case strings.HasPrefix(strings.ToUpper(line), "EHLO"), strings.HasPrefix(strings.ToUpper(line), "HELO"):
				w("250 fake.smtp")
			case strings.HasPrefix(strings.ToUpper(line), "MAIL FROM"):
				w("250 OK")
			case strings.HasPrefix(strings.ToUpper(line), "RCPT TO"):
				w("250 OK")
			case strings.ToUpper(line) == "DATA":
				w("354 go ahead")
				inData = true
			case strings.ToUpper(line) == "QUIT":
				w("221 bye")
				return
			default:
				w("250 OK")
			}
		}
	}()

	return srv
}

func TestSMTPEmailSender_Send(t *testing.T) {
	srv := newFakeSMTPServer(t)
	host, portStr, err := net.SplitHostPort(srv.addr)
	if err != nil {
		t.Fatalf("splitting fake server address: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parsing fake server port: %v", err)
	}

	sender := NewSMTPEmailSender(SMTPConfig{Host: host, Port: port, From: "castrarium@example.com"})
	if err := sender.Send(context.Background(), "user@example.com", "Reset your password", "link: http://example.com/reset/abc"); err != nil {
		t.Fatalf("Send() returned error: %v", err)
	}

	select {
	case data := <-srv.received:
		if !strings.Contains(data, "Reset your password") {
			t.Errorf("DATA payload missing subject:\n%s", data)
		}
		if !strings.Contains(data, "link: http://example.com/reset/abc") {
			t.Errorf("DATA payload missing body:\n%s", data)
		}
	default:
		t.Fatal("fake SMTP server never received a DATA payload")
	}
}
