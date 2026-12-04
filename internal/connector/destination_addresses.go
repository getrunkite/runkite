package connector

import "net/netip"

var destinationPrivateRanges = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7"),
}

// Conservatively exclude special-purpose and transition address space. A few
// IANA public anycast exceptions are deliberately outside this first profile.
var destinationDeniedIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"),
}
var destinationDeniedIPv6 = []netip.Prefix{
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var destinationPublicIPv6 = netip.MustParsePrefix("2000::/3")
var destinationMetadataIPv6 = netip.MustParseAddr("fd00:ec2::254")

func (p *compiledDestinationPolicy) addressAllowed(address netip.Addr) bool {
	if !address.IsValid() || address.Zone() != "" {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address == destinationMetadataIPv6 {
		return false
	}
	if address.IsPrivate() {
		for _, prefix := range p.private {
			if prefix.Contains(address) {
				return true
			}
		}
		return false
	}
	if address.Is4() {
		for _, prefix := range destinationDeniedIPv4 {
			if prefix.Contains(address) {
				return false
			}
		}
		return true
	}
	if !destinationPublicIPv6.Contains(address) {
		return false
	}
	for _, prefix := range destinationDeniedIPv6 {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}
