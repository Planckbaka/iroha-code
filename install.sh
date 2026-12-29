#!/bin/sh
# iroha-code installer.
# Installs the `iroha` command.
#
# When Go is on PATH, this runs:
#   go install github.com/Planckbaka/iroha-code/cmd/iroha@latest
# That path does not need a GitHub Release.
#
# When Go is missing, this downloads the latest GitHub Release asset
# iroha_<version>_<os>_<arch>.tar.gz from Planckbaka/iroha-code.
# Latest releases publish archives matching that pattern (binary name inside each archive: iroha):
#   iroha_<version>_darwin_amd64.tar.gz
#   iroha_<version>_darwin_arm64.tar.gz
#   iroha_<version>_linux_amd64.tar.gz
#   iroha_<version>_linux_arm64.tar.gz
# https://github.com/Planckbaka/iroha-code/releases/latest
# If no release exists, the script exits. It does not invent a version tag.

set -eu

REPO="Planckbaka/iroha-code"
MODULE="github.com/Planckbaka/iroha-code/cmd/iroha"
BINARY_NAME="iroha"

reset="\033[0m"
bold="\033[1m"
green="\033[32m"
yellow="\033[33m"
red="\033[31m"
cyan="\033[36m"

info() {
    printf "${cyan}info:${reset} %s\n" "$1"
}

success() {
    printf "${green}${bold}success:${reset} %s\n" "$1"
}

warn() {
    printf "${yellow}warning:${reset} %s\n" "$1"
}

error() {
    printf "${red}${bold}error:${reset} %s\n" "$1" >&2
    exit 1
}

fetch_url() {
    url="$1"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$url"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO- "$url"
    else
        error "curl or wget is required."
    fi
}

install_with_go() {
    info "Installing with Go: go install ${MODULE}@latest"
    go install "${MODULE}@latest"

    gobin="$(go env GOBIN)"
    if [ -z "$gobin" ]; then
        gopath="$(go env GOPATH)"
        gobin="${gopath}/bin"
    fi
    target="${gobin}/${BINARY_NAME}"
    if [ ! -x "$target" ]; then
        error "go install finished but ${target} is not executable."
    fi

    success "iroha is installed."
    printf "\n"
    printf "  ${bold}Binary:${reset} %s\n" "$target"
    printf "  ${bold}Module:${reset} %s\n\n" "$MODULE"
    case ":$PATH:" in
        *":${gobin}:"*) ;;
        *)
            warn "${gobin} is not on PATH."
            printf "  export PATH=\"\$PATH:%s\"\n\n" "$gobin"
            ;;
    esac
    printf "Start the agent with:\n"
    printf "  ${green}${bold}iroha${reset}\n\n"
    printf "No API key opens the setup wizard. There is no offline model.\n"
    printf "Preview the TUI without sending a prompt:\n"
    printf "  iroha --provider openai --model gpt-4o-mini --apikey local-preview --default\n\n"
}

install_from_release() {
    info "Go is not installed. Looking up the latest GitHub Release..."
    if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
        error "curl or wget is required to download a release, or install Go and rerun this script."
    fi
    latest_json="$(fetch_url "https://api.github.com/repos/${REPO}/releases/latest" || true)"
    version_tag="$(printf '%s\n' "$latest_json" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)"
    if [ -z "$version_tag" ]; then
        error "No GitHub Release exists for ${REPO} yet. Install Go 1.26 or newer, then run: go install ${MODULE}@latest"
    fi

    os_name="$(uname -s | tr '[:upper:]' '[:lower:]')"
    arch_name="$(uname -m)"
    case "$os_name" in
        darwin) platform="darwin" ;;
        linux) platform="linux" ;;
        *) error "Unsupported operating system: ${os_name}. iroha releases support macOS and Linux." ;;
    esac
    case "$arch_name" in
        x86_64|amd64) cpu="amd64" ;;
        arm64|aarch64) cpu="arm64" ;;
        *) error "Unsupported CPU architecture: ${arch_name}. iroha releases support amd64 and arm64." ;;
    esac

    version="$(printf '%s\n' "$version_tag" | sed 's/^v//')"
    archive="iroha_${version}_${platform}_${cpu}.tar.gz"
    download_url="https://github.com/${REPO}/releases/download/${version_tag}/${archive}"

    tmp_dir="$(mktemp -d)"
    trap 'rm -rf "$tmp_dir"' EXIT
    info "Downloading ${download_url}"
    if command -v curl >/dev/null 2>&1; then
        curl -fL "$download_url" -o "${tmp_dir}/${archive}" || error "Download failed. The ${version_tag} release may not include ${archive}."
    else
        wget -q "$download_url" -O "${tmp_dir}/${archive}" || error "Download failed. The ${version_tag} release may not include ${archive}."
    fi

    tar -xzf "${tmp_dir}/${archive}" -C "$tmp_dir"
    extracted="${tmp_dir}/${BINARY_NAME}"
    if [ ! -f "$extracted" ]; then
        extracted="$(find "$tmp_dir" -type f -name "$BINARY_NAME" | head -n 1)"
    fi
    if [ -z "$extracted" ] || [ ! -f "$extracted" ]; then
        error "The archive did not contain a binary named ${BINARY_NAME}."
    fi

    if [ -d "$HOME/.local/bin" ] || mkdir -p "$HOME/.local/bin"; then
        install_dir="$HOME/.local/bin"
    else
        error "Could not create ${HOME}/.local/bin."
    fi
    target="${install_dir}/${BINARY_NAME}"
    cp "$extracted" "$target"
    chmod +x "$target"

    success "iroha ${version_tag} is installed."
    printf "\n  ${bold}Binary:${reset} %s\n\n" "$target"
    case ":$PATH:" in
        *":${install_dir}:"*) ;;
        *)
            warn "${install_dir} is not on PATH."
            printf "  export PATH=\"\$PATH:%s\"\n\n" "$install_dir"
            ;;
    esac
    printf "Start the agent with:\n  ${green}${bold}iroha${reset}\n\n"
}

if command -v go >/dev/null 2>&1; then
    install_with_go
else
    install_from_release
fi
