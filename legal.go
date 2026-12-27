// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package simcaddie has the license texts, so that they are inside the program. It is at the top of the repo because
// a package can only embed files below it.
package simcaddie

import "embed"

// License is simcaddie's own license.
//
//go:embed LICENSE
var License []byte

// Notices has the licenses of the software and font that simcaddie includes, in the folder licenses.
//
//go:embed licenses/*.txt
var Notices embed.FS
