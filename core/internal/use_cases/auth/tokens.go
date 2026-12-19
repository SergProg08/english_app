package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func (service *Service) codeHash(codeID, code string) []byte {
	mac := hmac.New(sha256.New, service.secret)
	_, _ = mac.Write([]byte(codeID))
	_, _ = mac.Write([]byte{':'})
	_, _ = mac.Write([]byte(code))

	return mac.Sum(nil)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

func newSessionToken() (string, []byte, error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}

	token := base64.RawURLEncoding.EncodeToString(raw)

	return token, hashToken(token), nil
}

func randomLoginCode() (string, error) {
	maxValue := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(user.LoginCodeLength)), nil)

	value, err := rand.Int(rand.Reader, maxValue)
	if err != nil {
		return "", fmt.Errorf("generate login code: %w", err)
	}

	return fmt.Sprintf("%0*d", user.LoginCodeLength, value.Int64()), nil
}

func newUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}

	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:],
	), nil
}
