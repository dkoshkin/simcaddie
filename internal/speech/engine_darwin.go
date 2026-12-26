// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package speech

import _ "embed"

//go:embed darwin.zip
var engineZip []byte

const engineFile = "libvosk.dylib"
