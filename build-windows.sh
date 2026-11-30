#!/bin/bash
################################################################################
# Build script for Bamodo RosterWin (Windows, amd64)
#
# Cross-compiles the plugin and creates the release layout, the zip archive,
# its SHA-256 file and a build manifest in build/:
#
#   build/bamodo-swinventory-plugin-<version>-windows-amd64/
#   build/bamodo-swinventory-plugin-<version>-windows-amd64.zip
#   build/bamodo-swinventory-plugin-<version>-windows-amd64.zip.sha256
#   build/BUILD-MANIFEST.txt
#
# Requires: go (GOTOOLCHAIN=auto downloads the version in go.mod), zip, sha256sum.
#
# Vendor: bamodo (https://bamodo.eu)
# License: Apache-2.0
################################################################################

set -euo pipefail

cd "$(dirname "$0")"

export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"

readonly PRODUCT="Bamodo RosterWin"
readonly BINARY_NAME="zabbix-agent2-plugin-bamodo-swinventory.exe"
readonly CONFIG_NAME="bamodo-swinventory.conf"
readonly INSTALLER_NAME="Install-ZabbixSoftwareInventory.ps1"
readonly TEMPLATE_SRC="templates/swinventory_agent2"
readonly TEMPLATE_FILE="template_swinventory_agent2.yaml"
readonly BUILD_BASE_DIR="build"
readonly TARGET_OS="windows"
readonly TARGET_ARCH="amd64"

RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

print_success() { echo -e "${GREEN}[OK]${NC} $1"; }
print_error() { echo -e "${RED}[FAIL]${NC} $1" >&2; }
print_info() { echo -e "${BLUE}[INFO]${NC} $1"; }

die() {
    print_error "$1"
    exit 1
}

print_header() {
    echo -e "${BLUE}================================================================================${NC}"
    echo -e "${BLUE}  ${PRODUCT} build${NC}"
    echo -e "${BLUE}================================================================================${NC}"
    echo ""
}

check_tools() {
    local tool
    for tool in go zip sha256sum; do
        command -v "$tool" > /dev/null 2>&1 || die "$tool is not installed or not in PATH"
    done
    print_success "Go toolchain: $(go version | awk '{print $3}')"
}

# Prints the first X.Y.Z version that follows the pattern "$2" in file "$1".
read_version() {
    sed -n "s/$2[\"']\{0,1\}\([0-9]\{1,\}\.[0-9]\{1,\}\.[0-9]\{1,\}\)[\"']\{0,1\}.*/\1/p" "$1" | head -n 1
}

# The release must carry one version in the plugin, the template and the installer.
check_versions() {
    VERSION=$(read_version main_windows.go '^[[:space:]]*pluginVersion[[:space:]]*=[[:space:]]*')
    [ -n "$VERSION" ] || die "pluginVersion not found in main_windows.go"

    local template_vendor template_desc installer
    template_vendor=$(read_version "${TEMPLATE_SRC}/${TEMPLATE_FILE}" '^[[:space:]]*version: ')
    template_desc=$(read_version "${TEMPLATE_SRC}/${TEMPLATE_FILE}" '^[[:space:]]*Version: ')
    installer=$(read_version "$INSTALLER_NAME" '^\$InstallerVersion = ')

    [ "$template_vendor" = "$VERSION" ] || die "template vendor.version is '$template_vendor', plugin is $VERSION"
    [ "$template_desc" = "$VERSION" ] || die "template description Version is '$template_desc', plugin is $VERSION"
    [ "$installer" = "$VERSION" ] || die "installer version is '$installer', plugin is $VERSION"

    print_success "Version ${VERSION} in plugin, template and installer"
}

setup_paths() {
    RELEASE_NAME="bamodo-swinventory-plugin-${VERSION}-${TARGET_OS}-${TARGET_ARCH}"
    DIST_DIR="${BUILD_BASE_DIR}/${RELEASE_NAME}"
    INSTALLER_DIR="${DIST_DIR}/installer"
    TEMPLATE_DIR="${DIST_DIR}/template"
    DOCS_DIR="${DIST_DIR}/docs"
    ZIP_NAME="${RELEASE_NAME}.zip"
    BUILD_DATE=$(date -u +"%Y-%m-%d %H:%M:%S UTC")

    rm -rf "$DIST_DIR" "${BUILD_BASE_DIR}/${ZIP_NAME}" "${BUILD_BASE_DIR}/${ZIP_NAME}.sha256"
    mkdir -p "$INSTALLER_DIR" "$TEMPLATE_DIR" "$DOCS_DIR"
}

build_binary() {
    print_info "Compiling ${BINARY_NAME} for ${TARGET_OS}/${TARGET_ARCH}"
    GOOS="$TARGET_OS" GOARCH="$TARGET_ARCH" CGO_ENABLED=0 go build \
        -trimpath \
        -ldflags="-s -w -X 'main.buildDate=${BUILD_DATE}'" \
        -o "${INSTALLER_DIR}/${BINARY_NAME}" \
        .
    print_success "Binary built: $(stat -c%s "${INSTALLER_DIR}/${BINARY_NAME}") bytes"
}

copy_files() {
    cp "configs/${CONFIG_NAME}" "$INSTALLER_NAME" "$INSTALLER_DIR/"
    cp "${TEMPLATE_SRC}/${TEMPLATE_FILE}" "${TEMPLATE_SRC}/README.md" "$TEMPLATE_DIR/"
    cp README.md INSTALLATION-INSTRUCTIONS.md TROUBLESHOOTING.md "$DOCS_DIR/"
    cp LICENSE NOTICE THIRD-PARTY-NOTICES "$DIST_DIR/"
    write_readme_txt
    print_success "Release layout created in ${DIST_DIR}"
}

write_readme_txt() {
    cat > "${DIST_DIR}/README.txt" <<EOF
${PRODUCT} ${VERSION}
Windows software inventory plugin for Zabbix agent 2

Build date: ${BUILD_DATE}

Contents
--------
installer/   ${BINARY_NAME}
             ${CONFIG_NAME}
             ${INSTALLER_NAME}
template/    ${TEMPLATE_FILE} and its README.md
docs/        README.md, INSTALLATION-INSTRUCTIONS.md, TROUBLESHOOTING.md

Installation with the PowerShell installer
------------------------------------------
Open an elevated PowerShell session in the installer folder and run:

  .\\${INSTALLER_NAME}

The installer copies the binary to C:\\Program Files\\Zabbix Agent 2\\ and the
configuration file to C:\\Program Files\\Zabbix Agent 2\\zabbix_agent2.d\\plugins.d\\.
Use -ZabbixPath for another installation directory.

Manual installation
-------------------
1. Copy installer\\${BINARY_NAME} to C:\\Program Files\\Zabbix Agent 2\\
2. Copy installer\\${CONFIG_NAME} to C:\\Program Files\\Zabbix Agent 2\\zabbix_agent2.d\\plugins.d\\
3. Restart the Zabbix Agent 2 service.

Then import template\\${TEMPLATE_FILE} in the Zabbix frontend
(Data collection > Templates > Import) and link the template
"Windows software inventory by Zabbix agent 2" to the host.

Details: docs\\INSTALLATION-INSTRUCTIONS.md

License: Apache License 2.0 (see LICENSE)
Copyright (c) 2026 bamodo, https://bamodo.eu
Zabbix is a registered trademark of Zabbix LLC.
EOF
}

create_zip() {
    (cd "$BUILD_BASE_DIR" && zip -r -q -X "$ZIP_NAME" "$RELEASE_NAME" && sha256sum "$ZIP_NAME" > "${ZIP_NAME}.sha256")
    print_success "Archive: ${BUILD_BASE_DIR}/${ZIP_NAME}"
    print_success "Checksum: $(cut -d' ' -f1 "${BUILD_BASE_DIR}/${ZIP_NAME}.sha256")"
}

write_manifest() {
    local binary="${INSTALLER_DIR}/${BINARY_NAME}"

    {
        echo "${PRODUCT} ${VERSION} build manifest"
        echo ""
        echo "Build date:      ${BUILD_DATE}"
        echo "Target:          ${TARGET_OS}/${TARGET_ARCH}"
        echo "Go:              $(go version | awk '{print $3}')"
        echo "Flags:           -trimpath -ldflags \"-s -w\", CGO_ENABLED=0"
        echo "Binary:          ${BINARY_NAME}, $(stat -c%s "$binary") bytes"
        echo "Binary SHA-256:  $(sha256sum "$binary" | cut -d' ' -f1)"
        echo "Archive:         ${ZIP_NAME}"
        echo "Archive SHA-256: $(cut -d' ' -f1 "${BUILD_BASE_DIR}/${ZIP_NAME}.sha256")"
        echo ""
        echo "Installation paths on Windows:"
        echo "  Binary:        C:\\Program Files\\Zabbix Agent 2\\${BINARY_NAME}"
        echo "  Configuration: C:\\Program Files\\Zabbix Agent 2\\zabbix_agent2.d\\plugins.d\\${CONFIG_NAME}"
        echo ""
        echo "Archive contents:"
        (cd "$BUILD_BASE_DIR" && find "$RELEASE_NAME" -type f | sort | sed 's/^/  /')
    } > "${BUILD_BASE_DIR}/BUILD-MANIFEST.txt"

    print_success "Manifest: ${BUILD_BASE_DIR}/BUILD-MANIFEST.txt"
}

main() {
    print_header
    check_tools
    check_versions
    setup_paths
    build_binary
    copy_files
    create_zip
    write_manifest
}

main "$@"
