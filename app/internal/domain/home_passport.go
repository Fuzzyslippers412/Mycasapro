package domain

import "time"

type HomeSpace struct {
	ID          string    `json:"id"`
	PropertyID  string    `json:"property_id"`
	Name        string    `json:"name"`
	FloorOrZone string    `json:"floor_or_zone,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type HomeAsset struct {
	ID                string    `json:"id"`
	PropertyID        string    `json:"property_id"`
	SpaceID           string    `json:"space_id,omitempty"`
	Name              string    `json:"name"`
	Category          string    `json:"category"`
	Manufacturer      string    `json:"manufacturer,omitempty"`
	ModelNumber       string    `json:"model_number,omitempty"`
	SerialNumber      string    `json:"serial_number,omitempty"`
	InstalledOn       string    `json:"installed_on,omitempty"`
	WarrantyExpiresOn string    `json:"warranty_expires_on,omitempty"`
	Notes             string    `json:"notes,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type HomeDocument struct {
	ID          string    `json:"id"`
	PropertyID  string    `json:"property_id"`
	AssetID     string    `json:"asset_id,omitempty"`
	Title       string    `json:"title"`
	DocType     string    `json:"doc_type"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	StorageKey  string    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	ContentPath string    `json:"content_path,omitempty"`
}

type HomeTeamMember struct {
	ID              string    `json:"id"`
	PropertyID      string    `json:"property_id"`
	ContractorOrgID string    `json:"contractor_org_id,omitempty"`
	DisplayName     string    `json:"display_name"`
	Trade           string    `json:"trade,omitempty"`
	Phone           string    `json:"phone,omitempty"`
	Email           string    `json:"email,omitempty"`
	Notes           string    `json:"notes,omitempty"`
	LastProjectID   string    `json:"last_project_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type HomePassport struct {
	Property    Property         `json:"property"`
	Spaces      []HomeSpace      `json:"spaces"`
	Assets      []HomeAsset      `json:"assets"`
	Documents   []HomeDocument   `json:"documents"`
	TeamMembers []HomeTeamMember `json:"team_members"`
}
