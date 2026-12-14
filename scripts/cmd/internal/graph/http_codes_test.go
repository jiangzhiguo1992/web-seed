package graph

import "testing"

func TestAssignHTTPErrorCodesKeepsExisting(t *testing.T) {
	ranges := map[string][2]int{"account": {6000, 6999}}
	current := map[string]int{"platform.errors.account.A": 6002, "platform.errors.account.REMOVED": 6003}
	got, err := assignHTTPErrorCodes(ranges, []string{"account"}, map[string][]string{
		"account": {"platform.errors.account.A", "platform.errors.account.B", "platform.errors.account.C"},
	}, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got["platform.errors.account.A"] != 6002 {
		t.Fatalf("existing code changed: %v", got)
	}
	if got["platform.errors.account.B"] != 6001 || got["platform.errors.account.C"] != 6003 {
		t.Fatalf("new codes not assigned to free slots: %v", got)
	}
	if _, ok := got["platform.errors.account.REMOVED"]; ok {
		t.Fatalf("removed error kept a code: %v", got)
	}
}

func TestAssignHTTPErrorCodesRejectsOverflow(t *testing.T) {
	_, err := assignHTTPErrorCodes(map[string][2]int{"x": {1000, 1001}}, []string{"x"}, map[string][]string{
		"x": {"platform.errors.x.A", "platform.errors.x.B"},
	}, nil, nil)
	if err == nil {
		t.Fatal("expected range overflow")
	}
}

func TestAssignHTTPErrorCodesSkipsReserved(t *testing.T) {
	got, err := assignHTTPErrorCodes(map[string][2]int{"account": {60000, 69999}}, []string{"account"}, map[string][]string{
		"account": {"platform.errors.account.NEW"},
	}, map[string]int{}, map[string][]int{"account": {60001}})
	if err != nil {
		t.Fatal(err)
	}
	if got["platform.errors.account.NEW"] != 60002 {
		t.Fatalf("reserved code reused: %v", got)
	}
}

func TestRetiredCodesExcludesReactivatedCode(t *testing.T) {
	got := retiredCodes(map[string][2]int{"account": {60000, 69999}}, map[string]int{
		"platform.errors.account.REACTIVATED": 60001,
	}, map[string][]int{"account": {60001, 60002}}, map[string]bool{
		"platform.errors.account.REACTIVATED": true,
	})
	if len(got["account"]) != 1 || got["account"][0] != 60002 {
		t.Fatalf("active code must leave reserved, retired code must stay: %v", got)
	}
}

func TestAssignModuleRangesPreservesExistingAndAddsNext(t *testing.T) {
	got := assignModuleRanges([]string{"account", "common", "new"}, map[string][2]int{
		"account": {60000, 69999},
		"common":  {30000, 39999},
		"removed": {20000, 29999},
	})
	if got["account"] != [2]int{60000, 69999} || got["common"] != [2]int{30000, 39999} {
		t.Fatalf("existing ranges changed: %v", got)
	}
	if got["new"] != [2]int{20000, 29999} {
		t.Fatalf("new module must take the lowest free band: %v", got)
	}
	if _, ok := got["removed"]; ok {
		t.Fatalf("removed module kept a range: %v", got)
	}
}

func TestAssignModuleRangesRejectsInvalidWidth(t *testing.T) {
	got := assignModuleRanges([]string{"account"}, map[string][2]int{"account": {60000, 60099}})
	if got["account"] != [2]int{20000, 29999} {
		t.Fatalf("non-10000 range must be reassigned: %v", got)
	}
}
