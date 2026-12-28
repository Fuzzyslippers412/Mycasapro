package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateIntegrationToken(_ context.Context, input CreateIntegrationTokenInput) (domain.IntegrationToken, error) {
	userID := strings.TrimSpace(input.UserID)
	kind := strings.TrimSpace(input.Kind)
	tokenHash := strings.TrimSpace(input.TokenHash)
	if userID == "" || kind == "" || tokenHash == "" {
		return domain.IntegrationToken{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, credentials := range s.users {
		if credentials.User.ID == userID {
			found = true
			break
		}
	}
	if !found {
		return domain.IntegrationToken{}, ErrUserNotFound
	}
	now := time.Now().UTC()
	for index := range s.integrationTokens {
		entry := &s.integrationTokens[index]
		if entry.Token.UserID == userID && entry.Token.Kind == kind && entry.Token.RevokedAt == nil {
			entry.Token.RevokedAt = &now
		}
	}
	token := domain.IntegrationToken{
		ID: newID("int"), UserID: userID, Kind: kind,
		Label: strings.TrimSpace(input.Label), CreatedAt: now,
	}
	s.integrationTokens = append(s.integrationTokens, memoryIntegrationToken{Token: token, TokenHash: tokenHash})
	return token, nil
}

func (s *MemoryStore) GetActiveIntegrationToken(_ context.Context, userID string, kind string) (domain.IntegrationToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for index := len(s.integrationTokens) - 1; index >= 0; index-- {
		entry := s.integrationTokens[index]
		if entry.Token.UserID == strings.TrimSpace(userID) && entry.Token.Kind == strings.TrimSpace(kind) && entry.Token.RevokedAt == nil {
			return entry.Token, nil
		}
	}
	return domain.IntegrationToken{}, ErrIntegrationTokenNotFound
}

func (s *MemoryStore) GetUserByIntegrationTokenHash(_ context.Context, tokenHash string, kind string, now time.Time) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.integrationTokens {
		entry := &s.integrationTokens[index]
		if entry.TokenHash != strings.TrimSpace(tokenHash) || entry.Token.Kind != strings.TrimSpace(kind) || entry.Token.RevokedAt != nil {
			continue
		}
		usedAt := now.UTC()
		entry.Token.LastUsedAt = &usedAt
		for _, credentials := range s.users {
			if credentials.User.ID == entry.Token.UserID {
				return credentials.User, nil
			}
		}
	}
	return domain.User{}, ErrIntegrationTokenNotFound
}

func (s *MemoryStore) RevokeIntegrationTokens(_ context.Context, userID string, kind string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	revokedAt := now.UTC()
	for index := range s.integrationTokens {
		entry := &s.integrationTokens[index]
		if entry.Token.UserID == strings.TrimSpace(userID) && entry.Token.Kind == strings.TrimSpace(kind) && entry.Token.RevokedAt == nil {
			entry.Token.RevokedAt = &revokedAt
		}
	}
	return nil
}
