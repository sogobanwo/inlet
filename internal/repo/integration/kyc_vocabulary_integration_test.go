//go:build integration

package repo_test

import (
	"errors"
	"reflect"
	"regexp"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/jes-labs/inlet/internal/usecase"
)

// Drift guard: the Go vocabulary and users_kyc_status_check must list exactly
// the same values. Adding a status on one side only fails this test.
func TestKYCVocabulary_MatchesDBCheckConstraint(t *testing.T) {
	db := openTestDB(t)

	var def string
	if err := db.QueryRow(`
		SELECT pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conname = 'users_kyc_status_check' AND conrelid = 'users'::regclass`).Scan(&def); err != nil {
		t.Fatalf("read users_kyc_status_check: %v", err)
	}

	var dbValues []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
		dbValues = append(dbValues, m[1])
	}
	goValues := make([]string, len(usecase.KYCStatuses))
	for i, s := range usecase.KYCStatuses {
		goValues[i] = string(s)
	}
	sort.Strings(dbValues)
	sort.Strings(goValues)

	if !reflect.DeepEqual(dbValues, goValues) {
		t.Fatalf("vocabulary drift: DB %v vs Go %v (constraint: %s)", dbValues, goValues, def)
	}
}

// The database is the last line of defence: even a writer that bypasses the
// Go layer cannot store a value outside the vocabulary.
func TestUsersTable_RejectsAnyKYCStatusOutsideTheVocabulary(t *testing.T) {
	db := openTestDB(t)

	for _, bad := range []string{"approved", "Verified", "", "suspended"} {
		_, err := db.Exec(`INSERT INTO users (email, kyc_status) VALUES ($1, $2)`,
			"kyc-bad-"+uuid.NewString()+"@example.com", bad)

		var pqErr *pq.Error
		if !errors.As(err, &pqErr) || pqErr.Code != "23514" {
			t.Errorf("kyc_status %q: expected a check_violation (23514), got %v", bad, err)
		}
	}
}
