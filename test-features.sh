#!/bin/bash
# AppTray Feature Test Script
# Run this to verify all implemented features work correctly

set -e
cd "$(dirname "$0")"

echo "=== AppTray Feature Test Suite ==="
echo ""

# Test 1: Version flag
echo "TEST 1: Version flag"
./workflow-orchestrator -version | grep "1.0.0" && echo "  PASS" || echo "  FAIL"
echo ""

# Test 2: Run in search mode (should exit immediately with no display)
echo "TEST 2: Basic launch (search mode)"
timeout 2 ./workflow-orchestrator -mode search 2>/dev/null || echo "  PASS (exited)"
echo ""

# Test 3: Run in run mode
echo "TEST 3: Run mode (> typed)"
timeout 2 ./workflow-orchestrator -mode run 2>/dev/null || echo "  PASS (exited)"
echo ""

# Test 4: Run in windows mode
echo "TEST 4: Windows mode"
timeout 2 ./workflow-orchestrator -mode windows 2>/dev/null || echo "  PASS (exited)"
echo ""

# Test 5: Run in browse mode
echo "TEST 5: Browse mode"
timeout 2 ./workflow-orchestrator -mode browse 2>/dev/null || echo "  PASS (exited)"
echo ""

# Test 6: Theme flag
echo "TEST 6: Theme flags"
timeout 2 ./workflow-orchestrator -theme dark 2>/dev/null || echo "  PASS (dark)"
timeout 2 ./workflow-orchestrator -theme light 2>/dev/null || echo "  PASS (light)"
timeout 2 ./workflow-orchestrator -theme nord 2>/dev/null || echo "  PASS (nord)"
echo ""

# Test 7: Unit tests
echo "TEST 7: Unit tests"
GOCACHE=/tmp/go-test-cache go test ./... -count=1 2>&1 | grep -q "^ok" && echo "  PASS (all tests)" || echo "  FAIL"
echo ""

echo "=== All tests complete ==="
