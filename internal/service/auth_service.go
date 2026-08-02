package service

import (
	"errors"

	"github.com/Rstacx/image-delivery-api/internal/auth"
	"github.com/Rstacx/image-delivery-api/internal/config"
)

type AuthService struct {
	cfg config.Config
}

func NewAuthService(cfg config.Config) *AuthService {
	return &AuthService{cfg: cfg}
}

func (s *AuthService) CreateToken(apiKey, userID string) (string, error) {
	if apiKey != s.cfg.BootstrapAPIKey {
		return "", errors.New("invalid api key")
	}
	return auth.GenerateToken(s.cfg.JWTSecret, userID)
}

func (s *AuthService) Parse(token string) (auth.Claims, error) {
	return auth.ParseToken(s.cfg.JWTSecret, token)
}
