#!/bin/bash

# Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
#
# Copyright 2026 Lexer747
#
# SPDX-License-Identifier: GPL-2.0-only

# Prints the path of the binary which `build.sh unit-tests` makes for this machine.

ROOT=$(git rev-parse --show-toplevel)
OS=$(go env GOHOSTOS)
ARCH=$(go env GOHOSTARCH)
echo "$ROOT/out/$OS/$ARCH/acci-ping-$OS-$ARCH"
