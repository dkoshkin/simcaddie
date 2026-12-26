#!/usr/bin/env bash
# Copyright 2026 Dimitri Koshkin. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# Completes and signs the SimCaddie.app around a program that GoReleaser just built, because only
# the paid GoReleaser makes app bundles. Then it copies all but the program to the third argument,
# where the archive finds it.
#
# Usage: bundle.sh <SimCaddie.app/Contents/MacOS/simcaddie> <version> <folder for the archive>
set -euo pipefail

readonly PROGRAM="$1" VERSION="${2#v}" EXTRA="$3"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly here
contents="$(dirname "$(dirname "${PROGRAM}")")"
readonly contents

mkdir -p "${contents}/Resources"
cp "${here}/SimCaddie.icns" "${contents}/Resources/"
# Apple allows only numbers in the build version.
sed -e "s/@VERSION@/${VERSION}/" -e "s/@BUILD@/${VERSION%%-*}/" "${here}/Info.plist" >"${contents}/Info.plist"

# An ad-hoc signature. Without one that covers the whole bundle, macOS says the app is damaged.
rcodesign sign "$(dirname "${contents}")"

mkdir -p "${EXTRA}"
cp -R "${contents}/Info.plist" "${contents}/Resources" "${contents}/_CodeSignature" "${EXTRA}/"
