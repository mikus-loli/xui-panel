package sub

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
)

func setSubSetting(t *testing.T, key, value string) {
	t.Helper()
	db := database.GetDB()
	if err := db.Exec("DELETE FROM settings WHERE key = ?", key).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO settings (key, value) VALUES (?, ?)", key, value).Error; err != nil {
		t.Fatal(err)
	}
}

func TestServerInitMatchesConfiguredSubscriptionPaths(t *testing.T) {
	initSubDB(t)
	setSubSetting(t, "subEnable", "true")
	setSubSetting(t, "subPath", "/sub/")
	setSubSetting(t, "subJsonPath", "/json/")
	setSubSetting(t, "subClashPath", "/clash/")
	setSubSetting(t, "subClashEnable", "false")

	s := &Server{}
	if err := s.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}

	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/sub/abc", true},
		{"/sub/abc/extra", true},
		{"/sub", true},
		{"/json/abc", true},
		{"/clash/abc", true},
		{"/submarine/abc", false},
		{"/mihomo/abc", false},
		{"/panel/api/inbounds", false},
	} {
		if got := s.Matches(httptest.NewRequest(http.MethodGet, tc.path, nil)); got != tc.want {
			t.Fatalf("Matches(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	setSubSetting(t, "subClashEnable", "true")
	s = &Server{}
	if err := s.Init(); err != nil {
		t.Fatalf("Init with clash aliases: %v", err)
	}
	for _, path := range []string{"/mihomo/abc", "/clash-legacy/abc"} {
		if !s.Matches(httptest.NewRequest(http.MethodGet, path, nil)) {
			t.Errorf("Matches(%q) = false, want true", path)
		}
	}

	setSubSetting(t, "subEnable", "false")
	s = &Server{}
	if err := s.Init(); err != nil {
		t.Fatalf("Init disabled: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/sub/abc", nil)
	if s.Matches(req) {
		t.Fatal("disabled subscription server must not claim any path")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("ServeHTTP without a handler = %d, want 404", rec.Code)
	}
}
