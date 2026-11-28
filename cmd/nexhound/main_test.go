package main

import (
	"bytes"
	"errors"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/acm-bitmesra/NexHound/internal/network"
)

func TestRunHelp(t *testing.T) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := run([]string{"help"})
	_ = w.Close()
	os.Stdout = old

	var b strings.Builder
	buf := make([]byte, 1024)
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			b.Write(buf[:n])
		}
		if readErr != nil {
			break
		}
	}
	_ = r.Close()
	if runErr != nil {
		t.Fatalf("run(help) returned error: %v", runErr)
	}
	if !strings.Contains(b.String(), "Usage:") {
		t.Fatalf("help output missing Usage: %q", b.String())
	}
}

func TestRunUnknownCommand(t *testing.T) {
	err := run([]string{"not-a-command"})
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionString(t *testing.T) {
	if version == "" {
		t.Fatal("version must not be empty")
	}
}

func TestRunSystemInfo(t *testing.T) {
	var out bytes.Buffer
	if err := runWithOutput([]string{"system", "info"}, &out); err != nil {
		t.Fatalf("run(system info) returned error: %v", err)
	}
	for _, want := range []string{runtime.GOOS, runtime.GOARCH, runtime.Version(), "Logical CPUs:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("system info output missing %q: %s", want, out.String())
		}
	}
}

func TestPrintSystemInfoMissingValues(t *testing.T) {
	var out bytes.Buffer
	printSystemInfo(&out, systemInfo{})
	for _, want := range []string{
		"Operating system: unknown",
		"Architecture: unknown",
		"Go runtime: unknown",
		"Logical CPUs: unknown",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("system info output missing fallback %q: %s", want, out.String())
		}
	}
}

func TestRunSystemInfoRejectsUnexpectedSubcommand(t *testing.T) {
	if err := runWithOutput([]string{"system", "unknown"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for unknown system subcommand")
	}
}

func TestRunHelpDocumentsNetworkInterfaces(t *testing.T) {
	var out bytes.Buffer
	if err := runWithOutput([]string{"help"}, &out); err != nil {
		t.Fatalf("runWithOutput(help) returned error: %v", err)
	}
	for _, want := range []string{"network interfaces", "does not prove Internet reachability"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help output missing %q: %s", want, out.String())
		}
	}
}

func TestRunNetworkInterfaces(t *testing.T) {
	var out bytes.Buffer
	if err := runWithOutput([]string{"network", "interfaces"}, &out); err != nil {
		t.Fatalf("runWithOutput(network interfaces) returned error: %v", err)
	}
	if !strings.Contains(out.String(), "Network interfaces (local, read-only; addresses do not prove Internet reachability)") {
		t.Errorf("network interfaces output missing expected header:\n%s", out.String())
	}
}

func TestRunNetworkCommandRejectsUnexpectedSubcommands(t *testing.T) {
	cases := [][]string{
		{"network"},
		{"network", "unknown"},
		{"network", "interfaces", "extra"},
	}
	for _, args := range cases {
		if err := runWithOutput(args, &bytes.Buffer{}); err == nil {
			t.Errorf("expected error for args %v", args)
		}
	}
}

type failingInterfaceSource struct {
	err error
}

func (f failingInterfaceSource) Interfaces() ([]net.Interface, error) {
	return nil, f.err
}

func (f failingInterfaceSource) Addrs(net.Interface) ([]net.Addr, error) {
	return nil, nil
}

func TestRunNetworkInterfacesPropagatesEnumerationError(t *testing.T) {
	err := runNetworkInterfaces(&bytes.Buffer{}, failingInterfaceSource{err: errors.New("enumeration failed")})
	if err == nil {
		t.Fatal("expected error when interface enumeration fails")
	}
	if !strings.Contains(err.Error(), "enumeration failed") {
		t.Fatalf("unexpected error: %v", err)
	}
}

var _ network.InterfaceSource = failingInterfaceSource{}
