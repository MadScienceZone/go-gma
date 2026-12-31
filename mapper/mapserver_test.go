package mapper

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/MadScienceZone/go-gma/v5/auth"
)

type stubMapServer struct {
	personalPasswords map[string][]byte
}

func (s *stubMapServer) Log(...any)          {}
func (s *stubMapServer) Logf(string, ...any) {}
func (s *stubMapServer) GetPersonalCredentials(user string) []byte {
	if s.personalPasswords == nil {
		return nil
	}
	secret, ok := s.personalPasswords[user]
	if !ok {
		return nil
	}
	return secret
}
func (s *stubMapServer) GetClientPreamble() *ClientPreamble {
	return &ClientPreamble{}
}
func (s *stubMapServer) HandleServerMessage(MessagePayload, *ClientConnection) {}
func (s *stubMapServer) AddClient(*ClientConnection)                           {}
func (s *stubMapServer) RemoveClient(*ClientConnection)                        {}
func (s *stubMapServer) SendGameState(*ClientConnection)                       {}
func (s *stubMapServer) GetAllowedClients() []PackageUpdate                    { return nil }
func (s *stubMapServer) QueryMessageIdRange() (int, int, error)                { return 0, 0, nil }
func (s *stubMapServer) PrepareY2() (ServerStateMessagePayload, error) {
	return ServerStateMessagePayload{}, nil
}

func runLoginAttempt(
	t *testing.T,
	srv *stubMapServer,
	srvAuth *auth.Authenticator,
	username string,
	password []byte,
) (granted *GrantedMessagePayload, denied *DeniedMessagePayload, srvErr error) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()

		cc, err := NewClientConnection(conn,
			WithServer(srv),
			WithClientAuthenticator(srvAuth),
		)
		if err != nil {
			done <- err
			return
		}
		now := time.Now()
		cc.loginClient(ctx, done, now, now)
	}()

	rawClient, err := net.DialTimeout("tcp", ln.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatalf("failed to dial test server: %v", err)
	}
	defer rawClient.Close()
	_ = rawClient.SetDeadline(time.Now().Add(5 * time.Second))

	clientConn := NewMapConnection(rawClient)
	clientConn.debug = func(DebugFlags, string) {}
	clientConn.debugf = func(DebugFlags, string, ...any) {}

	// Read Protocol and Challenge messages from the server
	var challenge ChallengeMessagePayload
	for {
		pkt, err := clientConn.Receive()
		if err != nil {
			t.Fatalf("error reading server greeting: %v", err)
		}
		switch p := pkt.(type) {
		case ProtocolMessagePayload:
			continue
		case ChallengeMessagePayload:
			challenge = p
			goto gotChallenge
		default:
			t.Fatalf("unexpected greeting packet %T: %+v", pkt, pkt)
		}
	}

gotChallenge:
	clientAuth := auth.NewClientAuthenticator(username, password, "unit-test")
	resp, err := clientAuth.AcceptChallengeBytesWithIterations(challenge.Challenge, challenge.Iterations)
	if err != nil {
		t.Fatalf("failed to compute client auth response: %v", err)
	}
	clientConn.Send(Auth, AuthMessagePayload{
		User:     username,
		Response: resp,
		Client:   "unit-test",
	})
	if err := clientConn.Flush(); err != nil {
		t.Fatalf("failed to send AUTH response: %v", err)
	}

	pkt, err := clientConn.Receive()
	if err != nil {
		t.Fatalf("expected GRANTED or DENIED from server, got read error: %v", err)
	}
	switch p := pkt.(type) {
	case GrantedMessagePayload:
		granted = &p
		// Drain remaining handshake messages (ServerState, Ready)
		for {
			next, err := clientConn.Receive()
			if err != nil {
				t.Fatalf("error draining post-GRANTED handshake: %v", err)
			}
			if _, ok := next.(ReadyMessagePayload); ok {
				break
			}
		}
	case DeniedMessagePayload:
		denied = &p
	default:
		t.Fatalf("unexpected auth reply packet %T: %+v", pkt, pkt)
	}

	srvErr = <-done
	return granted, denied, srvErr
}

func TestLoginClient_DisabledCommonPlayerPassword(t *testing.T) {
	srv := &stubMapServer{
		personalPasswords: map[string][]byte{
			"alice": []byte("alice-secret"),
			"empty": []byte(""),
		},
	}

	t.Run("personal user succeeds when common password disabled", func(t *testing.T) {
		srvAuth := &auth.Authenticator{GmSecret: []byte("gm-secret")}
		granted, denied, srvErr := runLoginAttempt(t, srv, srvAuth, "alice", []byte("alice-secret"))
		if srvErr != nil {
			t.Fatalf("unexpected server error: %v", srvErr)
		}
		if denied != nil {
			t.Fatalf("expected GRANTED, got DENIED: %+v", denied)
		}
		if granted == nil || granted.User != "alice" {
			t.Fatalf("expected GRANTED for alice, got %+v", granted)
		}
		if srvAuth.GmMode {
			t.Errorf("expected GmMode=false for personal user login")
		}
	})

	t.Run("GM succeeds when common password disabled", func(t *testing.T) {
		srvAuth := &auth.Authenticator{GmSecret: []byte("gm-secret")}
		granted, denied, srvErr := runLoginAttempt(t, srv, srvAuth, "GM", []byte("gm-secret"))
		if srvErr != nil {
			t.Fatalf("unexpected server error: %v", srvErr)
		}
		if denied != nil {
			t.Fatalf("expected GRANTED, got DENIED: %+v", denied)
		}
		if granted == nil || granted.User != "GM" {
			t.Fatalf("expected GRANTED for GM, got %+v", granted)
		}
		if !srvAuth.GmMode {
			t.Errorf("expected GmMode=true for GM login")
		}
	})

	t.Run("unlisted user is cleanly DENIED when common password disabled", func(t *testing.T) {
		srvAuth := &auth.Authenticator{GmSecret: []byte("gm-secret")}
		granted, denied, srvErr := runLoginAttempt(t, srv, srvAuth, "bob", []byte("guess-pass"))
		if granted != nil {
			t.Fatalf("expected DENIED, got GRANTED: %+v", granted)
		}
		if denied == nil || denied.Reason != "login incorrect" {
			t.Fatalf("expected DENIED with reason %q, got %+v", "login incorrect", denied)
		}
		if srvErr == nil {
			t.Fatalf("expected access denied server error, got nil")
		}
	})

	t.Run("personal user cannot use GM password", func(t *testing.T) {
		srvAuth := &auth.Authenticator{GmSecret: []byte("gm-secret")}
		granted, denied, _ := runLoginAttempt(t, srv, srvAuth, "alice", []byte("gm-secret"))
		if granted != nil {
			t.Fatalf("expected DENIED when personal user supplies GM password, got GRANTED: %+v", granted)
		}
		if denied == nil || denied.Reason != "login incorrect" {
			t.Fatalf("expected DENIED with reason %q, got %+v", "login incorrect", denied)
		}
	})

	t.Run("personal-only server cleanly DENIES unlisted user instead of dropping connection", func(t *testing.T) {
		srvAuth := &auth.Authenticator{}
		granted, denied, srvErr := runLoginAttempt(t, srv, srvAuth, "bob", []byte("any-pass"))
		if granted != nil {
			t.Fatalf("expected DENIED, got GRANTED: %+v", granted)
		}
		if denied == nil || denied.Reason != "login incorrect" {
			t.Fatalf("expected DENIED with reason %q, got %+v", "login incorrect", denied)
		}
		if srvErr == nil {
			t.Fatalf("expected access denied server error, got nil")
		}
	})

	t.Run("personal-only server grants personal user", func(t *testing.T) {
		srvAuth := &auth.Authenticator{}
		granted, denied, srvErr := runLoginAttempt(t, srv, srvAuth, "alice", []byte("alice-secret"))
		if srvErr != nil {
			t.Fatalf("unexpected server error: %v", srvErr)
		}
		if denied != nil {
			t.Fatalf("expected GRANTED, got DENIED: %+v", denied)
		}
		if granted == nil || granted.User != "alice" {
			t.Fatalf("expected GRANTED for alice, got %+v", granted)
		}
	})

	t.Run("user with empty personal password is cleanly DENIED", func(t *testing.T) {
		srvAuth := &auth.Authenticator{Secret: []byte("common-pass"), GmSecret: []byte("gm-secret")}
		granted, denied, _ := runLoginAttempt(t, srv, srvAuth, "empty", []byte("common-pass"))
		if granted != nil {
			t.Fatalf("expected DENIED for user with empty personal password, got GRANTED: %+v", granted)
		}
		if denied == nil || denied.Reason != "login incorrect" {
			t.Fatalf("expected DENIED with reason %q, got %+v", "login incorrect", denied)
		}
	})
}
