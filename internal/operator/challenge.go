package operator

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"maps"
	"sync"
	"time"
)

// challengeLifetime is the time that an operator has to answer a challenge with a passkey.
const challengeLifetime = 5 * time.Minute

// A challenge is a random value, the time when it expires, and an HMAC of both.
const (
	challengeRandomSize = 16
	challengeDataSize   = challengeRandomSize + 8
)

// challenges issues the challenges that passkeys sign, and accepts each of them once.
// It remembers only the accepted challenges, so that third parties cannot fill the memory by requesting challenges.
type challenges struct {
	key []byte

	mu sync.Mutex
	// accepted has the time when each accepted challenge expires.
	accepted map[string]time.Time
}

func newChallenges() *challenges {
	key := make([]byte, sha256.Size)
	rand.Read(key)
	return &challenges{key: key, accepted: map[string]time.Time{}}
}

func (c *challenges) issue(now time.Time) []byte {
	challenge := make([]byte, challengeRandomSize, challengeDataSize+sha256.Size)
	rand.Read(challenge)
	challenge = binary.BigEndian.AppendUint64(challenge, uint64(now.Add(challengeLifetime).Unix()))
	return append(challenge, c.sign(challenge)...)
}

// accept reports whether c issued challenge, in the encoding of the client data, and it has neither expired nor been accepted before.
func (c *challenges) accept(challenge string, now time.Time) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(b) != challengeDataSize+sha256.Size {
		return false
	}
	data, mac := b[:challengeDataSize], b[challengeDataSize:]
	if !hmac.Equal(mac, c.sign(data)) {
		return false
	}
	expiresAt := time.Unix(int64(binary.BigEndian.Uint64(data[challengeRandomSize:])), 0)
	if !now.Before(expiresAt) {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.accepted, func(_ string, expiresAt time.Time) bool { return !now.Before(expiresAt) })
	if _, ok := c.accepted[string(b)]; ok {
		return false
	}
	c.accepted[string(b)] = expiresAt
	return true
}

func (c *challenges) sign(data []byte) []byte {
	h := hmac.New(sha256.New, c.key)
	h.Write(data)
	return h.Sum(nil)
}
