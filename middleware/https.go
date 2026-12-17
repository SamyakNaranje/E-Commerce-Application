package middleware

import (
	"errors"
	"net"
	"net/http"
	"net/netip"

	"github.com/gin-gonic/gin"
)

func RequireProductionHTTPS(trustedProxies []string) (gin.HandlerFunc, error) {
	networks := make([]netip.Prefix, 0, len(trustedProxies))
	for _, proxy := range trustedProxies {
		if address, err := netip.ParseAddr(proxy); err == nil && address.Zone() == "" {
			networks = append(networks, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(proxy)
		if err != nil || prefix.Bits() == 0 {
			return nil, errors.New("TRUSTED_PROXIES must contain specific IP addresses or CIDRs")
		}
		networks = append(networks, prefix.Masked())
	}

	return func(c *gin.Context) {
		request := c.Request
		secure := request.TLS != nil
		if !secure {
			peer, _, _ := net.SplitHostPort(request.RemoteAddr)
			address, _ := netip.ParseAddr(peer)
			forwarded := request.Header.Values("X-Forwarded-Proto")
			if address.IsValid() && len(forwarded) == 1 && forwarded[0] == "https" {
				for _, network := range networks {
					if network.Contains(address.Unmap()) || network.Contains(address) {
						secure = true
						break
					}
				}
			}
		}
		if !secure {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "HTTPS is required"})
			return
		}
		c.Header("Strict-Transport-Security", "max-age=31536000")
		c.Next()
	}, nil
}
