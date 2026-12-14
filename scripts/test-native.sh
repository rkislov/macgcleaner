#!/bin/zsh
set -euo pipefail
cd "${0:A:h}/.."
mkdir -p build
swiftc -parse-as-library native/PrivilegedTrashPlan.swift tests/PrivilegedTrashPlanTests.swift -o build/native-trash-tests
build/native-trash-tests
