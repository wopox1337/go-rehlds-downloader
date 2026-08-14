package cli

import (
	"testing"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestParseTargetOS(t *testing.T) {
	cases := []struct {
		raw     string
		want    entity.OS
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"linux", entity.OSLinux, false},
		{"LINUX", entity.OSLinux, false},
		{"win32", entity.OSWin32, false},
		{"win32", entity.OSWin32, false},
		{"windows", entity.OSWin32, false},
		{"darwin", "", true},
		{"all", "", true},
	}
	for _, tc := range cases {
		got, err := parseTargetOS(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseTargetOS(%q) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("parseTargetOS(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
