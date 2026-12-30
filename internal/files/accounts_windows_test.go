package files

import (
	"slices"
	"testing"
)

// The names are in the language of the system, so only the SIDs behind them are checked.
func TestAccountsOfWindows(t *testing.T) {
	users, groups, err := Accounts(t.Context())
	if err != nil || len(users) == 0 || len(groups) == 0 {
		t.Fatalf("%d users, %d groups, %v", len(users), len(groups), err)
	}
	sids, err := AccountSIDs(t.Context(), groups)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"S-1-1-0", "S-1-5-18", "S-1-5-32-544"} { // everyone, system, administrators
		if !slices.Contains(sids, want) {
			t.Errorf("no %s among %q", want, groups)
		}
	}
	if sids, err = AccountSIDs(t.Context(), users); err != nil || slices.Contains(sids, "") {
		t.Errorf("%q cannot all be found again: %q, %v", users, sids, err)
	}
}
