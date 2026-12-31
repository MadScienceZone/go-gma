package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempPasswordFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.pass")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write temp password file: %v", err)
	}
	return path
}

func TestRefreshAuthenticator_StandardPasswordFile(t *testing.T) {
	path := writeTempPasswordFile(t, "common-pass\ngm-pass\nalice:alice-pass\nbob:bob:pass\n")
	app := &Application{PasswordFile: path}

	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("refreshAuthenticator failed: %v", err)
	}

	cauth, err := app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator failed: %v", err)
	}
	if string(cauth.Secret) != "common-pass" {
		t.Errorf("expected group password %q, got %q", "common-pass", string(cauth.Secret))
	}
	if string(cauth.GmSecret) != "gm-pass" {
		t.Errorf("expected GM password %q, got %q", "gm-pass", string(cauth.GmSecret))
	}
	if got := string(app.GetPersonalCredentials("alice")); got != "alice-pass" {
		t.Errorf("expected alice personal password %q, got %q", "alice-pass", got)
	}
	if got := string(app.GetPersonalCredentials("bob")); got != "bob:pass" {
		t.Errorf("expected bob personal password %q, got %q", "bob:pass", got)
	}
	if got := app.GetPersonalCredentials("charlie"); got != nil {
		t.Errorf("expected nil personal password for charlie, got %q", string(got))
	}
}

func TestRefreshAuthenticator_DisabledCommonPlayerPassword(t *testing.T) {
	path := writeTempPasswordFile(t, "\ngm-pass\nalice:alice-pass\n")
	var logBuf bytes.Buffer
	app := &Application{
		PasswordFile: path,
		Logger:       log.New(&logBuf, "", 0),
	}

	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("refreshAuthenticator failed: %v", err)
	}

	cauth, err := app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator failed: %v", err)
	}
	if len(cauth.Secret) != 0 {
		t.Errorf("expected empty group password, got %q", string(cauth.Secret))
	}
	if string(cauth.GmSecret) != "gm-pass" {
		t.Errorf("expected GM password %q, got %q", "gm-pass", string(cauth.GmSecret))
	}
	if got := string(app.GetPersonalCredentials("alice")); got != "alice-pass" {
		t.Errorf("expected alice personal password %q, got %q", "alice-pass", got)
	}
	if strings.Contains(logBuf.String(), "WARNING:") {
		t.Errorf("unexpected warning for valid disabled-common-password file: %s", logBuf.String())
	}

	// Verify personal-user authenticator still works when requested directly
	aliceAuth, err := app.newClientAuthenticator("alice")
	if err != nil {
		t.Fatalf("newClientAuthenticator(alice) failed: %v", err)
	}
	if string(aliceAuth.Secret) != "alice-pass" {
		t.Errorf("expected alice secret %q, got %q", "alice-pass", string(aliceAuth.Secret))
	}
	if len(aliceAuth.GmSecret) != 0 {
		t.Errorf("expected GM secret cleared for personal user, got %q", string(aliceAuth.GmSecret))
	}
}

func TestRefreshAuthenticator_OnlyPersonalPasswords(t *testing.T) {
	path := writeTempPasswordFile(t, "\n\nalice:alice-pass\n")
	var logBuf bytes.Buffer
	app := &Application{
		PasswordFile: path,
		Logger:       log.New(&logBuf, "", 0),
	}

	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("refreshAuthenticator failed: %v", err)
	}

	cauth, err := app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator failed: %v", err)
	}
	if len(cauth.Secret) != 0 {
		t.Errorf("expected empty group password, got %q", string(cauth.Secret))
	}
	if len(cauth.GmSecret) != 0 {
		t.Errorf("expected empty GM password, got %q", string(cauth.GmSecret))
	}
	if got := string(app.GetPersonalCredentials("alice")); got != "alice-pass" {
		t.Errorf("expected alice personal password %q, got %q", "alice-pass", got)
	}
	if strings.Contains(logBuf.String(), "WARNING:") {
		t.Errorf("unexpected warning when personal passwords are configured: %s", logBuf.String())
	}
}

func TestRefreshAuthenticator_EmptyPasswordFileWarns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "completely empty file", content: ""},
		{name: "blank line 1 and 2 only", content: "\n\n"},
		{name: "only empty personal password", content: "\n\nalice:\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTempPasswordFile(t, tc.content)
			var logBuf bytes.Buffer
			app := &Application{
				PasswordFile: path,
				Logger:       log.New(&logBuf, "", 0),
			}

			if err := app.refreshAuthenticator(); err != nil {
				t.Fatalf("refreshAuthenticator failed: %v", err)
			}
			if !strings.Contains(logBuf.String(), "WARNING:") {
				t.Errorf("expected WARNING log for passwordless file, got %q", logBuf.String())
			}
		})
	}
}

func TestRefreshAuthenticator_ReloadDisablesCommonPassword(t *testing.T) {
	path := writeTempPasswordFile(t, "initial-common\ngm-pass\nalice:alice-pass\n")
	app := &Application{PasswordFile: path}

	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("initial refreshAuthenticator failed: %v", err)
	}
	cauth, err := app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator failed: %v", err)
	}
	if string(cauth.Secret) != "initial-common" {
		t.Fatalf("expected initial common password, got %q", string(cauth.Secret))
	}

	// Update file to disable common player password and reload
	if err := os.WriteFile(path, []byte("\ngm-pass\nalice:alice-pass\n"), 0600); err != nil {
		t.Fatalf("failed to update password file: %v", err)
	}
	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("reload refreshAuthenticator failed: %v", err)
	}
	cauth, err = app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator after reload failed: %v", err)
	}
	if len(cauth.Secret) != 0 {
		t.Errorf("expected group password cleared after reload, got %q", string(cauth.Secret))
	}
	if string(cauth.GmSecret) != "gm-pass" {
		t.Errorf("expected GM password preserved after reload, got %q", string(cauth.GmSecret))
	}
}

func TestRefreshAuthenticator_LargeFileDoesNotCorruptPasswords(t *testing.T) {
	// Write > 8KB of personal passwords to force bufio.Scanner buffer refill/reuse
	var sb strings.Builder
	sb.WriteString("common-secret-value\n")
	sb.WriteString("gm-secret-value\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&sb, "player_%04d:personal_password_value_%04d\n", i, i)
	}
	path := writeTempPasswordFile(t, sb.String())
	app := &Application{PasswordFile: path}

	if err := app.refreshAuthenticator(); err != nil {
		t.Fatalf("refreshAuthenticator failed: %v", err)
	}
	cauth, err := app.newClientAuthenticator("")
	if err != nil {
		t.Fatalf("newClientAuthenticator failed: %v", err)
	}
	if string(cauth.Secret) != "common-secret-value" {
		t.Errorf("group password corrupted across large file scan: got %q", string(cauth.Secret))
	}
	if string(cauth.GmSecret) != "gm-secret-value" {
		t.Errorf("GM password corrupted across large file scan: got %q", string(cauth.GmSecret))
	}
}
