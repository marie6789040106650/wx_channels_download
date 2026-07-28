package officialaccount

import "testing"

func TestOfficialAccountAPIURLPreservesAbsoluteOrigin(t *testing.T) {
	got := officialAccountAPIURL(
		"http://127.0.0.1:2022",
		"/api/mp/msg/list",
		"test-biz",
		"test token",
	)
	want := "http://127.0.0.1:2022/api/mp/msg/list?biz=test-biz&token=test+token"
	if got != want {
		t.Fatalf("officialAccountAPIURL() = %q, want %q", got, want)
	}
}
