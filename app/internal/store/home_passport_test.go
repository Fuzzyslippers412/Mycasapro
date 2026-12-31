package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/testdb"
)

func openHomePassportTestStore(t *testing.T) Store {
	t.Helper()
	if testdb.Enabled() {
		return NewPostgresStore(testdb.Open(t))
	}
	return NewMemoryStore()
}

func TestHomePassportStoreCRUDAndTwoHomeIsolation(t *testing.T) {
	repo := openHomePassportTestStore(t)
	ctx := context.Background()

	owner, err := repo.CreateUser(ctx, CreateUserInput{
		Email: "passport-owner@example.test", DisplayName: "Owner", Role: domain.RoleHomeowner, PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	otherOwner, err := repo.CreateUser(ctx, CreateUserInput{
		Email: "other-owner@example.test", DisplayName: "Other", Role: domain.RoleHomeowner, PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("create other owner: %v", err)
	}
	proUser, err := repo.CreateUser(ctx, CreateUserInput{
		Email: "passport-pro@example.test", DisplayName: "Pro", Role: domain.RoleContractor, PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("create pro: %v", err)
	}
	org, err := repo.CreateOrganization(ctx, CreateOrganizationInput{ContractorUserID: proUser.ID, Name: "Juniper HVAC"})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	homeA, err := repo.CreateProperty(ctx, CreatePropertyInput{
		HomeownerUserID: owner.ID, Label: "City House", AddressLine1: "10 Elm St", City: "Seattle", Region: "WA", PostalCode: "98101",
	})
	if err != nil {
		t.Fatalf("create homeA: %v", err)
	}
	homeB, err := repo.CreateProperty(ctx, CreatePropertyInput{
		HomeownerUserID: owner.ID, Label: "Lake House", AddressLine1: "20 Lake Rd", City: "Chelan", Region: "WA", PostalCode: "98816",
	})
	if err != nil {
		t.Fatalf("create homeB: %v", err)
	}

	// Spaces CRUD
	kitchenA, err := repo.CreateHomeSpace(ctx, CreateHomeSpaceInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, Name: "Kitchen", FloorOrZone: "First floor", Notes: "South wing",
	})
	if err != nil {
		t.Fatalf("create space A: %v", err)
	}
	deckB, err := repo.CreateHomeSpace(ctx, CreateHomeSpaceInput{
		HomeownerUserID: owner.ID, PropertyID: homeB.ID, Name: "Dock Deck", FloorOrZone: "Exterior",
	})
	if err != nil {
		t.Fatalf("create space B: %v", err)
	}
	kitchenA, err = repo.UpdateHomeSpace(ctx, UpdateHomeSpaceInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, SpaceID: kitchenA.ID, Name: "Main Kitchen", FloorOrZone: "First floor", Notes: "Remodeled",
	})
	if err != nil || kitchenA.Name != "Main Kitchen" {
		t.Fatalf("update space A: %+v err=%v", kitchenA, err)
	}

	// Cross-home space linkage on asset must fail
	if _, err := repo.CreateHomeAsset(ctx, CreateHomeAssetInput{
		HomeownerUserID: owner.ID, PropertyID: homeB.ID, SpaceID: kitchenA.ID, Name: "Heat Pump", Category: "heating-cooling",
	}); err != ErrHomeSpaceNotFound {
		t.Fatalf("expected ErrHomeSpaceNotFound when linking homeB asset to homeA space, got %v", err)
	}

	// Asset CRUD
	boilerA, err := repo.CreateHomeAsset(ctx, CreateHomeAssetInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, SpaceID: kitchenA.ID, Name: "Induction Range", Category: "appliance",
		Manufacturer: "Bosch", ModelNumber: "HII8057U", SerialNumber: "SN-9912",
		InstalledOn: "2024-05-10", WarrantyExpiresOn: "2029-05-10", Notes: "240V circuit",
	})
	if err != nil {
		t.Fatalf("create asset A: %v", err)
	}
	if boilerA.InstalledOn != "2024-05-10" || boilerA.WarrantyExpiresOn != "2029-05-10" {
		t.Fatalf("unexpected dates: %+v", boilerA)
	}
	boilerA, err = repo.UpdateHomeAsset(ctx, UpdateHomeAssetInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, AssetID: boilerA.ID, SpaceID: kitchenA.ID,
		Name: "Bosch Induction Range", Category: "appliance", Manufacturer: "Bosch",
		ModelNumber: "HII8057U", SerialNumber: "SN-9912-REV", InstalledOn: "2024-05-10", WarrantyExpiresOn: "2030-05-10",
	})
	if err != nil || boilerA.SerialNumber != "SN-9912-REV" {
		t.Fatalf("update asset A: %+v err=%v", boilerA, err)
	}

	// Document CRUD & cross-home asset linkage rejection
	if _, err := repo.CreateHomeDocument(ctx, CreateHomeDocumentInput{
		HomeownerUserID: owner.ID, PropertyID: homeB.ID, AssetID: boilerA.ID,
		Title: "Range Manual", DocType: "manual", FileName: "manual.pdf", ContentType: "application/pdf", SizeBytes: 128, StorageKey: "file_wrong",
	}); err != ErrHomeAssetNotFound {
		t.Fatalf("expected ErrHomeAssetNotFound for cross-home asset_id, got %v", err)
	}
	docA, err := repo.CreateHomeDocument(ctx, CreateHomeDocumentInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, AssetID: boilerA.ID,
		Title: "Bosch Owner Manual", DocType: "manual", FileName: "bosch.pdf", ContentType: "application/pdf", SizeBytes: 2048, StorageKey: "file_bosch",
	})
	if err != nil {
		t.Fatalf("create doc A: %v", err)
	}

	// Home Team CRUD + org deduplication
	memberA, err := repo.CreateHomeTeamMember(ctx, CreateHomeTeamMemberInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, ContractorOrgID: org.ID,
		DisplayName: "Juniper HVAC", Trade: "heating-cooling", Phone: "206-555-0144", Email: "service@juniper.test", Notes: "Annual filter service",
	})
	if err != nil {
		t.Fatalf("create team member A: %v", err)
	}
	dedupedA, err := repo.CreateHomeTeamMember(ctx, CreateHomeTeamMemberInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, ContractorOrgID: org.ID,
		DisplayName: "Juniper HVAC Co.", Trade: "heating-cooling", Notes: "Updated note",
	})
	if err != nil || dedupedA.ID != memberA.ID || dedupedA.Phone != "206-555-0144" {
		t.Fatalf("expected org deduplication on same property, got %+v err=%v", dedupedA, err)
	}
	memberA, err = repo.UpdateHomeTeamMember(ctx, UpdateHomeTeamMemberInput{
		HomeownerUserID: owner.ID, PropertyID: homeA.ID, MemberID: memberA.ID,
		DisplayName: "Juniper Heating & Cooling", Trade: "heating-cooling", Phone: "206-555-0199", Email: "service@juniper.test", Notes: "Preferred pro",
	})
	if err != nil || memberA.Phone != "206-555-0199" {
		t.Fatalf("update team member: %+v err=%v", memberA, err)
	}

	// Verify strict two-home isolation & cross-owner rejection
	if _, err := repo.GetHomePassport(ctx, otherOwner.ID, homeA.ID); err != ErrPropertyNotFound {
		t.Fatalf("other owner must not read homeA passport: %v", err)
	}

	passportA, err := repo.GetHomePassport(ctx, owner.ID, homeA.ID)
	if err != nil {
		t.Fatalf("get passport A: %v", err)
	}
	if len(passportA.Spaces) != 1 || len(passportA.Assets) != 1 || len(passportA.Documents) != 1 || len(passportA.TeamMembers) != 1 {
		t.Fatalf("unexpected passportA counts: %+v", passportA)
	}

	passportB, err := repo.GetHomePassport(ctx, owner.ID, homeB.ID)
	if err != nil {
		t.Fatalf("get passport B: %v", err)
	}
	if len(passportB.Spaces) != 1 || passportB.Spaces[0].ID != deckB.ID || len(passportB.Assets) != 0 || len(passportB.Documents) != 0 || len(passportB.TeamMembers) != 0 {
		t.Fatalf("homeA records bled into homeB: %+v", passportB)
	}

	// Deleting space nulls space_id on asset; deleting asset nulls asset_id on document
	if err := repo.DeleteHomeSpace(ctx, owner.ID, homeA.ID, kitchenA.ID); err != nil {
		t.Fatalf("delete spaceA: %v", err)
	}
	assetsAfterSpaceDelete, err := repo.ListHomeAssets(ctx, owner.ID, homeA.ID)
	if err != nil || len(assetsAfterSpaceDelete) != 1 || assetsAfterSpaceDelete[0].SpaceID != "" {
		t.Fatalf("expected asset space_id cleared after space delete: %+v err=%v", assetsAfterSpaceDelete, err)
	}

	if err := repo.DeleteHomeAsset(ctx, owner.ID, homeA.ID, boilerA.ID); err != nil {
		t.Fatalf("delete assetA: %v", err)
	}
	docsAfterAssetDelete, err := repo.ListHomeDocuments(ctx, owner.ID, homeA.ID)
	if err != nil || len(docsAfterAssetDelete) != 1 || docsAfterAssetDelete[0].AssetID != "" {
		t.Fatalf("expected document asset_id cleared after asset delete: %+v err=%v", docsAfterAssetDelete, err)
	}

	deletedDoc, err := repo.DeleteHomeDocument(ctx, owner.ID, homeA.ID, docA.ID)
	if err != nil || deletedDoc.StorageKey != "file_bosch" {
		t.Fatalf("delete docA: %+v err=%v", deletedDoc, err)
	}
	if err := repo.DeleteHomeTeamMember(ctx, owner.ID, homeA.ID, memberA.ID); err != nil {
		t.Fatalf("delete memberA: %v", err)
	}
}

func TestHomePassportDownMigrationCleanlyDropsTables(t *testing.T) {
	if !testdb.Enabled() {
		t.Skip("real Postgres test database not configured")
	}
	db := testdb.Open(t)
	downPath := filepath.Join(testdb.MigrationsDir(), "000029_home_passport.down.sql")
	downSQL, err := os.ReadFile(downPath)
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := db.Exec(string(downSQL)); err != nil {
		t.Fatalf("execute down migration: %v", err)
	}
}
