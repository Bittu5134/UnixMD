#!/usr/bin/env bash
set -euo pipefail

REPO="Bittu5134/UnixMD"
VERSION="${VERSION:-latest}"

[ "$(uname -s)" = "Linux" ] || { echo "Linux only." >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || { echo "Run with sudo." >&2; exit 1; }

case "$(uname -m)" in
    x86_64)  arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
    base="https://github.com/$REPO/releases/latest/download"
else
    base="https://github.com/$REPO/releases/download/$VERSION"
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"

curl -fsSL -o "unixmd-linux-$arch" "$base/unixmd-linux-$arch"
curl -fsSL -o SHA256SUMS "$base/SHA256SUMS"
sha256sum --ignore-missing -c SHA256SUMS

install -m755 "unixmd-linux-$arch" /usr/local/bin/unixmd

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

echo "UnixMD installed. To make it your default Markdown app, run as your user:"
echo "  xdg-mime default unixmd.desktop text/markdown"