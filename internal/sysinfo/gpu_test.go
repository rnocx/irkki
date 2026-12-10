package sysinfo

import "testing"

func TestGPUParsers(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"mac", MacGPUs(`{"SPDisplaysDataType":[{"sppci_model":"Apple M4","serial":"private"},{"sppci_model":"AMD Radeon Pro"}]}`), "Apple M4, AMD Radeon Pro"},
		{"linux", LinuxGPUs("00:02.0 \"VGA compatible controller\" \"Intel Corporation\" \"UHD Graphics\" -r01\n01:00.0 \"3D controller\" \"NVIDIA Corporation\" \"RTX 4060\"\n00:03.0 \"Audio device\" \"Intel\" \"Audio\""), "Intel Corporation UHD Graphics, NVIDIA Corporation RTX 4060"},
		{"windows one", WindowsGPUs(`"Intel UHD Graphics"`), "Intel UHD Graphics"},
		{"windows many", WindowsGPUs(` ["Intel UHD Graphics", "NVIDIA RTX 4060", "Intel UHD Graphics"] `), "Intel UHD Graphics, NVIDIA RTX 4060"},
		{"mac missing", MacGPUs(`{"SPDisplaysDataType":[]}`), ""},
		{"linux missing", LinuxGPUs(""), ""},
		{"windows missing", WindowsGPUs("null"), ""},
		{"malformed", MacGPUs("bad"), ""},
		{"bad windows", WindowsGPUs("bad"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}
