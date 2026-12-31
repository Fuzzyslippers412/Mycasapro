package store

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

var (
	ErrHomeSpaceNotFound      = errors.New("home space not found")
	ErrHomeAssetNotFound      = errors.New("home asset not found")
	ErrHomeDocumentNotFound   = errors.New("home document not found")
	ErrHomeTeamMemberNotFound = errors.New("home team member not found")
)

type CreateHomeSpaceInput struct {
	HomeownerUserID string
	PropertyID      string
	Name            string
	FloorOrZone     string
	Notes           string
}

type UpdateHomeSpaceInput struct {
	HomeownerUserID string
	PropertyID      string
	SpaceID         string
	Name            string
	FloorOrZone     string
	Notes           string
}

type CreateHomeAssetInput struct {
	HomeownerUserID   string
	PropertyID        string
	SpaceID           string
	Name              string
	Category          string
	Manufacturer      string
	ModelNumber       string
	SerialNumber      string
	InstalledOn       string
	WarrantyExpiresOn string
	Notes             string
}

type UpdateHomeAssetInput struct {
	HomeownerUserID   string
	PropertyID        string
	AssetID           string
	SpaceID           string
	Name              string
	Category          string
	Manufacturer      string
	ModelNumber       string
	SerialNumber      string
	InstalledOn       string
	WarrantyExpiresOn string
	Notes             string
}

type CreateHomeDocumentInput struct {
	HomeownerUserID string
	PropertyID      string
	AssetID         string
	Title           string
	DocType         string
	FileName        string
	ContentType     string
	SizeBytes       int64
	StorageKey      string
}

type CreateHomeTeamMemberInput struct {
	HomeownerUserID string
	PropertyID      string
	ContractorOrgID string
	DisplayName     string
	Trade           string
	Phone           string
	Email           string
	Notes           string
	LastProjectID   string
}

type UpdateHomeTeamMemberInput struct {
	HomeownerUserID string
	PropertyID      string
	MemberID        string
	DisplayName     string
	Trade           string
	Phone           string
	Email           string
	Notes           string
}

type HomePassportStore interface {
	GetHomePassport(context.Context, string, string) (domain.HomePassport, error)
	CreateHomeSpace(context.Context, CreateHomeSpaceInput) (domain.HomeSpace, error)
	ListHomeSpaces(context.Context, string, string) ([]domain.HomeSpace, error)
	UpdateHomeSpace(context.Context, UpdateHomeSpaceInput) (domain.HomeSpace, error)
	DeleteHomeSpace(context.Context, string, string, string) error

	CreateHomeAsset(context.Context, CreateHomeAssetInput) (domain.HomeAsset, error)
	ListHomeAssets(context.Context, string, string) ([]domain.HomeAsset, error)
	UpdateHomeAsset(context.Context, UpdateHomeAssetInput) (domain.HomeAsset, error)
	DeleteHomeAsset(context.Context, string, string, string) error

	CreateHomeDocument(context.Context, CreateHomeDocumentInput) (domain.HomeDocument, error)
	ListHomeDocuments(context.Context, string, string) ([]domain.HomeDocument, error)
	GetHomeDocument(context.Context, string, string, string) (domain.HomeDocument, error)
	DeleteHomeDocument(context.Context, string, string, string) (domain.HomeDocument, error)

	CreateHomeTeamMember(context.Context, CreateHomeTeamMemberInput) (domain.HomeTeamMember, error)
	ListHomeTeamMembers(context.Context, string, string) ([]domain.HomeTeamMember, error)
	UpdateHomeTeamMember(context.Context, UpdateHomeTeamMemberInput) (domain.HomeTeamMember, error)
	DeleteHomeTeamMember(context.Context, string, string, string) error
}

func normalizeOptionalDate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) >= 10 {
		if parsed, err := time.Parse("2006-01-02", trimmed[:10]); err == nil {
			if len(trimmed) == 10 {
				return parsed.Format("2006-01-02"), nil
			}
			if _, fullErr := time.Parse(time.RFC3339, trimmed); fullErr == nil {
				return parsed.Format("2006-01-02"), nil
			}
		}
	}
	return "", ErrInvalidInput
}

func validateHomeSpaceFields(name, floorOrZone, notes string) (string, string, string, error) {
	name = strings.TrimSpace(name)
	floorOrZone = strings.TrimSpace(floorOrZone)
	notes = strings.TrimSpace(notes)
	if name == "" || len(name) > 120 || len(floorOrZone) > 120 || len(notes) > 2000 {
		return "", "", "", ErrInvalidInput
	}
	return name, floorOrZone, notes, nil
}

func validateHomeAssetFields(name, category, manufacturer, modelNumber, serialNumber, installedOn, warrantyExpiresOn, notes string) (domain.HomeAsset, error) {
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(category)
	manufacturer = strings.TrimSpace(manufacturer)
	modelNumber = strings.TrimSpace(modelNumber)
	serialNumber = strings.TrimSpace(serialNumber)
	notes = strings.TrimSpace(notes)
	if name == "" || len(name) > 160 || category == "" || len(category) > 80 ||
		len(manufacturer) > 120 || len(modelNumber) > 120 || len(serialNumber) > 120 || len(notes) > 4000 {
		return domain.HomeAsset{}, ErrInvalidInput
	}
	normInstalled, err := normalizeOptionalDate(installedOn)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	normWarranty, err := normalizeOptionalDate(warrantyExpiresOn)
	if err != nil {
		return domain.HomeAsset{}, err
	}
	return domain.HomeAsset{
		Name:              name,
		Category:          category,
		Manufacturer:      manufacturer,
		ModelNumber:       modelNumber,
		SerialNumber:      serialNumber,
		InstalledOn:       normInstalled,
		WarrantyExpiresOn: normWarranty,
		Notes:             notes,
	}, nil
}

func validateHomeDocumentType(docType string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(docType))
	switch normalized {
	case "manual", "warranty", "receipt", "permit", "inspection", "other":
		return normalized, true
	default:
		return "", false
	}
}

func validateHomeTeamFields(displayName, trade, phone, email, notes string) (string, string, string, string, string, error) {
	displayName = strings.TrimSpace(displayName)
	trade = strings.TrimSpace(trade)
	phone = strings.TrimSpace(phone)
	email = strings.ToLower(strings.TrimSpace(email))
	notes = strings.TrimSpace(notes)
	if displayName == "" || len(displayName) > 160 || len(trade) > 120 || len(phone) > 40 || len(email) > 160 || len(notes) > 4000 {
		return "", "", "", "", "", ErrInvalidInput
	}
	if email != "" {
		parsed, err := mail.ParseAddress(email)
		if err != nil || !strings.EqualFold(parsed.Address, email) {
			return "", "", "", "", "", ErrInvalidInput
		}
	}
	return displayName, trade, phone, email, notes, nil
}
