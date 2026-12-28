package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateIntegrationToken(ctx context.Context, input CreateIntegrationTokenInput) (domain.IntegrationToken, error) {
	userID := strings.TrimSpace(input.UserID)
	kind := strings.TrimSpace(input.Kind)
	tokenHash := strings.TrimSpace(input.TokenHash)
	if userID == "" || kind == "" || tokenHash == "" {
		return domain.IntegrationToken{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	token := domain.IntegrationToken{ID: newID("int"), UserID: userID, Kind: kind, Label: strings.TrimSpace(input.Label), CreatedAt: now}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.IntegrationToken{}, err
	}
	defer rollback(tx)
	if _, err := tx.ExecContext(ctx, `
		update integration_tokens set revoked_at=$1
		where user_id=$2 and kind=$3 and revoked_at is null
	`, now, userID, kind); err != nil {
		return domain.IntegrationToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		insert into integration_tokens (id,user_id,kind,label,token_hash,created_at)
		values ($1,$2,$3,$4,$5,$6)
	`, token.ID, token.UserID, token.Kind, token.Label, tokenHash, token.CreatedAt); err != nil {
		return domain.IntegrationToken{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.IntegrationToken{}, err
	}
	return token, nil
}

func (s *PostgresStore) GetActiveIntegrationToken(ctx context.Context, userID string, kind string) (domain.IntegrationToken, error) {
	return scanIntegrationToken(s.db.QueryRowContext(ctx, `
		select id,user_id,kind,label,created_at,last_used_at,revoked_at
		from integration_tokens
		where user_id=$1 and kind=$2 and revoked_at is null
		order by created_at desc limit 1
	`, strings.TrimSpace(userID), strings.TrimSpace(kind)))
}

func (s *PostgresStore) GetUserByIntegrationTokenHash(ctx context.Context, tokenHash string, kind string, now time.Time) (domain.User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.User{}, err
	}
	defer rollback(tx)
	user, err := scanAuthUser(tx.QueryRowContext(ctx, `
		select u.id,u.email,u.display_name,u.role,u.created_at
		from integration_tokens t join users u on u.id=t.user_id
		where t.token_hash=$1 and t.kind=$2 and t.revoked_at is null and u.password_hash is not null
	`, strings.TrimSpace(tokenHash), strings.TrimSpace(kind)))
	if errors.Is(err, ErrUserNotFound) {
		return domain.User{}, ErrIntegrationTokenNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	if _, err := tx.ExecContext(ctx, `update integration_tokens set last_used_at=$1 where token_hash=$2`, now.UTC(), strings.TrimSpace(tokenHash)); err != nil {
		return domain.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *PostgresStore) RevokeIntegrationTokens(ctx context.Context, userID string, kind string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		update integration_tokens set revoked_at=$1
		where user_id=$2 and kind=$3 and revoked_at is null
	`, now.UTC(), strings.TrimSpace(userID), strings.TrimSpace(kind))
	return err
}

func scanIntegrationToken(scanner interface{ Scan(...any) error }) (domain.IntegrationToken, error) {
	var token domain.IntegrationToken
	err := scanner.Scan(&token.ID, &token.UserID, &token.Kind, &token.Label, &token.CreatedAt, &token.LastUsedAt, &token.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.IntegrationToken{}, ErrIntegrationTokenNotFound
	}
	return token, err
}
