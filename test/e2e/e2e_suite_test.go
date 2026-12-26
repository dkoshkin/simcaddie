//go:build e2e

// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package e2e runs the real program against a fake Pureplay.
package e2e

import (
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

// program is the path of the built app.
var program string

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	SetDefaultEventuallyTimeout(10 * time.Second)
	EnforceDefaultTimeoutsWhenUsingContexts() // or a failing check would wait forever
	SetDefaultEventuallyPollingInterval(50 * time.Millisecond)
	RunSpecs(t, "SimCaddie e2e suite")
}

// The first process builds the app for all of them.
var _ = SynchronizedBeforeSuite(func() []byte {
	path, err := gexec.Build("github.com/dkoshkin/simcaddie/cmd/simcaddie")
	Expect(err).NotTo(HaveOccurred())
	return []byte(path)
}, func(path []byte) {
	program = string(path)
})

var _ = SynchronizedAfterSuite(func() {}, gexec.CleanupBuildArtifacts)
