package testdb

import "testing"

func TestValidateURLRefusesNonTestDatabases(t *testing.T) {
	for _, raw := range []string{
		"", "mysql://localhost/x_test", "postgres://localhost/mycasapro",
		"postgres://localhost/mycasapro?application_name=_test", "postgres://localhost/x_test?dbname=mycasapro",
	} {
		if _, err := ValidateURL(raw); err == nil {
			t.Errorf("expected %q to be refused", raw)
		}
	}
	if _, err := ValidateURL("postgres://localhost:5432/mycasapro_test?sslmode=disable"); err != nil {
		t.Fatal(err)
	}
}
