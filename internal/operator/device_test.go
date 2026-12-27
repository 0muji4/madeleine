//go:build integration

package operator

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"
)

// The flags in the data that a device signs.
const (
	flagUserPresent    = 1 << 0
	flagUserVerified   = 1 << 2
	flagAttestedData   = 1 << 6
	flagsAfterVerified = flagUserPresent | flagUserVerified
)

// device is an operator's device with one passkey. It answers as the script of the pages does.
type device struct {
	key *ecdsa.PrivateKey
	id  []byte
	// userHandle is the ID of the operator, which the device stores with the passkey.
	userHandle []byte
	// origin is the origin of the page that uses the passkey.
	origin string
	// flags tell what the device checked before it signed.
	flags byte
}

func newDevice(t *testing.T) *device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	return &device{key: key, id: id, origin: testOrigin, flags: flagsAfterVerified}
}

// create returns the credential for the options that the server returned.
func (d *device) create(t *testing.T, options []byte) json.RawMessage {
	t.Helper()
	var o struct {
		Challenge string
		RP        struct{ ID string }
		User      struct{ ID string }
	}
	if err := json.Unmarshal(options, &o); err != nil {
		t.Fatal(err)
	}
	userHandle, err := base64.RawURLEncoding.DecodeString(o.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	d.userHandle = userHandle

	point, err := d.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	authData := d.authenticatorData(o.RP.ID, d.flags|flagAttestedData)
	authData = append(authData, make([]byte, 16)...) // AAGUID
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(d.id)))
	authData = append(authData, d.id...)
	// The public key in CBOR: {1: 2 (EC2), 3: -7 (ES256), -1: 1 (P-256), -2: x, -3: y}. point is 4, x and y.
	authData = append(authData, 0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21, 0x58, 0x20)
	authData = append(authData, point[1:33]...)
	authData = append(authData, 0x22, 0x58, 0x20)
	authData = append(authData, point[33:]...)

	// The attestation object in CBOR: {"fmt": "none", "attStmt": {}, "authData": authData}.
	var attestation bytes.Buffer
	attestation.WriteString("\xa3\x63fmt\x64none\x67attStmt\xa0\x68authData\x58")
	attestation.WriteByte(byte(len(authData)))
	attestation.Write(authData)
	return d.credential(t, map[string]string{
		"clientDataJSON":    encode(d.clientData(t, "webauthn.create", o.Challenge)),
		"attestationObject": encode(attestation.Bytes()),
	})
}

// sign returns the credential for the options that the server returned.
func (d *device) sign(t *testing.T, options []byte) json.RawMessage {
	t.Helper()
	var o struct{ Challenge, RPID string }
	if err := json.Unmarshal(options, &o); err != nil {
		t.Fatal(err)
	}
	authData := d.authenticatorData(o.RPID, d.flags)
	clientData := d.clientData(t, "webauthn.get", o.Challenge)
	clientDataHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(bytes.Clone(authData), clientDataHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, d.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return d.credential(t, map[string]string{
		"clientDataJSON":    encode(clientData),
		"authenticatorData": encode(authData),
		"signature":         encode(signature),
		"userHandle":        encode(d.userHandle),
	})
}

// authenticatorData returns the hash of rpID, flags and a signature counter of 0.
func (d *device) authenticatorData(rpID string, flags byte) []byte {
	sum := sha256.Sum256([]byte(rpID))
	return append(sum[:], flags, 0, 0, 0, 0)
}

func (d *device) clientData(t *testing.T, typ, challenge string) []byte {
	t.Helper()
	return mustMarshal(t, map[string]any{"type": typ, "challenge": challenge, "origin": d.origin, "crossOrigin": false})
}

func (d *device) credential(t *testing.T, response map[string]string) json.RawMessage {
	t.Helper()
	return mustMarshal(t, map[string]any{"id": encode(d.id), "rawId": encode(d.id), "type": "public-key", "response": response})
}

func encode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
