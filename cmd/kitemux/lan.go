package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

type lanAddress struct {
	device string
	prefix netip.Prefix
}

// Bind one private address, never a wildcard. Skip loopback, inactive links
// and point-to-point tunnels even if they have private addresses.
func discoverLAN(requested string) (netip.Prefix, error) {
	links, err := net.Interfaces()
	if err != nil {
		return netip.Prefix{}, err
	}
	var candidates []lanAddress
	for _, link := range links {
		if link.Flags&net.FlagUp == 0 || link.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := link.Addrs()
		if err != nil {
			return netip.Prefix{}, err
		}
		for _, addr := range addrs {
			if prefix, err := netip.ParsePrefix(addr.String()); err == nil {
				candidates = append(candidates, lanAddress{link.Name, prefix})
			}
		}
	}
	return selectLAN(candidates, requested)
}

func selectLAN(addresses []lanAddress, requested string) (netip.Prefix, error) {
	var selected netip.Prefix
	var choices []string
	for _, a := range addresses {
		ip := a.prefix.Addr()
		if !ip.Is4() || !ip.IsPrivate() || a.prefix.Bits() < 8 || a.prefix.Bits() > 30 {
			continue
		}
		if requested != "" {
			if ip.String() == requested {
				return a.prefix, nil
			}
			continue
		}
		// Prefer conventional Ethernet and WLAN adapters over VM bridges.
		if !strings.HasPrefix(a.device, "en") && !strings.HasPrefix(a.device, "eth") && !strings.HasPrefix(a.device, "wl") {
			continue
		}
		selected = a.prefix
		choices = append(choices, ip.String())
	}
	switch {
	case requested != "":
		return netip.Prefix{}, errors.New("--lan-ip must be a private IPv4 address assigned to an active LAN interface")
	case len(choices) == 0:
		return netip.Prefix{}, errors.New("no private LAN address found, connect to Wi-Fi or specify --lan-ip")
	case len(choices) > 1:
		return netip.Prefix{}, fmt.Errorf("multiple LAN addresses, use --lan-ip to select one of %s", strings.Join(choices, ", "))
	}
	return selected, nil
}
