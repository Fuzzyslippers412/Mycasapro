package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

type pgQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func requireOwnedPropertyUsing(ctx context.Context, q pgQueryer, homeownerUserID, propertyID string) (domain.Property, error) {
	homeownerUserID = strings.TrimSpace(homeownerUserID)
	propertyID = strings.TrimSpace(propertyID)
	if homeownerUserID == "" || propertyID == "" {
		return domain.Property{}, ErrInvalidInput
	}
	row := q.QueryRowContext(ctx, `
		select id, homeowner_user_id, label, address_line_1, address_line_2, city, region, postal_code, country_code, created_at
		from properties
		where id = $1 and homeowner_user_id = $2
	`, propertyID, homeownerUserID)
	property, err := scanProperty(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Property{}, ErrPropertyNotFound
	}
	if err != nil {
		return domain.Property{}, err
	}
	return property, nil
}

func (s *PostgresStore) GetHomePassport(ctx context.Context, homeownerUserID, propertyID string) (domain.HomePassport, error) {
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	spaces, err := listHomeSpacesUsing(ctx, s.db, property.ID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	assets, err := listHomeAssetsUsing(ctx, s.db, property.ID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	documents, err := listHomeDocumentsUsing(ctx, s.db, property.ID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	team, err := listHomeTeamMembersUsing(ctx, s.db, property.ID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	return domain.HomePassport{
		Property:    property,
		Spaces:      spaces,
		Assets:      assets,
		Documents:   documents,
		TeamMembers: team,
	}, nil
}

func (s *PostgresStore) CreateHomeSpace(ctx context.Context, input CreateHomeSpaceInput) (domain.HomeSpace, error) {
	name, floorOrZone, notes, err := validateHomeSpaceFields(input.Name, input.FloorOrZone, input.Notes)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeSpace{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	space := domain.HomeSpace{
		ID:          newID("space"),
		PropertyID:  property.ID,
		Name:        name,
		FloorOrZone: floorOrZone,
		Notes:       notes,
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := tx.ExecContext(ctx, `
		insert into home_spaces (id, property_id, name, floor_or_zone, notes, created_at)
		values ($1, $2, $3, $4, $5, $6)
	`, space.ID, space.PropertyID, space.Name, space.FloorOrZone, space.Notes, space.CreatedAt); err != nil {
		return domain.HomeSpace{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeSpace{}, err
	}
	return space, nil
}

func (s *PostgresStore) ListHomeSpaces(ctx context.Context, homeownerUserID, propertyID string) ([]domain.HomeSpace, error) {
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return listHomeSpacesUsing(ctx, s.db, property.ID)
}

func listHomeSpacesUsing(ctx context.Context, q pgQueryer, propertyID string) ([]domain.HomeSpace, error) {
	rows, err := q.QueryContext(ctx, `
		select id, property_id, name, floor_or_zone, notes, created_at
		from home_spaces
		where property_id = $1
		order by created_at asc
	`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.HomeSpace, 0)
	for rows.Next() {
		var item domain.HomeSpace
		if err := rows.Scan(&item.ID, &item.PropertyID, &item.Name, &item.FloorOrZone, &item.Notes, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpdateHomeSpace(ctx context.Context, input UpdateHomeSpaceInput) (domain.HomeSpace, error) {
	spaceID := strings.TrimSpace(input.SpaceID)
	if spaceID == "" {
		return domain.HomeSpace{}, ErrInvalidInput
	}
	name, floorOrZone, notes, err := validateHomeSpaceFields(input.Name, input.FloorOrZone, input.Notes)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeSpace{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	var space domain.HomeSpace
	err = tx.QueryRowContext(ctx, `
		update home_spaces
		set name = $3, floor_or_zone = $4, notes = $5
		where id = $1 and property_id = $2
		returning id, property_id, name, floor_or_zone, notes, created_at
	`, spaceID, property.ID, name, floorOrZone, notes).Scan(
		&space.ID, &space.PropertyID, &space.Name, &space.FloorOrZone, &space.Notes, &space.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.HomeSpace{}, ErrHomeSpaceNotFound
	}
	if err != nil {
		return domain.HomeSpace{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeSpace{}, err
	}
	return space, nil
}

func (s *PostgresStore) DeleteHomeSpace(ctx context.Context, homeownerUserID, propertyID, spaceID string) error {
	spaceID = strings.TrimSpace(spaceID)
	if spaceID == "" {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `delete from home_spaces where id = $1 and property_id = $2`, spaceID, property.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrHomeSpaceNotFound
	}
	return tx.Commit()
}

func requireSpaceOnPropertyUsing(ctx context.Context, q pgQueryer, propertyID, spaceID string) error {
	if spaceID == "" {
		return nil
	}
	var exists bool
	if err := q.QueryRowContext(ctx, `select exists(select 1 from home_spaces where id = $1 and property_id = $2)`, spaceID, propertyID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrHomeSpaceNotFound
	}
	return nil
}

func (s *PostgresStore) CreateHomeAsset(ctx context.Context, input CreateHomeAssetInput) (domain.HomeAsset, error) {
	validated, err := validateHomeAssetFields(
		input.Name, input.Category, input.Manufacturer, input.ModelNumber,
		input.SerialNumber, input.InstalledOn, input.WarrantyExpiresOn, input.Notes,
	)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	spaceID := strings.TrimSpace(input.SpaceID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	if err := requireSpaceOnPropertyUsing(ctx, tx, property.ID, spaceID); err != nil {
		return domain.HomeAsset{}, err
	}

	asset := validated
	asset.ID = newID("asset")
	asset.PropertyID = property.ID
	asset.SpaceID = spaceID
	asset.CreatedAt = time.Now().UTC()

	if _, err := tx.ExecContext(ctx, `
		insert into home_assets (
			id, property_id, space_id, name, category, manufacturer, model_number, serial_number,
			installed_on, warranty_expires_on, notes, created_at
		) values (
			$1, $2, nullif($3, ''), $4, $5, $6, $7, $8,
			nullif($9, '')::date, nullif($10, '')::date, $11, $12
		)
	`, asset.ID, asset.PropertyID, asset.SpaceID, asset.Name, asset.Category, asset.Manufacturer,
		asset.ModelNumber, asset.SerialNumber, asset.InstalledOn, asset.WarrantyExpiresOn, asset.Notes, asset.CreatedAt); err != nil {
		return domain.HomeAsset{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeAsset{}, err
	}
	return asset, nil
}

func (s *PostgresStore) ListHomeAssets(ctx context.Context, homeownerUserID, propertyID string) ([]domain.HomeAsset, error) {
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return listHomeAssetsUsing(ctx, s.db, property.ID)
}

func listHomeAssetsUsing(ctx context.Context, q pgQueryer, propertyID string) ([]domain.HomeAsset, error) {
	rows, err := q.QueryContext(ctx, `
		select id, property_id, coalesce(space_id, ''), name, category, manufacturer, model_number, serial_number,
		       coalesce(to_char(installed_on, 'YYYY-MM-DD'), ''),
		       coalesce(to_char(warranty_expires_on, 'YYYY-MM-DD'), ''),
		       notes, created_at
		from home_assets
		where property_id = $1
		order by created_at desc
	`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.HomeAsset, 0)
	for rows.Next() {
		var item domain.HomeAsset
		if err := rows.Scan(
			&item.ID, &item.PropertyID, &item.SpaceID, &item.Name, &item.Category, &item.Manufacturer,
			&item.ModelNumber, &item.SerialNumber, &item.InstalledOn, &item.WarrantyExpiresOn, &item.Notes, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpdateHomeAsset(ctx context.Context, input UpdateHomeAssetInput) (domain.HomeAsset, error) {
	assetID := strings.TrimSpace(input.AssetID)
	if assetID == "" {
		return domain.HomeAsset{}, ErrInvalidInput
	}
	validated, err := validateHomeAssetFields(
		input.Name, input.Category, input.Manufacturer, input.ModelNumber,
		input.SerialNumber, input.InstalledOn, input.WarrantyExpiresOn, input.Notes,
	)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	spaceID := strings.TrimSpace(input.SpaceID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	if err := requireSpaceOnPropertyUsing(ctx, tx, property.ID, spaceID); err != nil {
		return domain.HomeAsset{}, err
	}

	var asset domain.HomeAsset
	err = tx.QueryRowContext(ctx, `
		update home_assets
		set space_id = nullif($3, ''),
		    name = $4,
		    category = $5,
		    manufacturer = $6,
		    model_number = $7,
		    serial_number = $8,
		    installed_on = nullif($9, '')::date,
		    warranty_expires_on = nullif($10, '')::date,
		    notes = $11
		where id = $1 and property_id = $2
		returning id, property_id, coalesce(space_id, ''), name, category, manufacturer, model_number, serial_number,
		          coalesce(to_char(installed_on, 'YYYY-MM-DD'), ''),
		          coalesce(to_char(warranty_expires_on, 'YYYY-MM-DD'), ''),
		          notes, created_at
	`, assetID, property.ID, spaceID, validated.Name, validated.Category, validated.Manufacturer,
		validated.ModelNumber, validated.SerialNumber, validated.InstalledOn, validated.WarrantyExpiresOn, validated.Notes,
	).Scan(
		&asset.ID, &asset.PropertyID, &asset.SpaceID, &asset.Name, &asset.Category, &asset.Manufacturer,
		&asset.ModelNumber, &asset.SerialNumber, &asset.InstalledOn, &asset.WarrantyExpiresOn, &asset.Notes, &asset.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.HomeAsset{}, ErrHomeAssetNotFound
	}
	if err != nil {
		return domain.HomeAsset{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeAsset{}, err
	}
	return asset, nil
}

func (s *PostgresStore) DeleteHomeAsset(ctx context.Context, homeownerUserID, propertyID, assetID string) error {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `delete from home_assets where id = $1 and property_id = $2`, assetID, property.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrHomeAssetNotFound
	}
	return tx.Commit()
}

func (s *PostgresStore) CreateHomeDocument(ctx context.Context, input CreateHomeDocumentInput) (domain.HomeDocument, error) {
	title := strings.TrimSpace(input.Title)
	docType, ok := validateHomeDocumentType(input.DocType)
	fileName := strings.TrimSpace(input.FileName)
	contentType := strings.TrimSpace(input.ContentType)
	storageKey := strings.TrimSpace(input.StorageKey)
	assetID := strings.TrimSpace(input.AssetID)
	if !ok || title == "" || len(title) > 180 || fileName == "" || contentType == "" || storageKey == "" || input.SizeBytes <= 0 {
		return domain.HomeDocument{}, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	if assetID != "" {
		var exists bool
		if err := tx.QueryRowContext(ctx, `select exists(select 1 from home_assets where id = $1 and property_id = $2)`, assetID, property.ID).Scan(&exists); err != nil {
			return domain.HomeDocument{}, err
		}
		if !exists {
			return domain.HomeDocument{}, ErrHomeAssetNotFound
		}
	}

	doc := domain.HomeDocument{
		ID:          newID("hdoc"),
		PropertyID:  property.ID,
		AssetID:     assetID,
		Title:       title,
		DocType:     docType,
		FileName:    fileName,
		ContentType: contentType,
		SizeBytes:   input.SizeBytes,
		StorageKey:  storageKey,
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := tx.ExecContext(ctx, `
		insert into home_documents (
			id, property_id, asset_id, title, doc_type, file_name, content_type, size_bytes, storage_key, created_at
		) values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10)
	`, doc.ID, doc.PropertyID, doc.AssetID, doc.Title, doc.DocType, doc.FileName, doc.ContentType, doc.SizeBytes, doc.StorageKey, doc.CreatedAt); err != nil {
		return domain.HomeDocument{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeDocument{}, err
	}
	return doc, nil
}

func (s *PostgresStore) ListHomeDocuments(ctx context.Context, homeownerUserID, propertyID string) ([]domain.HomeDocument, error) {
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return listHomeDocumentsUsing(ctx, s.db, property.ID)
}

func listHomeDocumentsUsing(ctx context.Context, q pgQueryer, propertyID string) ([]domain.HomeDocument, error) {
	rows, err := q.QueryContext(ctx, `
		select id, property_id, coalesce(asset_id, ''), title, doc_type, file_name, content_type, size_bytes, storage_key, created_at
		from home_documents
		where property_id = $1
		order by created_at desc
	`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.HomeDocument, 0)
	for rows.Next() {
		var item domain.HomeDocument
		if err := rows.Scan(
			&item.ID, &item.PropertyID, &item.AssetID, &item.Title, &item.DocType,
			&item.FileName, &item.ContentType, &item.SizeBytes, &item.StorageKey, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetHomeDocument(ctx context.Context, homeownerUserID, propertyID, documentID string) (domain.HomeDocument, error) {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.HomeDocument{}, ErrInvalidInput
	}
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	var doc domain.HomeDocument
	err = s.db.QueryRowContext(ctx, `
		select id, property_id, coalesce(asset_id, ''), title, doc_type, file_name, content_type, size_bytes, storage_key, created_at
		from home_documents
		where id = $1 and property_id = $2
	`, documentID, property.ID).Scan(
		&doc.ID, &doc.PropertyID, &doc.AssetID, &doc.Title, &doc.DocType,
		&doc.FileName, &doc.ContentType, &doc.SizeBytes, &doc.StorageKey, &doc.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.HomeDocument{}, ErrHomeDocumentNotFound
	}
	if err != nil {
		return domain.HomeDocument{}, err
	}
	return doc, nil
}

func (s *PostgresStore) DeleteHomeDocument(ctx context.Context, homeownerUserID, propertyID, documentID string) (domain.HomeDocument, error) {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.HomeDocument{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, homeownerUserID, propertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	var doc domain.HomeDocument
	err = tx.QueryRowContext(ctx, `
		delete from home_documents
		where id = $1 and property_id = $2
		returning id, property_id, coalesce(asset_id, ''), title, doc_type, file_name, content_type, size_bytes, storage_key, created_at
	`, documentID, property.ID).Scan(
		&doc.ID, &doc.PropertyID, &doc.AssetID, &doc.Title, &doc.DocType,
		&doc.FileName, &doc.ContentType, &doc.SizeBytes, &doc.StorageKey, &doc.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.HomeDocument{}, ErrHomeDocumentNotFound
	}
	if err != nil {
		return domain.HomeDocument{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeDocument{}, err
	}
	return doc, nil
}

func (s *PostgresStore) CreateHomeTeamMember(ctx context.Context, input CreateHomeTeamMemberInput) (domain.HomeTeamMember, error) {
	displayName, trade, phone, email, notes, err := validateHomeTeamFields(
		input.DisplayName, input.Trade, input.Phone, input.Email, input.Notes,
	)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	contractorOrgID := strings.TrimSpace(input.ContractorOrgID)
	lastProjectID := strings.TrimSpace(input.LastProjectID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}

	if lastProjectID != "" {
		var projectPropertyID string
		var projectOrgID sql.NullString
		err := tx.QueryRowContext(ctx, `
			select property_id, contractor_org_id from projects where id = $1
		`, lastProjectID).Scan(&projectPropertyID, &projectOrgID)
		if errors.Is(err, sql.ErrNoRows) || projectPropertyID != property.ID {
			return domain.HomeTeamMember{}, ErrProjectNotFound
		}
		if err != nil {
			return domain.HomeTeamMember{}, err
		}
		if contractorOrgID == "" && projectOrgID.Valid {
			contractorOrgID = projectOrgID.String
		} else if projectOrgID.Valid && projectOrgID.String != "" && contractorOrgID != projectOrgID.String {
			return domain.HomeTeamMember{}, ErrInvalidInput
		}
	}

	if contractorOrgID != "" {
		var orgExists bool
		if err := tx.QueryRowContext(ctx, `select exists(select 1 from organizations where id = $1)`, contractorOrgID).Scan(&orgExists); err != nil {
			return domain.HomeTeamMember{}, err
		}
		if !orgExists {
			return domain.HomeTeamMember{}, ErrOrganizationNotFound
		}

		var existing domain.HomeTeamMember
		err := tx.QueryRowContext(ctx, `
			select id, property_id, coalesce(contractor_org_id, ''), display_name, trade, phone, email, notes, coalesce(last_project_id, ''), created_at
			from home_team_members
			where property_id = $1 and contractor_org_id = $2
			limit 1
		`, property.ID, contractorOrgID).Scan(
			&existing.ID, &existing.PropertyID, &existing.ContractorOrgID, &existing.DisplayName,
			&existing.Trade, &existing.Phone, &existing.Email, &existing.Notes, &existing.LastProjectID, &existing.CreatedAt,
		)
		if err == nil {
			newTrade := existing.Trade
			if trade != "" {
				newTrade = trade
			}
			newPhone := existing.Phone
			if phone != "" {
				newPhone = phone
			}
			newEmail := existing.Email
			if email != "" {
				newEmail = email
			}
			newNotes := existing.Notes
			if notes != "" {
				newNotes = notes
			}
			newLastProject := existing.LastProjectID
			if lastProjectID != "" {
				newLastProject = lastProjectID
			}
			if _, err := tx.ExecContext(ctx, `
				update home_team_members
				set display_name = $2, trade = $3, phone = $4, email = $5, notes = $6, last_project_id = nullif($7, '')
				where id = $1
			`, existing.ID, displayName, newTrade, newPhone, newEmail, newNotes, newLastProject); err != nil {
				return domain.HomeTeamMember{}, err
			}
			if err := tx.Commit(); err != nil {
				return domain.HomeTeamMember{}, err
			}
			existing.DisplayName = displayName
			existing.Trade = newTrade
			existing.Phone = newPhone
			existing.Email = newEmail
			existing.Notes = newNotes
			existing.LastProjectID = newLastProject
			return existing, nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return domain.HomeTeamMember{}, err
		}
	}

	member := domain.HomeTeamMember{
		ID:              newID("hteam"),
		PropertyID:      property.ID,
		ContractorOrgID: contractorOrgID,
		DisplayName:     displayName,
		Trade:           trade,
		Phone:           phone,
		Email:           email,
		Notes:           notes,
		LastProjectID:   lastProjectID,
		CreatedAt:       time.Now().UTC(),
	}
	if _, err := tx.ExecContext(ctx, `
		insert into home_team_members (
			id, property_id, contractor_org_id, display_name, trade, phone, email, notes, last_project_id, created_at
		) values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, nullif($9, ''), $10)
	`, member.ID, member.PropertyID, member.ContractorOrgID, member.DisplayName, member.Trade, member.Phone, member.Email, member.Notes, member.LastProjectID, member.CreatedAt); err != nil {
		return domain.HomeTeamMember{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeTeamMember{}, err
	}
	return member, nil
}

func (s *PostgresStore) ListHomeTeamMembers(ctx context.Context, homeownerUserID, propertyID string) ([]domain.HomeTeamMember, error) {
	property, err := requireOwnedPropertyUsing(ctx, s.db, homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return listHomeTeamMembersUsing(ctx, s.db, property.ID)
}

func listHomeTeamMembersUsing(ctx context.Context, q pgQueryer, propertyID string) ([]domain.HomeTeamMember, error) {
	rows, err := q.QueryContext(ctx, `
		select id, property_id, coalesce(contractor_org_id, ''), display_name, trade, phone, email, notes, coalesce(last_project_id, ''), created_at
		from home_team_members
		where property_id = $1
		order by created_at desc
	`, propertyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.HomeTeamMember, 0)
	for rows.Next() {
		var item domain.HomeTeamMember
		if err := rows.Scan(
			&item.ID, &item.PropertyID, &item.ContractorOrgID, &item.DisplayName,
			&item.Trade, &item.Phone, &item.Email, &item.Notes, &item.LastProjectID, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpdateHomeTeamMember(ctx context.Context, input UpdateHomeTeamMemberInput) (domain.HomeTeamMember, error) {
	memberID := strings.TrimSpace(input.MemberID)
	if memberID == "" {
		return domain.HomeTeamMember{}, ErrInvalidInput
	}
	displayName, trade, phone, email, notes, err := validateHomeTeamFields(
		input.DisplayName, input.Trade, input.Phone, input.Email, input.Notes,
	)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	var member domain.HomeTeamMember
	err = tx.QueryRowContext(ctx, `
		update home_team_members
		set display_name = $3, trade = $4, phone = $5, email = $6, notes = $7
		where id = $1 and property_id = $2
		returning id, property_id, coalesce(contractor_org_id, ''), display_name, trade, phone, email, notes, coalesce(last_project_id, ''), created_at
	`, memberID, property.ID, displayName, trade, phone, email, notes).Scan(
		&member.ID, &member.PropertyID, &member.ContractorOrgID, &member.DisplayName,
		&member.Trade, &member.Phone, &member.Email, &member.Notes, &member.LastProjectID, &member.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.HomeTeamMember{}, ErrHomeTeamMemberNotFound
	}
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.HomeTeamMember{}, err
	}
	return member, nil
}

func (s *PostgresStore) DeleteHomeTeamMember(ctx context.Context, homeownerUserID, propertyID, memberID string) error {
	memberID = strings.TrimSpace(memberID)
	if memberID == "" {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	property, err := requireOwnedPropertyUsing(ctx, tx, homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `delete from home_team_members where id = $1 and property_id = $2`, memberID, property.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrHomeTeamMemberNotFound
	}
	return tx.Commit()
}
