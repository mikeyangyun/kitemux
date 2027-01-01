package main

import (
	"net/netip"
	"testing"
)

func TestSelectLAN(t *testing.T) {
	address := func(device, cidr string) lanAddress {
		return lanAddress{device, netip.MustParsePrefix(cidr)}
	}
	wifi := address("en0", "192.168.1.55/24")
	ignored := []lanAddress{
		address("lo0", "127.0.0.1/8"), address("en1", "203.0.113.42/24"),
		address("wlan0", "169.254.2.3/16"), address("en2", "fd00::5/64"),
		address("eth0", "10.0.0.1/32"), address("utun3", "10.0.1.10/24"),
		address("bridge9", "172.17.0.1/16"),
	}
	if _, err := selectLAN(ignored, ""); err == nil {
		t.Fatal("selected an ambiguous or unusable adapter")
	}
	one := append(ignored, wifi)
	if selected, err := selectLAN(one, ""); err != nil || selected != wifi.prefix {
		t.Fatalf("automatic choice: %v, %v", selected, err)
	}
	two := append(one, address("wlan0", "10.24.5.48/24"))
	if _, err := selectLAN(two, ""); err == nil {
		t.Fatal("picked an arbitrary network")
	}
	if selected, err := selectLAN(two, "192.168.1.55"); err != nil || selected != wifi.prefix {
		t.Fatalf("explicit choice: %v, %v", selected, err)
	}
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "203.0.113.42", "fd00::5", "192.168.1.56", "example.org"} {
		if _, err := selectLAN(two, ip); err == nil {
			t.Fatalf("accepted %q", ip)
		}
	}
}
