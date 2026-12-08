package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPasswordHashUsesSaltAndPreservesPassword(t *testing.T) {
	hasher := NewPasswordHasher()
	password := "  пароль-с-пробелами  "
	first, err := hasher.Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hasher.Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || strings.Contains(first, password) {
		t.Fatal("password was exposed or salt was reused")
	}
	valid, err := hasher.Verify(context.Background(), first, password)
	if err != nil || !valid {
		t.Fatalf("correct password rejected: %v", err)
	}
	valid, err = hasher.Verify(context.Background(), first, strings.TrimSpace(password))
	if err != nil || valid {
		t.Fatal("password whitespace was silently removed")
	}
	valid, err = hasher.Verify(context.Background(), first, "another-password")
	if err != nil || valid {
		t.Fatal("wrong password accepted")
	}
}

func TestPasswordVerifierRejectsUnboundedParameters(t *testing.T) {
	hasher := NewPasswordHasher()
	for _, encoded := range []string{"", "$argon2id$v=19$m=4194304,t=99,p=99$a$b", passwordParameters + "bad$hash"} {
		if _, err := hasher.Verify(context.Background(), encoded, "not-a-real-password"); err == nil {
			t.Fatal("invalid hash was accepted")
		}
	}
}

func TestBusyHasherRespectsCancellation(t *testing.T) {
	hasher := NewPasswordHasher()
	for i := 0; i < cap(hasher.slots); i++ {
		hasher.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hasher.Hash(ctx, "not-a-real-password"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestPasswordLengthCountsCharacters(t *testing.T) {
	if !validPassword(strings.Repeat("я", 12)) || !validPassword(strings.Repeat("界", 128)) || validPassword(strings.Repeat("я", 129)) || validPassword("short") {
		t.Fatal("password length is not counted in characters")
	}
}

func TestSessionTokenCannotBeSerialized(t *testing.T) {
	body, err := json.Marshal(Session{Token: "private-session-token"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "private-session-token") || strings.Contains(string(body), "Token") {
		t.Fatal("session token leaked into JSON")
	}
}

func TestMalformedSessionIsRejectedWithoutDatabase(t *testing.T) {
	service := &Service{}
	if _, err := service.Authenticate(context.Background(), "not-a-session"); err == nil {
		t.Fatal("malformed session accepted")
	}
}
