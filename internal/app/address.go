// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"
	"net"
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const lookUpWithin = 3 * time.Second

// setPureplay takes the address as the name.
func (a *App) setPureplay(x *action) error {
	if a.opts.PureplayAddr != "" {
		return errors.New("the address was set when simcaddie started")
	}
	addr, err := pureplay.Address(x.Name)
	if err != nil {
		return err
	}
	if addr == a.handler.addr {
		return nil
	}
	a.cfg.Pureplay = addr
	if addr == pureplay.DefaultAddr {
		a.cfg.Pureplay = ""
	}
	a.save()
	a.game = game{link: linkSearching}
	a.linkLost()
	a.useGame(addr)
	a.gameChanged.send()
	log.Printf("pureplay: now at %s", addr)
	return nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// onThisComputer is whether an address is one of this computer's own. It can be slow, so call it
// without holding the lock.
func onThisComputer(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if isLoopback(host) {
		return true
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		log.Printf("this computer's addresses: %v", err)
		return false
	}
	ctx, stop := context.WithTimeout(context.Background(), lookUpWithin)
	defer stop()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		log.Printf("pureplay: %v", err)
		return false
	}
	isElsewhere := func(ip net.IP) bool { return !ip.IsLoopback() && !hasIP(own, ip) }
	return len(ips) > 0 && !slices.ContainsFunc(ips, isElsewhere)
}

func hasIP(addrs []net.Addr, ip net.IP) bool {
	return slices.ContainsFunc(addrs, func(addr net.Addr) bool {
		n, ok := addr.(*net.IPNet)
		return ok && n.IP.Equal(ip)
	})
}
