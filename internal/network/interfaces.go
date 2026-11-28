// Package network provides read-only local network interface inspection utilities.
package network

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"strings"
)

// AddressFamily identifies the IP address family of an interface address.
type AddressFamily string

const (
	FamilyIPv4    AddressFamily = "ipv4"
	FamilyIPv6    AddressFamily = "ipv6"
	FamilyUnknown AddressFamily = "unknown"
)

// InterfaceAddress describes a single address assigned to a network interface.
type InterfaceAddress struct {
	Family  AddressFamily `json:"family"`
	Address string        `json:"address"`
}

// InterfaceInfo describes a local network interface, its operational state/flags,
// and its assigned addresses.
type InterfaceInfo struct {
	Name      string             `json:"name"`
	Index     int                `json:"index"`
	Up        bool               `json:"up"`
	Flags     []string           `json:"flags"`
	Addresses []InterfaceAddress `json:"addresses"`
	Error     string             `json:"error,omitempty"`
}

// InterfaceSource abstracts OS network interface enumeration for deterministic testing.
type InterfaceSource interface {
	Interfaces() ([]net.Interface, error)
	Addrs(iface net.Interface) ([]net.Addr, error)
}

// SystemInterfaceSource reads interface metadata from the local OS via Go's net package.
type SystemInterfaceSource struct{}

// Interfaces returns all local network interfaces.
func (SystemInterfaceSource) Interfaces() ([]net.Interface, error) {
	return net.Interfaces()
}

// Addrs returns the addresses assigned to iface.
func (SystemInterfaceSource) Addrs(iface net.Interface) ([]net.Addr, error) {
	return iface.Addrs()
}

var knownFlags = []struct {
	flag net.Flags
	name string
}{
	{net.FlagUp, "up"},
	{net.FlagRunning, "running"},
	{net.FlagLoopback, "loopback"},
	{net.FlagBroadcast, "broadcast"},
	{net.FlagPointToPoint, "pointtopoint"},
	{net.FlagMulticast, "multicast"},
}

// InspectInterfaces inspects local network interfaces without elevated privileges.
func InspectInterfaces() ([]InterfaceInfo, error) {
	return InspectInterfacesWithSource(SystemInterfaceSource{})
}

// InspectInterfacesWithSource inspects network interfaces using the provided source.
// Individual interface address lookup errors are recorded on the affected interface
// rather than aborting inspection of the remaining interfaces.
func InspectInterfacesWithSource(source InterfaceSource) ([]InterfaceInfo, error) {
	if source == nil {
		source = SystemInterfaceSource{}
	}

	ifaces, err := source.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list network interfaces: %w", err)
	}

	results := make([]InterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		name := strings.TrimSpace(iface.Name)
		if name == "" {
			name = "unknown"
		}

		info := InterfaceInfo{
			Name:      name,
			Index:     iface.Index,
			Up:        iface.Flags&net.FlagUp != 0,
			Flags:     formatFlags(iface.Flags),
			Addresses: []InterfaceAddress{},
		}

		rawAddrs, addrErr := source.Addrs(iface)
		if addrErr != nil {
			info.Error = addrErr.Error()
		} else {
			for _, rawAddr := range rawAddrs {
				if addr, ok := classifyAddr(rawAddr); ok {
					info.Addresses = append(info.Addresses, addr)
				}
			}
			sortAddresses(info.Addresses)
		}

		results = append(results, info)
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Name != results[j].Name {
			return results[i].Name < results[j].Name
		}
		return results[i].Index < results[j].Index
	})

	return results, nil
}

// PrintInterfaces writes a deterministic, human-readable summary of network interfaces.
func PrintInterfaces(w io.Writer, interfaces []InterfaceInfo) {
	fmt.Fprintln(w, "Network interfaces (local, read-only; addresses do not prove Internet reachability)")
	if len(interfaces) == 0 {
		fmt.Fprintln(w, "No network interfaces found.")
		return
	}

	for _, iface := range interfaces {
		name := iface.Name
		if name == "" {
			name = "unknown"
		}
		state := "down"
		if iface.Up {
			state = "up"
		}
		flags := "none"
		if len(iface.Flags) > 0 {
			flags = strings.Join(iface.Flags, ", ")
		}

		fmt.Fprintf(w, "Interface: %s\n", name)
		fmt.Fprintf(w, "  State: %s\n", state)
		fmt.Fprintf(w, "  Flags: %s\n", flags)
		if iface.Error != "" {
			fmt.Fprintf(w, "  Addresses: error reading addresses: %s\n", iface.Error)
			continue
		}
		if len(iface.Addresses) == 0 {
			fmt.Fprintln(w, "  Addresses: none")
			continue
		}
		fmt.Fprintln(w, "  Addresses:")
		for _, addr := range iface.Addresses {
			fmt.Fprintf(w, "    %s: %s\n", familyLabel(addr.Family), addr.Address)
		}
	}
}

func formatFlags(flags net.Flags) []string {
	out := make([]string, 0, len(knownFlags))
	for _, entry := range knownFlags {
		if flags&entry.flag != 0 {
			out = append(out, entry.name)
		}
	}
	return out
}

func classifyAddr(addr net.Addr) (InterfaceAddress, bool) {
	if addr == nil {
		return InterfaceAddress{}, false
	}

	switch v := addr.(type) {
	case *net.IPNet:
		if v == nil || len(v.IP) == 0 {
			return InterfaceAddress{}, false
		}
		text := v.String()
		if v.Mask == nil || text == "<nil>" {
			text = v.IP.String()
		}
		return InterfaceAddress{
			Family:  classifyIP(v.IP),
			Address: text,
		}, true
	case *net.IPAddr:
		if v == nil || len(v.IP) == 0 {
			return InterfaceAddress{}, false
		}
		return InterfaceAddress{
			Family:  classifyIP(v.IP),
			Address: v.String(),
		}, true
	default:
		text := strings.TrimSpace(addr.String())
		if text == "" || text == "<nil>" {
			return InterfaceAddress{}, false
		}
		return InterfaceAddress{
			Family:  classifyAddressString(text),
			Address: text,
		}, true
	}
}

func classifyIP(ip net.IP) AddressFamily {
	if ip.To4() != nil {
		return FamilyIPv4
	}
	if ip.To16() != nil {
		return FamilyIPv6
	}
	return FamilyUnknown
}

func classifyAddressString(value string) AddressFamily {
	if prefix, err := netip.ParsePrefix(value); err == nil {
		return classifyNetipAddr(prefix.Addr())
	}
	if addr, err := netip.ParseAddr(value); err == nil {
		return classifyNetipAddr(addr)
	}
	return FamilyUnknown
}

func classifyNetipAddr(addr netip.Addr) AddressFamily {
	if addr.Is4() || addr.Is4In6() {
		return FamilyIPv4
	}
	if addr.Is6() {
		return FamilyIPv6
	}
	return FamilyUnknown
}

func sortAddresses(addrs []InterfaceAddress) {
	sort.SliceStable(addrs, func(i, j int) bool {
		ri, rj := familyRank(addrs[i].Family), familyRank(addrs[j].Family)
		if ri != rj {
			return ri < rj
		}
		return addrs[i].Address < addrs[j].Address
	})
}

func familyRank(family AddressFamily) int {
	switch family {
	case FamilyIPv4:
		return 0
	case FamilyIPv6:
		return 1
	default:
		return 2
	}
}

func familyLabel(family AddressFamily) string {
	switch family {
	case FamilyIPv4:
		return "IPv4"
	case FamilyIPv6:
		return "IPv6"
	default:
		return "Unknown"
	}
}
