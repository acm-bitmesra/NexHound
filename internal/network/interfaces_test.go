package network

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
)

type stubInterfaceSource struct {
	ifaces    []net.Interface
	listErr   error
	addrsByID map[int][]net.Addr
	errByID   map[int]error
}

func (s stubInterfaceSource) Interfaces() ([]net.Interface, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.ifaces, nil
}

func (s stubInterfaceSource) Addrs(iface net.Interface) ([]net.Addr, error) {
	if err, ok := s.errByID[iface.Index]; ok {
		return nil, err
	}
	return s.addrsByID[iface.Index], nil
}

type customAddr struct {
	network string
	value   string
}

func (a customAddr) Network() string { return a.network }
func (a customAddr) String() string  { return a.value }

func mustIPNet(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatalf("net.ParseCIDR(%q): %v", cidr, err)
	}
	ipNet.IP = ip
	return ipNet
}

func TestInspectInterfacesWithSourceDeterministicOrderingAndClassification(t *testing.T) {
	source := stubInterfaceSource{
		ifaces: []net.Interface{
			{
				Index: 3,
				Name:  "wlan0",
				Flags: net.FlagBroadcast | net.FlagMulticast,
			},
			{
				Index: 1,
				Name:  "lo",
				Flags: net.FlagUp | net.FlagLoopback | net.FlagRunning,
			},
			{
				Index: 2,
				Name:  "eth0",
				Flags: net.FlagUp | net.FlagBroadcast | net.FlagMulticast | net.FlagRunning,
			},
			{
				Index: 4,
				Name:  "dummy0",
				Flags: 0,
			},
		},
		addrsByID: map[int][]net.Addr{
			1: {
				mustIPNet(t, "::1/128"),
				mustIPNet(t, "127.0.0.1/8"),
			},
			2: {
				mustIPNet(t, "fe80::1/64"),
				mustIPNet(t, "198.51.100.20/24"),
				mustIPNet(t, "2001:db8::10/64"),
				mustIPNet(t, "192.0.2.10/24"),
			},
			3: {
				mustIPNet(t, "203.0.113.5/24"),
			},
			4: nil,
		},
	}

	got, err := InspectInterfacesWithSource(source)
	if err != nil {
		t.Fatalf("InspectInterfacesWithSource returned error: %v", err)
	}

	if len(got) != 4 {
		t.Fatalf("expected 4 interfaces, got %d", len(got))
	}

	wantOrder := []string{"dummy0", "eth0", "lo", "wlan0"}
	for i, wantName := range wantOrder {
		if got[i].Name != wantName {
			t.Fatalf("got[%d].Name = %q, want %q", i, got[i].Name, wantName)
		}
	}

	// dummy0: down, no flags, no addresses
	dummy := got[0]
	if dummy.Up {
		t.Errorf("dummy0.Up = true, want false")
	}
	if len(dummy.Flags) != 0 {
		t.Errorf("dummy0.Flags = %v, want empty", dummy.Flags)
	}
	if dummy.Addresses == nil || len(dummy.Addresses) != 0 {
		t.Errorf("dummy0.Addresses = %#v, want non-nil empty slice", dummy.Addresses)
	}

	// eth0: up, IPv4 sorted before IPv6 and lexicographically within each family
	eth0 := got[1]
	if !eth0.Up {
		t.Errorf("eth0.Up = false, want true")
	}
	wantEth0Addrs := []InterfaceAddress{
		{Family: FamilyIPv4, Address: "192.0.2.10/24"},
		{Family: FamilyIPv4, Address: "198.51.100.20/24"},
		{Family: FamilyIPv6, Address: "2001:db8::10/64"},
		{Family: FamilyIPv6, Address: "fe80::1/64"},
	}
	if len(eth0.Addresses) != len(wantEth0Addrs) {
		t.Fatalf("eth0.Addresses len = %d, want %d (%v)", len(eth0.Addresses), len(wantEth0Addrs), eth0.Addresses)
	}
	for i, want := range wantEth0Addrs {
		if eth0.Addresses[i] != want {
			t.Errorf("eth0.Addresses[%d] = %+v, want %+v", i, eth0.Addresses[i], want)
		}
	}

	// lo: loopback flags and addresses
	lo := got[2]
	if strings.Join(lo.Flags, ",") != "up,running,loopback" {
		t.Errorf("lo.Flags = %v, want [up running loopback]", lo.Flags)
	}
	if len(lo.Addresses) != 2 || lo.Addresses[0].Family != FamilyIPv4 || lo.Addresses[1].Family != FamilyIPv6 {
		t.Errorf("lo.Addresses = %+v, want IPv4 then IPv6", lo.Addresses)
	}

	// wlan0: down interface retaining assigned address and broadcast/multicast flags
	wlan0 := got[3]
	if wlan0.Up {
		t.Errorf("wlan0.Up = true, want false")
	}
	if strings.Join(wlan0.Flags, ",") != "broadcast,multicast" {
		t.Errorf("wlan0.Flags = %v, want [broadcast multicast]", wlan0.Flags)
	}
}

func TestInspectInterfacesWithSourceTieBreaksByIndex(t *testing.T) {
	source := stubInterfaceSource{
		ifaces: []net.Interface{
			{Index: 5, Name: "dup"},
			{Index: 2, Name: "dup"},
			{Index: 1, Name: ""},
		},
	}

	got, err := InspectInterfacesWithSource(source)
	if err != nil {
		t.Fatalf("InspectInterfacesWithSource returned error: %v", err)
	}

	if got[0].Name != "dup" || got[0].Index != 2 {
		t.Errorf("got[0] = %+v, want dup index 2", got[0])
	}
	if got[1].Name != "dup" || got[1].Index != 5 {
		t.Errorf("got[1] = %+v, want dup index 5", got[1])
	}
	if got[2].Name != "unknown" {
		t.Errorf("got[2].Name = %q, want unknown", got[2].Name)
	}
}

func TestInspectInterfacesWithSourcePerInterfaceErrorResilience(t *testing.T) {
	source := stubInterfaceSource{
		ifaces: []net.Interface{
			{
				Index: 1,
				Name:  "lo",
				Flags: net.FlagUp | net.FlagLoopback,
			},
			{
				Index: 2,
				Name:  "tun0",
				Flags: net.FlagUp | net.FlagPointToPoint,
			},
		},
		addrsByID: map[int][]net.Addr{
			1: {mustIPNet(t, "127.0.0.1/8")},
		},
		errByID: map[int]error{
			2: errors.New("netlink permission error"),
		},
	}

	got, err := InspectInterfacesWithSource(source)
	if err != nil {
		t.Fatalf("expected nil error when a single interface fails, got %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 interfaces, got %d", len(got))
	}

	if got[0].Name != "lo" || got[0].Error != "" || len(got[0].Addresses) != 1 {
		t.Errorf("unexpected lo result: %+v", got[0])
	}
	if got[1].Name != "tun0" || !strings.Contains(got[1].Error, "netlink permission error") {
		t.Errorf("unexpected tun0 result: %+v", got[1])
	}

	var out bytes.Buffer
	PrintInterfaces(&out, got)
	rendered := out.String()
	for _, want := range []string{
		"addresses do not prove Internet reachability",
		"Interface: lo",
		"IPv4: 127.0.0.1/8",
		"Interface: tun0",
		"Flags: up, pointtopoint",
		"Addresses: error reading addresses: netlink permission error",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered output missing %q:\n%s", want, rendered)
		}
	}
}

func TestInspectInterfacesWithSourceListError(t *testing.T) {
	source := stubInterfaceSource{
		listErr: errors.New("interface enumeration failed"),
	}

	_, err := InspectInterfacesWithSource(source)
	if err == nil {
		t.Fatal("expected error when Interfaces() fails")
	}
	if !strings.Contains(err.Error(), "interface enumeration failed") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestClassifyAddrEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		addr     net.Addr
		wantOK   bool
		wantFam  AddressFamily
		wantText string
	}{
		{
			name:   "nil interface",
			addr:   nil,
			wantOK: false,
		},
		{
			name:   "nil ipnet pointer",
			addr:   (*net.IPNet)(nil),
			wantOK: false,
		},
		{
			name:   "empty ipnet IP",
			addr:   &net.IPNet{},
			wantOK: false,
		},
		{
			name:     "ipnet without mask falls back to IP string",
			addr:     &net.IPNet{IP: net.ParseIP("192.0.2.42")},
			wantOK:   true,
			wantFam:  FamilyIPv4,
			wantText: "192.0.2.42",
		},
		{
			name:     "ipv4-mapped ipv6 in ipnet classified as ipv4",
			addr:     &net.IPNet{IP: net.ParseIP("::ffff:192.0.2.42"), Mask: net.CIDRMask(24, 32)},
			wantOK:   true,
			wantFam:  FamilyIPv4,
			wantText: "192.0.2.42/24",
		},
		{
			name:     "ipaddr with ipv6 zone",
			addr:     &net.IPAddr{IP: net.ParseIP("fe80::1"), Zone: "eth0"},
			wantOK:   true,
			wantFam:  FamilyIPv6,
			wantText: "fe80::1%eth0",
		},
		{
			name:   "nil ipaddr pointer",
			addr:   (*net.IPAddr)(nil),
			wantOK: false,
		},
		{
			name:     "custom ipv4 cidr string",
			addr:     customAddr{network: "ip+net", value: "198.51.100.1/24"},
			wantOK:   true,
			wantFam:  FamilyIPv4,
			wantText: "198.51.100.1/24",
		},
		{
			name:     "custom ipv6 string with zone",
			addr:     customAddr{network: "ip", value: "fe80::2%eth0"},
			wantOK:   true,
			wantFam:  FamilyIPv6,
			wantText: "fe80::2%eth0",
		},
		{
			name:     "custom unknown string",
			addr:     customAddr{network: "raw", value: "link-layer-entry"},
			wantOK:   true,
			wantFam:  FamilyUnknown,
			wantText: "link-layer-entry",
		},
		{
			name:   "custom empty string skipped",
			addr:   customAddr{network: "raw", value: "   "},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := classifyAddr(tc.addr)
			if ok != tc.wantOK {
				t.Fatalf("classifyAddr ok = %v, want %v (got=%+v)", ok, tc.wantOK, got)
			}
			if !ok {
				return
			}
			if got.Family != tc.wantFam {
				t.Errorf("Family = %q, want %q", got.Family, tc.wantFam)
			}
			if got.Address != tc.wantText {
				t.Errorf("Address = %q, want %q", got.Address, tc.wantText)
			}
		})
	}
}

func TestPrintInterfacesFormattingAndEmpty(t *testing.T) {
	var emptyOut bytes.Buffer
	PrintInterfaces(&emptyOut, nil)
	if !strings.Contains(emptyOut.String(), "No network interfaces found.") {
		t.Errorf("expected empty message, got:\n%s", emptyOut.String())
	}
	if !strings.Contains(emptyOut.String(), "do not prove Internet reachability") {
		t.Errorf("expected reachability caveat in header, got:\n%s", emptyOut.String())
	}

	var out bytes.Buffer
	PrintInterfaces(&out, []InterfaceInfo{
		{
			Name:  "",
			Up:    false,
			Flags: []string{},
			Addresses: []InterfaceAddress{
				{Family: FamilyUnknown, Address: "custom-addr"},
			},
		},
	})
	rendered := out.String()
	for _, want := range []string{
		"Interface: unknown",
		"  State: down",
		"  Flags: none",
		"    Unknown: custom-addr",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered output missing %q:\n%s", want, rendered)
		}
	}
}

func TestInterfaceInfoJSONStability(t *testing.T) {
	info := InterfaceInfo{
		Name:      "dummy0",
		Index:     4,
		Up:        false,
		Flags:     []string{},
		Addresses: []InterfaceAddress{},
	}

	encoded, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	text := string(encoded)
	if strings.Contains(text, "null") {
		t.Fatalf("expected non-null empty arrays in JSON representation: %s", text)
	}
	for _, want := range []string{`"name":"dummy0"`, `"index":4`, `"up":false`, `"flags":[]`, `"addresses":[]`} {
		if !strings.Contains(text, want) {
			t.Errorf("JSON missing %s: %s", want, text)
		}
	}
}

func TestInspectInterfacesLiveLocal(t *testing.T) {
	ifaces, err := InspectInterfaces()
	if err != nil {
		t.Fatalf("InspectInterfaces() failed: %v", err)
	}
	for _, iface := range ifaces {
		if iface.Name == "" {
			t.Errorf("interface %+v has empty Name", iface)
		}
	}
}
