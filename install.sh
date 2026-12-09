#!/usr/bin/env bash
set -euo pipefail

REPO="Bittu5134/UnixMD"
VERSION="${VERSION:-latest}"
TOTAL=4
n=0

step() { n=$((n + 1)); printf '[%d/%d] %s\n' "$n" "$TOTAL" "$1"; }
ok()   { printf '      ✓ %s\n' "$1"; }

step "Checking system"
[ "$(uname -s)" = "Linux" ] || { echo "Linux only." >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || { echo "Run with sudo." >&2; exit 1; }
case "$(uname -m)" in
    x86_64)  arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
ok "Linux $arch"

if [ "$VERSION" = "latest" ]; then
    base="https://github.com/$REPO/releases/latest/download"
else
    base="https://github.com/$REPO/releases/download/$VERSION"
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
bin="unixmd-linux-$arch"

step "Downloading $VERSION"
curl -fsSL -o "$bin" "$base/$bin"
ok "Downloaded $(du -h "$bin" | cut -f1)"

step "Installing"
install -m755 "$bin" /usr/local/bin/unixmd
mkdir -p /usr/local/share/applications
cat > /usr/local/share/applications/unixmd.desktop <<'EOF'
[Desktop Entry]
Type=Application
Name=UnixMD
Comment=Markdown viewer
Exec=/usr/local/bin/unixmd %f
Icon=text-markdown
Terminal=false
Categories=Utility;TextEditor;Viewer;
MimeType=text/markdown;text/x-markdown;
EOF
update-desktop-database /usr/local/share/applications 2>/dev/null || true
ok "Binary and desktop entry installed"

step "Checking libraries"
if missing=$(ldd /usr/local/bin/unixmd 2>/dev/null | grep "not found"); then
    echo "      ! Missing shared libraries:" >&2
    echo "$missing" | sed 's/^/        /' >&2
    echo "      Install Qt6 (e.g. 'sudo apt install libqt6widgets6' or 'sudo pacman -S qt6-base')." >&2
else
    ok "All libraries found"
fi

echo
echo "UnixMD installed. To make it your default Markdown app, run as your user:"
echo "  xdg-mime default unixmd.desktop text/markdown text/x-markdown"