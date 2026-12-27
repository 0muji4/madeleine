package operator

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestChallengesAcceptEachChallengeOnce(t *testing.T) {
	c := newChallenges()
	now := time.Now()
	challenge := base64.RawURLEncoding.EncodeToString(c.issue(now))

	if !c.accept(challenge, now) {
		t.Error("accept() = false for an issued challenge, want true")
	}
	if c.accept(challenge, now) {
		t.Error("accept() = true for the second use of a challenge, want false")
	}
}

func TestChallengesRejectExpiredChallenges(t *testing.T) {
	c := newChallenges()
	now := time.Now()
	challenge := base64.RawURLEncoding.EncodeToString(c.issue(now))

	if c.accept(challenge, now.Add(challengeLifetime)) {
		t.Errorf("accept() = true %v after the challenge was issued, want false", challengeLifetime)
	}
}

func TestChallengesRejectChallengesThatTheyDidNotIssue(t *testing.T) {
	c := newChallenges()
	now := time.Now()
	extended := c.issue(now)
	extended[challengeDataSize-1]++
	tests := []struct {
		name      string
		challenge string
	}{
		{name: "empty", challenge: ""},
		{name: "another_key", challenge: base64.RawURLEncoding.EncodeToString(newChallenges().issue(now))},
		{name: "changed_expiry", challenge: base64.RawURLEncoding.EncodeToString(extended)},
		{name: "not_base64url", challenge: "+"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if c.accept(tt.challenge, now) {
				t.Errorf("accept(%q) = true, want false", tt.challenge)
			}
		})
	}
}

func TestChallengesForgetExpiredChallenges(t *testing.T) {
	c := newChallenges()
	now := time.Now()
	c.accept(base64.RawURLEncoding.EncodeToString(c.issue(now)), now)
	later := now.Add(challengeLifetime)

	c.accept(base64.RawURLEncoding.EncodeToString(c.issue(later)), later)

	if len(c.accepted) != 1 {
		t.Errorf("after an accepted challenge expired, %d challenges are remembered, want 1", len(c.accepted))
	}
}
