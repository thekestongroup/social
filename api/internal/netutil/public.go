// Package netutil holds shared network helpers such as SSRF-safe dialing.
package netutil

import (
	"errors"
	"net"
	"net/netip"
	"syscall"
)

var cgnatRange = netip.MustParsePrefix("100.64.0.0/10")

// PublicOnly blocks dialing loopback, private, link-local, CGNAT, or
// multicast addresses so user-supplied URLs and endpoints cannot probe internal
// services.
func PublicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return errors.New("address not allowed")
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsUnspecified() || addr.IsMulticast() || addr.IsInterfaceLocalMulticast() || cgnatRange.Contains(addr) {
		return errors.New("address not allowed")
	}
	return nil
}
