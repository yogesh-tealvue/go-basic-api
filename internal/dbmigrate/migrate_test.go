package dbmigrate

import (
	"strings"
	"testing"
)

func TestUpRejectsNonPostgresURL(t *testing.T) {
	err := Up("mysql://localhost/db")
	if err == nil {
		t.Fatal("Up() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), "postgres://") {
		t.Fatalf("Up() error = %v, want it to mention postgres://", err)
	}
}

func TestDownRejectsNonPostgresURL(t *testing.T) {
	err := Down("not a url")
	if err == nil {
		t.Fatal("Down() error = nil, want an error")
	}
}
