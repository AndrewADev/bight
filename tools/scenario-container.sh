#!/bin/sh
# Runs the scenario suite in a container, against the git package of the
# image's distribution.
#
#   tools/scenario-container.sh <image> [test binary flags...]
#   tools/scenario-container.sh ubuntu:22.04 -test.run TestScenarios/current/checkout_detached -test.v
set -eu

if [ $# -lt 1 ]; then
  echo "usage: $0 <image> [test binary flags...]" >&2
  exit 2
fi
image=$1
shift

root=$(cd "$(dirname "$0")/.." && pwd)
arch=$(go env GOARCH)
mkdir -p "$root/dist/scenario"
(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go test -c -o dist/scenario/bight.test .)

docker run --rm --platform "linux/$arch" \
  -e BIGHT_TEST_REQUIRE_GIT=1 \
  -v "$root:/src:ro" -w /src \
  "$image" sh -euc '
    if command -v apt-get >/dev/null; then
      export DEBIAN_FRONTEND=noninteractive
      apt-get update -qq
      apt-get install -y -qq --no-install-recommends git >/dev/null
    elif command -v apk >/dev/null; then
      apk add --no-cache --quiet git
    elif command -v dnf >/dev/null; then
      dnf install -y -q git-core
    else
      echo "no supported package manager (apt-get, apk, dnf) in this image" >&2
      exit 2
    fi
    exec /src/dist/scenario/bight.test "$@"
  ' sh "$@"
