#!/usr/bin/env bash
# Writes the Java goldens that cases.json lists, with ConvertGolden.java.
# Usage: generate.sh <cases dir> <classpath>
# The classpath holds IO-Tool's backend classes and their dependencies; see
# README.md. Directory inputs are zipped first, as IO-Tool stores uploads.
set -euo pipefail
dir=$(cd "$1" && pwd)
cp=$2
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
javac -d "$work/classes" -cp "$cp" "$here/ConvertGolden.java"

zipped() { # a zip of the input, or the input when it is one
  local in="$dir/$1"
  if [ -d "$in" ]; then
    local out
    out="$work/$(echo "$1" | tr '/' '_').zip"
    (cd "$in" && zip -q -X -r "$out" .)
    echo "$out"
  else
    echo "$in"
  fi
}

jq -c '.[]' "$dir/cases.json" | while read -r c; do
  get() { jq -r "$1 // empty" <<<"$c"; }
  convert=$(get .convert)
  golden="$dir/$(get .golden)"
  [ -d "$golden" ] && continue # a committed Java output, made elsewhere
  mkdir -p "$(dirname "$golden")"
  fails=$(get .javaFails)
  in=$(zipped "$(get .input)")
  tz=$(get .timeZone)
  tz=${tz:-UTC}
  echo "$convert $(get .name)" >&2
  case $convert in
    export)
      args=(export "$(get .inputType)" "$in" "$(get .timeLog)" "$(get .skip)" "$(get .replaceTime)") ;;
    *)
      args=("$convert" "$in") ;;
  esac
  for i in "${!args[@]}"; do [ -z "${args[$i]}" ] && args[$i]=-; done
  [ "$convert" = export ] && [ "${args[4]}" = - ] && args[4]=0
  if [ "$fails" = true ]; then # the case checks that Go fails too
    if java -Duser.timezone="$tz" -cp "$work/classes:$cp" ConvertGolden "${args[@]}" "$work/failed.zip"; then
      echo "$(get .name): Java did not fail" >&2
      exit 1
    fi
    continue
  fi
  java -Duser.timezone="$tz" -cp "$work/classes:$cp" ConvertGolden "${args[@]}" "$golden"
done
