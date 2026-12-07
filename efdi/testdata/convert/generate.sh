#!/usr/bin/env bash
# Writes IO-Tool's Java output for the cases of cases.json, with
# ConvertGolden.java, to compare it with the goldens.
# Usage: generate.sh <cases dir> <classpath> <output dir>
# The classpath holds IO-Tool's backend classes and their dependencies; see
# README.md. Directory inputs are zipped first, as IO-Tool stores uploads.
# Each output goes to <output dir>/<golden>; cases with an error are left
# out.
set -euo pipefail
dir=$(cd "$1" && pwd)
cp=$2
mkdir -p "$3"
outdir=$(cd "$3" && pwd)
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
  [ -n "$(get .error)" ] && continue
  golden="$outdir/$(get .golden)"
  mkdir -p "$(dirname "$golden")"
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
  java -Duser.timezone="$tz" -cp "$work/classes:$cp" ConvertGolden "${args[@]}" "$golden"
done
