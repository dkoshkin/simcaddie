// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const (
	defaultPort = "9770"
	// DefaultAddr is where Pureplay is when it runs on this computer.
	DefaultAddr = "127.0.0.1:" + defaultPort
)

var hostName = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// Address turns what the player typed into host:port. Nothing means DefaultAddr.
func Address(text string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(text))
	if host == "" {
		return DefaultAddr, nil
	}
	if strings.Contains(host, "/") {
		return "", errors.New("enter only the address, without http:// or a slash")
	}
	if strings.Count(host, ":") > 1 {
		return "", errors.New("Pureplay needs an IPv4 address, such as 192.168.1.50") //nolint:staticcheck // A name.
	}
	host, port, found := strings.Cut(host, ":")
	if !found {
		port = defaultPort
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", errors.New("the port has to be a number from 1 to 65535")
	}
	if host == "localhost" {
		host = "127.0.0.1" // Pureplay does not listen on IPv6, which localhost can also mean
	}
	ip, err := netip.ParseAddr(host)
	isIP := err == nil && !ip.IsUnspecified()
	// A name of only digits and dots is an IP address with a mistake in it.
	if !isIP && (strings.Trim(host, "0123456789.") == "" || !hostName.MatchString(host)) {
		return "", fmt.Errorf("“%s” is not an IP address or a computer name", host)
	}
	return net.JoinHostPort(host, strconv.FormatUint(n, 10)), nil
}

// IsLocal is whether an address always means this computer.
func IsLocal(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && net.ParseIP(host).IsLoopback()
}

// ShortAddress is an address as the player would type it.
func ShortAddress(addr string) string { return strings.TrimSuffix(addr, ":"+defaultPort) }
