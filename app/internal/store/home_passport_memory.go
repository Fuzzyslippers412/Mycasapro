package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) requireOwnedPropertyLocked(homeownerUserID, propertyID string) (domain.Property, error) {
	homeownerUserID = strings.TrimSpace(homeownerUserID)
	propertyID = strings.TrimSpace(propertyID)
	if homeownerUserID == "" || propertyID == "" {
		return domain.Property{}, ErrInvalidInput
	}
	property, ok := s.propertyByIDLocked(propertyID)
	if !ok || property.HomeownerUserID != homeownerUserID {
		return domain.Property{}, ErrPropertyNotFound
	}
	return property, nil
}

func (s *MemoryStore) GetHomePassport(_ context.Context, homeownerUserID, propertyID string) (domain.HomePassport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return domain.HomePassport{}, err
	}
	return domain.HomePassport{
		Property:    property,
		Spaces:      s.listHomeSpacesLocked(property.ID),
		Assets:      s.listHomeAssetsLocked(property.ID),
		Documents:   s.listHomeDocumentsLocked(property.ID),
		TeamMembers: s.listHomeTeamMembersLocked(property.ID),
	}, nil
}

func (s *MemoryStore) CreateHomeSpace(_ context.Context, input CreateHomeSpaceInput) (domain.HomeSpace, error) {
	name, floorOrZone, notes, err := validateHomeSpaceFields(input.Name, input.FloorOrZone, input.Notes)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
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
	s.homeSpaces = append(s.homeSpaces, space)
	return space, nil
}

func (s *MemoryStore) ListHomeSpaces(_ context.Context, homeownerUserID, propertyID string) ([]domain.HomeSpace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return s.listHomeSpacesLocked(property.ID), nil
}

func (s *MemoryStore) listHomeSpacesLocked(propertyID string) []domain.HomeSpace {
	out := make([]domain.HomeSpace, 0)
	for _, item := range s.homeSpaces {
		if item.PropertyID == propertyID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b domain.HomeSpace) int {
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	return out
}

func (s *MemoryStore) UpdateHomeSpace(_ context.Context, input UpdateHomeSpaceInput) (domain.HomeSpace, error) {
	spaceID := strings.TrimSpace(input.SpaceID)
	if spaceID == "" {
		return domain.HomeSpace{}, ErrInvalidInput
	}
	name, floorOrZone, notes, err := validateHomeSpaceFields(input.Name, input.FloorOrZone, input.Notes)
	if err != nil {
		return domain.HomeSpace{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeSpace{}, err
	}
	for index := range s.homeSpaces {
		if s.homeSpaces[index].ID == spaceID && s.homeSpaces[index].PropertyID == property.ID {
			s.homeSpaces[index].Name = name
			s.homeSpaces[index].FloorOrZone = floorOrZone
			s.homeSpaces[index].Notes = notes
			return s.homeSpaces[index], nil
		}
	}
	return domain.HomeSpace{}, ErrHomeSpaceNotFound
}

func (s *MemoryStore) DeleteHomeSpace(_ context.Context, homeownerUserID, propertyID, spaceID string) error {
	spaceID = strings.TrimSpace(spaceID)
	if spaceID == "" {
		return ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	target := -1
	for index := range s.homeSpaces {
		if s.homeSpaces[index].ID == spaceID && s.homeSpaces[index].PropertyID == property.ID {
			target = index
			break
		}
	}
	if target < 0 {
		return ErrHomeSpaceNotFound
	}
	s.homeSpaces = slices.Delete(s.homeSpaces, target, target+1)
	for index := range s.homeAssets {
		if s.homeAssets[index].PropertyID == property.ID && s.homeAssets[index].SpaceID == spaceID {
			s.homeAssets[index].SpaceID = ""
		}
	}
	return nil
}

func (s *MemoryStore) spaceExistsOnPropertyLocked(propertyID, spaceID string) bool {
	for _, space := range s.homeSpaces {
		if space.ID == spaceID && space.PropertyID == propertyID {
			return true
		}
	}
	return false
}

func (s *MemoryStore) CreateHomeAsset(_ context.Context, input CreateHomeAssetInput) (domain.HomeAsset, error) {
	validated, err := validateHomeAssetFields(
		input.Name, input.Category, input.Manufacturer, input.ModelNumber,
		input.SerialNumber, input.InstalledOn, input.WarrantyExpiresOn, input.Notes,
	)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	spaceID := strings.TrimSpace(input.SpaceID)

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	if spaceID != "" && !s.spaceExistsOnPropertyLocked(property.ID, spaceID) {
		return domain.HomeAsset{}, ErrHomeSpaceNotFound
	}

	asset := validated
	asset.ID = newID("asset")
	asset.PropertyID = property.ID
	asset.SpaceID = spaceID
	asset.CreatedAt = time.Now().UTC()
	s.homeAssets = append(s.homeAssets, asset)
	return asset, nil
}

func (s *MemoryStore) ListHomeAssets(_ context.Context, homeownerUserID, propertyID string) ([]domain.HomeAsset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return s.listHomeAssetsLocked(property.ID), nil
}

func (s *MemoryStore) listHomeAssetsLocked(propertyID string) []domain.HomeAsset {
	out := make([]domain.HomeAsset, 0)
	for _, item := range s.homeAssets {
		if item.PropertyID == propertyID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b domain.HomeAsset) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out
}

func (s *MemoryStore) UpdateHomeAsset(_ context.Context, input UpdateHomeAssetInput) (domain.HomeAsset, error) {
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

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	if spaceID != "" && !s.spaceExistsOnPropertyLocked(property.ID, spaceID) {
		return domain.HomeAsset{}, ErrHomeSpaceNotFound
	}
	for index := range s.homeAssets {
		if s.homeAssets[index].ID == assetID && s.homeAssets[index].PropertyID == property.ID {
			s.homeAssets[index].SpaceID = spaceID
			s.homeAssets[index].Name = validated.Name
			s.homeAssets[index].Category = validated.Category
			s.homeAssets[index].Manufacturer = validated.Manufacturer
			s.homeAssets[index].ModelNumber = validated.ModelNumber
			s.homeAssets[index].SerialNumber = validated.SerialNumber
			s.homeAssets[index].InstalledOn = validated.InstalledOn
			s.homeAssets[index].WarrantyExpiresOn = validated.WarrantyExpiresOn
			s.homeAssets[index].Notes = validated.Notes
			return s.homeAssets[index], nil
		}
	}
	return domain.HomeAsset{}, ErrHomeAssetNotFound
}

func (s *MemoryStore) DeleteHomeAsset(_ context.Context, homeownerUserID, propertyID, assetID string) error {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	target := -1
	for index := range s.homeAssets {
		if s.homeAssets[index].ID == assetID && s.homeAssets[index].PropertyID == property.ID {
			target = index
			break
		}
	}
	if target < 0 {
		return ErrHomeAssetNotFound
	}
	s.homeAssets = slices.Delete(s.homeAssets, target, target+1)
	for index := range s.homeDocuments {
		if s.homeDocuments[index].PropertyID == property.ID && s.homeDocuments[index].AssetID == assetID {
			s.homeDocuments[index].AssetID = ""
		}
	}
	return nil
}

func (s *MemoryStore) assetExistsOnPropertyLocked(propertyID, assetID string) bool {
	for _, asset := range s.homeAssets {
		if asset.ID == assetID && asset.PropertyID == propertyID {
			return true
		}
	}
	return false
}

func (s *MemoryStore) CreateHomeDocument(_ context.Context, input CreateHomeDocumentInput) (domain.HomeDocument, error) {
	title := strings.TrimSpace(input.Title)
	docType, ok := validateHomeDocumentType(input.DocType)
	fileName := strings.TrimSpace(input.FileName)
	contentType := strings.TrimSpace(input.ContentType)
	storageKey := strings.TrimSpace(input.StorageKey)
	assetID := strings.TrimSpace(input.AssetID)
	if !ok || title == "" || len(title) > 180 || fileName == "" || contentType == "" || storageKey == "" || input.SizeBytes <= 0 {
		return domain.HomeDocument{}, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	if assetID != "" && !s.assetExistsOnPropertyLocked(property.ID, assetID) {
		return domain.HomeDocument{}, ErrHomeAssetNotFound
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
	s.homeDocuments = append(s.homeDocuments, doc)
	return doc, nil
}

func (s *MemoryStore) ListHomeDocuments(_ context.Context, homeownerUserID, propertyID string) ([]domain.HomeDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return s.listHomeDocumentsLocked(property.ID), nil
}

func (s *MemoryStore) listHomeDocumentsLocked(propertyID string) []domain.HomeDocument {
	out := make([]domain.HomeDocument, 0)
	for _, item := range s.homeDocuments {
		if item.PropertyID == propertyID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b domain.HomeDocument) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out
}

func (s *MemoryStore) GetHomeDocument(_ context.Context, homeownerUserID, propertyID, documentID string) (domain.HomeDocument, error) {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.HomeDocument{}, ErrInvalidInput
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	for _, doc := range s.homeDocuments {
		if doc.ID == documentID && doc.PropertyID == property.ID {
			return doc, nil
		}
	}
	return domain.HomeDocument{}, ErrHomeDocumentNotFound
}

func (s *MemoryStore) DeleteHomeDocument(_ context.Context, homeownerUserID, propertyID, documentID string) (domain.HomeDocument, error) {
	documentID = strings.TrimSpace(documentID)
	if documentID == "" {
		return domain.HomeDocument{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return domain.HomeDocument{}, err
	}
	for index := range s.homeDocuments {
		if s.homeDocuments[index].ID == documentID && s.homeDocuments[index].PropertyID == property.ID {
			deleted := s.homeDocuments[index]
			s.homeDocuments = slices.Delete(s.homeDocuments, index, index+1)
			return deleted, nil
		}
	}
	return domain.HomeDocument{}, ErrHomeDocumentNotFound
}

func (s *MemoryStore) CreateHomeTeamMember(_ context.Context, input CreateHomeTeamMemberInput) (domain.HomeTeamMember, error) {
	displayName, trade, phone, email, notes, err := validateHomeTeamFields(
		input.DisplayName, input.Trade, input.Phone, input.Email, input.Notes,
	)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	contractorOrgID := strings.TrimSpace(input.ContractorOrgID)
	lastProjectID := strings.TrimSpace(input.LastProjectID)

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	if lastProjectID != "" {
		proj, ok := s.projectByIDLocked(lastProjectID)
		if !ok || proj.PropertyID != property.ID {
			return domain.HomeTeamMember{}, ErrProjectNotFound
		}
		if contractorOrgID == "" {
			contractorOrgID = proj.ContractorOrgID
		} else if proj.ContractorOrgID != "" && contractorOrgID != proj.ContractorOrgID {
			return domain.HomeTeamMember{}, ErrInvalidInput
		}
	}
	if contractorOrgID != "" {
		if _, ok := s.organizationByIDLocked(contractorOrgID); !ok {
			return domain.HomeTeamMember{}, ErrOrganizationNotFound
		}
		for index := range s.homeTeamMembers {
			existing := &s.homeTeamMembers[index]
			if existing.PropertyID == property.ID && existing.ContractorOrgID == contractorOrgID {
				existing.DisplayName = displayName
				if trade != "" {
					existing.Trade = trade
				}
				if phone != "" {
					existing.Phone = phone
				}
				if email != "" {
					existing.Email = email
				}
				if notes != "" {
					existing.Notes = notes
				}
				if lastProjectID != "" {
					existing.LastProjectID = lastProjectID
				}
				return *existing, nil
			}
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
	s.homeTeamMembers = append(s.homeTeamMembers, member)
	return member, nil
}

func (s *MemoryStore) ListHomeTeamMembers(_ context.Context, homeownerUserID, propertyID string) ([]domain.HomeTeamMember, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return nil, err
	}
	return s.listHomeTeamMembersLocked(property.ID), nil
}

func (s *MemoryStore) listHomeTeamMembersLocked(propertyID string) []domain.HomeTeamMember {
	out := make([]domain.HomeTeamMember, 0)
	for _, item := range s.homeTeamMembers {
		if item.PropertyID == propertyID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b domain.HomeTeamMember) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out
}

func (s *MemoryStore) UpdateHomeTeamMember(_ context.Context, input UpdateHomeTeamMemberInput) (domain.HomeTeamMember, error) {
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

	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(input.HomeownerUserID, input.PropertyID)
	if err != nil {
		return domain.HomeTeamMember{}, err
	}
	for index := range s.homeTeamMembers {
		if s.homeTeamMembers[index].ID == memberID && s.homeTeamMembers[index].PropertyID == property.ID {
			s.homeTeamMembers[index].DisplayName = displayName
			s.homeTeamMembers[index].Trade = trade
			s.homeTeamMembers[index].Phone = phone
			s.homeTeamMembers[index].Email = email
			s.homeTeamMembers[index].Notes = notes
			return s.homeTeamMembers[index], nil
		}
	}
	return domain.HomeTeamMember{}, ErrHomeTeamMemberNotFound
}

func (s *MemoryStore) DeleteHomeTeamMember(_ context.Context, homeownerUserID, propertyID, memberID string) error {
	memberID = strings.TrimSpace(memberID)
	if memberID == "" {
		return ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	property, err := s.requireOwnedPropertyLocked(homeownerUserID, propertyID)
	if err != nil {
		return err
	}
	for index := range s.homeTeamMembers {
		if s.homeTeamMembers[index].ID == memberID && s.homeTeamMembers[index].PropertyID == property.ID {
			s.homeTeamMembers = slices.Delete(s.homeTeamMembers, index, index+1)
			return nil
		}
	}
	return ErrHomeTeamMemberNotFound
}
