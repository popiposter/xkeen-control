package notifications

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// Subscription drafts use the fixed JWE Compact profile in RFC 7516 and 7518.
// The cap holds two native 2048-byte links plus the bounded operation metadata.
const (
	subscriptionDraftHeader       = `{"alg":"RSA-OAEP-256","enc":"A256GCM"}`
	subscriptionDraftKeyBits      = 2048
	subscriptionDraftMaxPlaintext = 4608
	subscriptionDraftMaxEnvelope  = 6656
	subscriptionDraftIVBytes      = 12
	subscriptionDraftTagBytes     = 16
)

var errSubscriptionDraft = errors.New("invalid encrypted subscription draft")

func openSubscriptionDraft(key *rsa.PrivateKey, envelope string) ([]byte, error) {
	if key == nil || key.N == nil || key.N.BitLen() != subscriptionDraftKeyBits ||
		len(envelope) > subscriptionDraftMaxEnvelope {
		return nil, errSubscriptionDraft
	}
	parts := strings.Split(envelope, ".")
	encoding := base64.RawURLEncoding.Strict()
	if len(parts) != 5 || parts[0] != encoding.EncodeToString([]byte(subscriptionDraftHeader)) {
		return nil, errSubscriptionDraft
	}
	lengths := []int{key.Size(), subscriptionDraftIVBytes, subscriptionDraftMaxPlaintext, subscriptionDraftTagBytes}
	fields := make([][]byte, len(lengths))
	for index, limit := range lengths {
		field := parts[index+1]
		if len(field) == 0 || len(field) > encoding.EncodedLen(limit) {
			return nil, errSubscriptionDraft
		}
		decoded, err := encoding.DecodeString(field)
		if err != nil || encoding.EncodeToString(decoded) != field || (index != 2 && len(decoded) != limit) {
			return nil, errSubscriptionDraft
		}
		fields[index] = decoded
	}
	secret, err := rsa.DecryptOAEP(sha256.New(), nil, key, fields[0], nil)
	if err != nil {
		return nil, errSubscriptionDraft
	}
	defer clear(secret)
	if len(secret) != 32 {
		return nil, errSubscriptionDraft
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, errSubscriptionDraft
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errSubscriptionDraft
	}
	plaintext, err := gcm.Open(nil, fields[1], append(fields[2], fields[3]...), []byte(parts[0]))
	if err != nil {
		return nil, errSubscriptionDraft
	}
	return plaintext, nil
}
