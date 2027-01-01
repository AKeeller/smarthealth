#!/usr/bin/env bash
# Only a clean checkout of a release tag should report a release version.
description=$(git describe --tags --long --dirty --match 'v[0-9]*.[0-9]*.[0-9]*' \
  --exclude '*-*' --exclude '*+*' 2>/dev/null) || description=
if [[ $description =~ ^v([0-9]+\.[0-9]+\.[0-9]+)-([0-9]+)-g([0-9a-f]+)(-dirty)?$ ]]; then
  version=${BASH_REMATCH[1]}
  distance=${BASH_REMATCH[2]}
  hash=${BASH_REMATCH[3]}
  dirty=${BASH_REMATCH[4]}
  if [[ $distance == 0 && -z $dirty ]]; then
    echo "$version"
  else
    echo "$version-dev.$distance+$hash$dirty"
  fi
else
  echo dev
fi
