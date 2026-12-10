package sysinfo

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
)

func gpuName() string {
	switch runtime.GOOS {
	case "darwin":
		return MacGPUs(run("system_profiler", "SPDisplaysDataType", "-json"))
	case "linux":
		if names := LinuxGPUs(run("lspci", "-mm")); names != "" {
			return names
		}
		// Minimal installations may not ship pciutils; retain PCI identifiers.
		devices, _ := filepath.Glob("/sys/bus/pci/devices/*")
		var names []string
		for _, device := range devices {
			if !strings.HasPrefix(strings.TrimSpace(readFile(filepath.Join(device, "class"))), "0x03") {
				continue
			}
			vendor := strings.TrimPrefix(strings.TrimSpace(readFile(filepath.Join(device, "vendor"))), "0x")
			model := strings.TrimPrefix(strings.TrimSpace(readFile(filepath.Join(device, "device"))), "0x")
			if vendor != "" && model != "" {
				names = append(names, "PCI "+vendor+":"+model)
			}
		}
		return gpuList(names)
	case "windows":
		// A fixed query: no script or chat input is passed to PowerShell.
		return WindowsGPUs(run("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
			"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Get-CimInstance Win32_VideoController | Select-Object -ExpandProperty Name | ConvertTo-Json -Compress"))
	}
	return ""
}

func gpuList(names []string) string {
	seen := map[string]bool{}
	var result []string
	for _, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		if name != "" && !seen[name] {
			seen[name] = true
			result = append(result, name)
		}
	}
	return strings.Join(result, ", ")
}

// MacGPUs reads only chipset names, excluding monitor and machine identifiers.
func MacGPUs(s string) string {
	var data struct {
		Displays []struct {
			Model string `json:"sppci_model"`
		} `json:"SPDisplaysDataType"`
	}
	if json.Unmarshal([]byte(s), &data) != nil {
		return ""
	}
	var names []string
	for _, gpu := range data.Displays {
		names = append(names, gpu.Model)
	}
	return gpuList(names)
}

// LinuxGPUs reads the quoted class, vendor and device from lspci -mm.
func LinuxGPUs(s string) string {
	var names []string
	for _, line := range strings.Split(s, "\n") {
		fields := strings.Split(line, `"`)
		if len(fields) < 6 {
			continue
		}
		switch fields[1] {
		case "VGA compatible controller", "3D controller", "Display controller":
			names = append(names, fields[3]+" "+fields[5])
		}
	}
	return gpuList(names)
}

// WindowsGPUs accepts either one name or the array produced for multiple GPUs.
func WindowsGPUs(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "\ufeff")
	var names []string
	if json.Unmarshal([]byte(s), &names) != nil {
		var name string
		if json.Unmarshal([]byte(s), &name) != nil {
			return ""
		}
		names = []string{name}
	}
	return gpuList(names)
}
