package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type JWTClaims struct {
	UserID         string `json:"user_id"`
	Nickname       string `json:"nickname"`
	Role           string `json:"role"`
	ImpersonatorID string `json:"impersonator_id,omitempty"`
	Ver            int    `json:"ver"` // users.token_version на момент выдачи; middleware сверяет с БД
	jwt.RegisteredClaims
}

type JWTManager struct {
	secret []byte
	expiry time.Duration
}

func NewJWTManager(secret string, expiry time.Duration) *JWTManager {
	if expiry == 0 {
		expiry = 24 * time.Hour
	}
	return &JWTManager{secret: []byte(secret), expiry: expiry}
}

func (m *JWTManager) GenerateToken(userID, nickname, role string, ver int) (string, error) {
	return m.GenerateTokenWithImpersonator(userID, nickname, role, ver, "")
}

func (m *JWTManager) GenerateTokenWithImpersonator(userID, nickname, role string, ver int, impersonatorID string) (string, error) {
	claims := JWTClaims{
		UserID:         userID,
		Nickname:       nickname,
		Role:           role,
		ImpersonatorID: impersonatorID,
		Ver:            ver,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.expiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

func (m *JWTManager) ValidateToken(tokenStr string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &JWTClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return m.secret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}
