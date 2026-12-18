package cli

import (
	"errors"
	"testing"
)

func TestUpdateUsage(t *testing.T) {
	err := updateCmd([]string{"extra"})
	if err == nil || !errors.Is(err, errUsage) {
		t.Fatalf("update with an argument = %v, want a usage error", err)
	}
}
