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
