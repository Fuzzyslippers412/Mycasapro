package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

func (s *Server) registerHomePassportRoutes() {
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/passport", s.handleGetHomePassport)

	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/spaces", s.handleListHomeSpaces)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/properties/{propertyID}/spaces", s.handleCreateHomeSpace)
	s.mux.HandleFunc("PATCH /api/v1/homeowners/{homeownerID}/properties/{propertyID}/spaces/{spaceID}", s.handleUpdateHomeSpace)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/properties/{propertyID}/spaces/{spaceID}", s.handleDeleteHomeSpace)

	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/assets", s.handleListHomeAssets)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/properties/{propertyID}/assets", s.handleCreateHomeAsset)
	s.mux.HandleFunc("PATCH /api/v1/homeowners/{homeownerID}/properties/{propertyID}/assets/{assetID}", s.handleUpdateHomeAsset)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/properties/{propertyID}/assets/{assetID}", s.handleDeleteHomeAsset)

	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/documents", s.handleListHomeDocuments)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/properties/{propertyID}/documents", s.handleUploadHomeDocument)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/documents/{documentID}/file", s.handleDownloadHomeDocument)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/properties/{propertyID}/documents/{documentID}", s.handleDeleteHomeDocument)

	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties/{propertyID}/team", s.handleListHomeTeamMembers)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/properties/{propertyID}/team", s.handleCreateHomeTeamMember)
	s.mux.HandleFunc("PATCH /api/v1/homeowners/{homeownerID}/properties/{propertyID}/team/{memberID}", s.handleUpdateHomeTeamMember)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/properties/{propertyID}/team/{memberID}", s.handleDeleteHomeTeamMember)
}

func homePropertyPathValues(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return "", "", false
	}
	propertyID, ok := requirePathValue(w, r, "propertyID")
	return homeownerID, propertyID, ok
}

func decorateHomeDocument(homeownerID, propertyID string, doc domain.HomeDocument) domain.HomeDocument {
	doc.ContentPath = "/api/v1/homeowners/" + homeownerID + "/properties/" + propertyID + "/documents/" + doc.ID + "/file"
	return doc
}

func decorateHomeDocuments(homeownerID, propertyID string, docs []domain.HomeDocument) []domain.HomeDocument {
	out := make([]domain.HomeDocument, len(docs))
	for index, doc := range docs {
		out[index] = decorateHomeDocument(homeownerID, propertyID, doc)
	}
	return out
}

func (s *Server) handleGetHomePassport(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	passport, err := s.store.GetHomePassport(r.Context(), homeownerID, propertyID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	passport.Documents = decorateHomeDocuments(homeownerID, propertyID, passport.Documents)
	writeJSON(w, http.StatusOK, passport)
}

type homeSpacePayload struct {
	Name        string `json:"name"`
	FloorOrZone string `json:"floor_or_zone"`
	Notes       string `json:"notes"`
}

func (s *Server) handleListHomeSpaces(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	spaces, err := s.store.ListHomeSpaces(r.Context(), homeownerID, propertyID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"spaces": spaces})
}

func (s *Server) handleCreateHomeSpace(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	var payload homeSpacePayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	space, err := s.store.CreateHomeSpace(r.Context(), store.CreateHomeSpaceInput{
		HomeownerUserID: homeownerID,
		PropertyID:      propertyID,
		Name:            payload.Name,
		FloorOrZone:     payload.FloorOrZone,
		Notes:           payload.Notes,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, space)
}

func (s *Server) handleUpdateHomeSpace(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	spaceID, ok := requirePathValue(w, r, "spaceID")
	if !ok {
		return
	}
	var payload homeSpacePayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	space, err := s.store.UpdateHomeSpace(r.Context(), store.UpdateHomeSpaceInput{
		HomeownerUserID: homeownerID,
		PropertyID:      propertyID,
		SpaceID:         spaceID,
		Name:            payload.Name,
		FloorOrZone:     payload.FloorOrZone,
		Notes:           payload.Notes,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, space)
}

func (s *Server) handleDeleteHomeSpace(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	spaceID, ok := requirePathValue(w, r, "spaceID")
	if !ok {
		return
	}
	if err := s.store.DeleteHomeSpace(r.Context(), homeownerID, propertyID, spaceID); err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type homeAssetPayload struct {
	SpaceID           string `json:"space_id"`
	Name              string `json:"name"`
	Category          string `json:"category"`
	Manufacturer      string `json:"manufacturer"`
	ModelNumber       string `json:"model_number"`
	SerialNumber      string `json:"serial_number"`
	InstalledOn       string `json:"installed_on"`
	WarrantyExpiresOn string `json:"warranty_expires_on"`
	Notes             string `json:"notes"`
}

func (s *Server) handleListHomeAssets(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	assets, err := s.store.ListHomeAssets(r.Context(), homeownerID, propertyID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": assets})
}

func (s *Server) handleCreateHomeAsset(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	var payload homeAssetPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	asset, err := s.store.CreateHomeAsset(r.Context(), store.CreateHomeAssetInput{
		HomeownerUserID:   homeownerID,
		PropertyID:        propertyID,
		SpaceID:           payload.SpaceID,
		Name:              payload.Name,
		Category:          payload.Category,
		Manufacturer:      payload.Manufacturer,
		ModelNumber:       payload.ModelNumber,
		SerialNumber:      payload.SerialNumber,
		InstalledOn:       payload.InstalledOn,
		WarrantyExpiresOn: payload.WarrantyExpiresOn,
		Notes:             payload.Notes,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, asset)
}

func (s *Server) handleUpdateHomeAsset(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	assetID, ok := requirePathValue(w, r, "assetID")
	if !ok {
		return
	}
	var payload homeAssetPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	asset, err := s.store.UpdateHomeAsset(r.Context(), store.UpdateHomeAssetInput{
		HomeownerUserID:   homeownerID,
		PropertyID:        propertyID,
		AssetID:           assetID,
		SpaceID:           payload.SpaceID,
		Name:              payload.Name,
		Category:          payload.Category,
		Manufacturer:      payload.Manufacturer,
		ModelNumber:       payload.ModelNumber,
		SerialNumber:      payload.SerialNumber,
		InstalledOn:       payload.InstalledOn,
		WarrantyExpiresOn: payload.WarrantyExpiresOn,
		Notes:             payload.Notes,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (s *Server) handleDeleteHomeAsset(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	assetID, ok := requirePathValue(w, r, "assetID")
	if !ok {
		return
	}
	if err := s.store.DeleteHomeAsset(r.Context(), homeownerID, propertyID, assetID); err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListHomeDocuments(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	docs, err := s.store.ListHomeDocuments(r.Context(), homeownerID, propertyID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": decorateHomeDocuments(homeownerID, propertyID, docs)})
}

func (s *Server) handleUploadHomeDocument(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	upload, ok := s.receiveAttachment(w, r)
	if !ok {
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = upload.FileName
	}
	docType := strings.TrimSpace(r.FormValue("doc_type"))
	if docType == "" {
		docType = "manual"
	}
	assetID := strings.TrimSpace(r.FormValue("asset_id"))

	doc, err := s.store.CreateHomeDocument(r.Context(), store.CreateHomeDocumentInput{
		HomeownerUserID: homeownerID,
		PropertyID:      propertyID,
		AssetID:         assetID,
		Title:           title,
		DocType:         docType,
		FileName:        upload.FileName,
		ContentType:     upload.ContentType,
		SizeBytes:       upload.SizeBytes,
		StorageKey:      upload.StorageKey,
	})
	if err != nil {
		_ = s.files.Delete(r.Context(), upload.StorageKey)
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, decorateHomeDocument(homeownerID, propertyID, doc))
}

func (s *Server) handleDownloadHomeDocument(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	documentID, ok := requirePathValue(w, r, "documentID")
	if !ok {
		return
	}
	doc, err := s.store.GetHomeDocument(r.Context(), homeownerID, propertyID, documentID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	data, err := s.files.Read(r.Context(), doc.StorageKey)
	if errors.Is(err, filestore.ErrNotFound) {
		writeError(w, http.StatusNotFound, "document_missing", "the document file is no longer available")
		return
	}
	if err != nil {
		writeInternalError(w, r, "document_read_failed", err)
		return
	}
	w.Header().Set("Content-Type", doc.ContentType)
	w.Header().Set("Content-Length", int64String(int64(len(data))))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": doc.FileName}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteHomeDocument(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	documentID, ok := requirePathValue(w, r, "documentID")
	if !ok {
		return
	}
	deleted, err := s.store.DeleteHomeDocument(r.Context(), homeownerID, propertyID, documentID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	_ = s.files.Delete(r.Context(), deleted.StorageKey)
	w.WriteHeader(http.StatusNoContent)
}

type homeTeamMemberPayload struct {
	ContractorOrgID string `json:"contractor_org_id"`
	DisplayName     string `json:"display_name"`
	Trade           string `json:"trade"`
	Phone           string `json:"phone"`
	Email           string `json:"email"`
	Notes           string `json:"notes"`
	LastProjectID   string `json:"last_project_id"`
}

func (s *Server) handleListHomeTeamMembers(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	members, err := s.store.ListHomeTeamMembers(r.Context(), homeownerID, propertyID)
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"team_members": members})
}

func (s *Server) handleCreateHomeTeamMember(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	var payload homeTeamMemberPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	member, err := s.store.CreateHomeTeamMember(r.Context(), store.CreateHomeTeamMemberInput{
		HomeownerUserID: homeownerID,
		PropertyID:      propertyID,
		ContractorOrgID: payload.ContractorOrgID,
		DisplayName:     payload.DisplayName,
		Trade:           payload.Trade,
		Phone:           payload.Phone,
		Email:           payload.Email,
		Notes:           payload.Notes,
		LastProjectID:   payload.LastProjectID,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, member)
}

func (s *Server) handleUpdateHomeTeamMember(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	memberID, ok := requirePathValue(w, r, "memberID")
	if !ok {
		return
	}
	var payload homeTeamMemberPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	member, err := s.store.UpdateHomeTeamMember(r.Context(), store.UpdateHomeTeamMemberInput{
		HomeownerUserID: homeownerID,
		PropertyID:      propertyID,
		MemberID:        memberID,
		DisplayName:     payload.DisplayName,
		Trade:           payload.Trade,
		Phone:           payload.Phone,
		Email:           payload.Email,
		Notes:           payload.Notes,
	})
	if err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, member)
}

func (s *Server) handleDeleteHomeTeamMember(w http.ResponseWriter, r *http.Request) {
	homeownerID, propertyID, ok := homePropertyPathValues(w, r)
	if !ok {
		return
	}
	memberID, ok := requirePathValue(w, r, "memberID")
	if !ok {
		return
	}
	if err := s.store.DeleteHomeTeamMember(r.Context(), homeownerID, propertyID, memberID); err != nil {
		writeHomePassportStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeHomePassportStoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrPropertyNotFound):
		writeError(w, http.StatusNotFound, "property_not_found", "property not found")
	case errors.Is(err, store.ErrHomeSpaceNotFound):
		writeError(w, http.StatusNotFound, "space_not_found", "room or space not found")
	case errors.Is(err, store.ErrHomeAssetNotFound):
		writeError(w, http.StatusNotFound, "asset_not_found", "system or appliance not found")
	case errors.Is(err, store.ErrHomeDocumentNotFound):
		writeError(w, http.StatusNotFound, "document_not_found", "document not found")
	case errors.Is(err, store.ErrHomeTeamMemberNotFound):
		writeError(w, http.StatusNotFound, "team_member_not_found", "home team member not found")
	case errors.Is(err, store.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, "project_not_found", "project not found for this property")
	case errors.Is(err, store.ErrOrganizationNotFound):
		writeError(w, http.StatusNotFound, "organization_not_found", "contractor organization not found")
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "check the provided home record details")
	default:
		writeInternalError(w, r, "home_passport_failed", err)
	}
}
