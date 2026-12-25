#!/bin/sh
# Installs the latest release of dale on macOS and Linux, in ~/.local/bin.
set -eu

releases=https://github.com/is-equal/dale/releases/latest/download

stop() {
  echo "dale: $1" >&2
  exit 1
}

find_system() {
  case $(uname -s) in
    Darwin) echo darwin ;;
    Linux) echo linux ;;
    MINGW* | MSYS* | CYGWIN*) stop "on Windows, run in PowerShell: irm https://is-equal.github.io/dale/install.ps1 | iex" ;;
    *) stop "there is no program for the system $(uname -s)" ;;
  esac
}

find_processor() {
  # A shell under Rosetta says x86_64 on an Apple processor.
  if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
    echo arm64
    return
  fi
  case $(uname -m) in
    arm64 | aarch64) echo arm64 ;;
    x86_64 | amd64) echo amd64 ;;
    *) stop "there is no program for the processor $(uname -m)" ;;
  esac
}

download() {
  if command -v curl >/dev/null; then
    curl -fsSL --proto '=https' -o "$2" "$1" || stop "could not download $1"
  elif command -v wget >/dev/null; then
    wget -q -O "$2" "$1" || stop "could not download $1"
  else
    stop "install curl or wget first"
  fi
}

sha256_of() {
  if command -v sha256sum >/dev/null; then
    sha256sum <"$1" | cut -d ' ' -f 1
  else
    shasum -a 256 <"$1" | cut -d ' ' -f 1
  fi
}

say_how_to_find_dale() {
  found=$(command -v dale || true)
  if [ "$found" = "$1/dale" ]; then
    return
  fi
  if [ -n "$found" ]; then
    echo "Another dale comes first in your PATH: $found"
  fi
  echo "To call it as dale, add this line to the file of your shell, such as ~/.zshrc or ~/.bashrc:"
  # The person copies this text, so the shell of the person reads the variables.
  # shellcheck disable=SC2016
  echo '  export PATH="$HOME/.local/bin:$PATH"'
}

# The shell reads all of this function before it starts, so half a download runs nothing.
main() {
  system=$(find_system)
  processor=$(find_processor)
  name=dale_${system}_${processor}.tar.gz
  folder=$HOME/.local/bin
  [ ! -d "$folder/dale" ] || stop "$folder/dale is a folder, so nothing was installed"
  command -v tar >/dev/null || stop "install tar first"

  mkdir -p "$folder"
  # The same disk as the final place, so the last mv is one step and never leaves half a program.
  temporary=$(mktemp -d "$folder/.dale-XXXXXX")
  trap 'rm -rf "$temporary"' EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM

  echo "Downloading $name"
  download "$releases/$name" "$temporary/package"
  download "$releases/SHA256SUMS" "$temporary/sums"

  expected=$(awk -v name="$name" '$2 == name { print $1 }' "$temporary/sums")
  [ -n "$expected" ] || stop "SHA256SUMS does not have $name"
  [ "$(sha256_of "$temporary/package")" = "$expected" ] || stop "the SHA-256 of $name is not the one of the release, so nothing was installed"

  tar -xzf "$temporary/package" -C "$temporary" dale || stop "could not open $name, so nothing was installed"
  version=$("$temporary/dale" --version) || stop "$name does not run on this computer, so nothing was installed"
  mv -f "$temporary/dale" "$folder/dale"
  echo "Installed $version in $folder/dale"
  say_how_to_find_dale "$folder"
}

main
