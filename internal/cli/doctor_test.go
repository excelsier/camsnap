package cli

import (
	"bytes"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/steipete/camsnap/internal/config"
)

func TestDoctorDialsBuildURLHost(t *testing.T) {
	t.Run("bracketed ipv6", func(t *testing.T) {
		port := listenLocal(t, "tcp", "[::1]:0")
		n, err := strconv.Atoi(port)
		if err != nil {
			t.Fatal(err)
		}
		out := runDoctor(t, config.Camera{Name: "v6", Host: "[::1]", Port: n})
		want := "reachable at [::1]:" + port
		if !strings.Contains(out, want) {
			t.Fatalf("output = %q, want %q", out, want)
		}
	})

	t.Run("host already has port", func(t *testing.T) {
		port := listenLocal(t, "tcp", "127.0.0.1:0")
		out := runDoctor(t, config.Camera{Name: "ported", Host: "127.0.0.1:" + port, Port: 554})
		want := "reachable at 127.0.0.1:" + port
		if !strings.Contains(out, want) {
			t.Fatalf("output = %q, want %q", out, want)
		}
	})

	t.Run("plain host", func(t *testing.T) {
		port := listenLocal(t, "tcp", "127.0.0.1:0")
		n, err := strconv.Atoi(port)
		if err != nil {
			t.Fatal(err)
		}
		out := runDoctor(t, config.Camera{Name: "plain", Host: "127.0.0.1", Port: n})
		want := "reachable at 127.0.0.1:" + port
		if !strings.Contains(out, want) {
			t.Fatalf("output = %q, want %q", out, want)
		}
	})
}

func listenLocal(t *testing.T, network, address string) string {
	t.Helper()
	ln, err := net.Listen(network, address)
	if err != nil {
		t.Skipf("listen %s %s: %v", network, address, err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestMissingLocalDeviceHint(t *testing.T) {
	cam := config.Camera{Name: "desk", Protocol: "local", Device: "0x204000002e1a4c06", LocalBackend: "native"}
	t.Run("unique suffix", func(t *testing.T) {
		devices := []localDevice{{ID: "0x224000002e1a4c06", Name: "Insta360 Link 2 Pro"}}
		got := missingLocalDeviceHint(cam, devices)
		for _, want := range []string{
			"Likely match: Insta360 Link 2 Pro (0x224000002e1a4c06)",
			`camsnap add --name "desk" --protocol local --device 0x224000002e1a4c06 --local-backend native`,
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("hint %q missing %q", got, want)
			}
		}
	})
	t.Run("ambiguous suffix", func(t *testing.T) {
		devices := []localDevice{
			{ID: "0x224000002e1a4c06", Name: "Insta360 Link 2 Pro"},
			{ID: "0x244000002e1a4c06", Name: "Insta360 Link 2 Pro Spare"},
		}
		got := missingLocalDeviceHint(cam, devices)
		for _, want := range []string{
			"ambiguous",
			"Insta360 Link 2 Pro (0x224000002e1a4c06)",
			"Insta360 Link 2 Pro Spare (0x244000002e1a4c06)",
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("hint %q missing %q", got, want)
			}
		}
		if strings.Contains(got, "Update with:") {
			t.Fatalf("ambiguous hint should not suggest a rewrite: %q", got)
		}
	})
	t.Run("no match", func(t *testing.T) {
		devices := []localDevice{{ID: "0x224000002e1a4c06", Name: "Insta360 Link 2 Pro"}}
		missing := cam
		missing.Device = "0x20400000deadbeef"
		if got := missingLocalDeviceHint(missing, devices); got != "" {
			t.Fatalf("hint = %q, want empty", got)
		}
	})
	t.Run("v4l2 paths are not USB unique IDs", func(t *testing.T) {
		devices := []localDevice{{ID: "/dev/video0", Name: "USB Camera"}}
		if got := missingLocalDeviceHint(cam, devices); got != "" {
			t.Fatalf("hint = %q, want empty", got)
		}
	})
}

func runDoctor(t *testing.T, cam config.Camera) string {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := config.Save(cfgPath, config.Config{Cameras: []config.Camera{cam}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	root := NewRootCommand("test")
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"--config", cfgPath, "doctor", "--timeout", "200ms"})
	if err := root.Execute(); err != nil {
		t.Fatalf("doctor: %v\n%s", err, out.String())
	}
	return out.String()
}
