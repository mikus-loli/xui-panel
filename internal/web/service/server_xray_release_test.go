package service

import "testing"

func TestXrayReleaseArchiveName(t *testing.T) {
	cases := []struct {
		goos, goarch, goarm string
		want                string
	}{
		{"linux", "amd64", "", "Xray-linux-64.zip"},
		{"linux", "arm64", "", "Xray-linux-arm64-v8a.zip"},
		{"linux", "386", "", "Xray-linux-32.zip"},
		{"linux", "s390x", "", "Xray-linux-s390x.zip"},
		{"linux", "arm", "", "Xray-linux-arm32-v7a.zip"},
		{"linux", "arm", "7", "Xray-linux-arm32-v7a.zip"},
		{"linux", "arm", "6", "Xray-linux-arm32-v6.zip"},
		{"linux", "arm", "5", "Xray-linux-arm32-v5.zip"},
		{"darwin", "arm64", "", "Xray-macos-arm64-v8a.zip"},
		{"windows", "386", "", "Xray-windows-32.zip"},
		{"windows", "amd64", "", "Xray-windows-64.zip"},
	}
	for _, tc := range cases {
		if got := xrayReleaseArchiveName(tc.goos, tc.goarch, tc.goarm); got != tc.want {
			t.Errorf("xrayReleaseArchiveName(%s,%s,%s) = %q, want %q", tc.goos, tc.goarch, tc.goarm, got, tc.want)
		}
	}
}

func TestXrayUpdateTargetUsesPlatformBinaryName(t *testing.T) {
	cases := []struct {
		goos, goarch, goarm string
		wantZip, wantTarget string
	}{
		{"linux", "arm", "6", "xray", "xray-linux-arm32-v6"},
		{"windows", "386", "", "xray.exe", "xray-windows-386.exe"},
		{"windows", "amd64", "", "xray.exe", "xray-windows-amd64.exe"},
		{"windows", "arm64", "", "xray.exe", "xray-windows-arm64.exe"},
	}
	for _, tc := range cases {
		zip, target := xrayUpdateTarget(tc.goos, tc.goarch, tc.goarm)
		if zip != tc.wantZip || target != tc.wantTarget {
			t.Errorf("xrayUpdateTarget(%s,%s,%s) = (%q,%q), want (%q,%q)", tc.goos, tc.goarch, tc.goarm, zip, target, tc.wantZip, tc.wantTarget)
		}
	}
}
