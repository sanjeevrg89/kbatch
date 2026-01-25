#!/bin/bash
# QuantumHPC Installation Script
# Usage: curl -sSL https://raw.githubusercontent.com/quantumhpc/quantum/main/install.sh | bash

set -e

VERSION="${VERSION:-latest}"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
REPO="quantumhpc/quantum"

echo "⚛️  Installing QuantumHPC..."

# Detect OS and architecture
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)

# Map architecture
if [ "$ARCH" = "x86_64" ]; then
    ARCH="amd64"
else
    echo "❌ Error: Unsupported architecture: $ARCH"
    echo "   QuantumHPC only supports x86_64 (amd64) architecture"
    exit 1
fi

# Validate OS
if [ "$OS" != "darwin" ] && [ "$OS" != "linux" ]; then
    echo "❌ Error: Unsupported OS: $OS"
    echo "   QuantumHPC supports macOS and Linux only"
    exit 1
fi

# Construct download URL
BINARY_NAME="quantum-${OS}-${ARCH}"

if [ "$VERSION" = "latest" ]; then
    DOWNLOAD_URL="https://github.com/${REPO}/releases/latest/download/${BINARY_NAME}"
else
    DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${VERSION}/${BINARY_NAME}"
fi

echo "📦 Downloading QuantumHPC ${VERSION} for ${OS}-${ARCH}..."
echo "   URL: ${DOWNLOAD_URL}"

# Download binary
TMP_DIR=$(mktemp -d)
TMP_FILE="${TMP_DIR}/quantum"

if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "$TMP_FILE" "$DOWNLOAD_URL"
elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$TMP_FILE" "$DOWNLOAD_URL"
else
    echo "❌ Error: Neither curl nor wget found"
    echo "   Please install curl or wget and try again"
    exit 1
fi

# Make executable
chmod +x "$TMP_FILE"

# Verify binary works
echo "🔍 Verifying binary..."
if ! "$TMP_FILE" --version >/dev/null 2>&1; then
    echo "❌ Error: Downloaded binary is not valid"
    rm -rf "$TMP_DIR"
    exit 1
fi

# Install to target directory
echo "📥 Installing to ${INSTALL_DIR}..."

# Check if we need sudo
if [ -w "$INSTALL_DIR" ]; then
    mv "$TMP_FILE" "${INSTALL_DIR}/quantum"
else
    echo "   (requires sudo for ${INSTALL_DIR})"
    sudo mv "$TMP_FILE" "${INSTALL_DIR}/quantum"
fi

# Clean up
rm -rf "$TMP_DIR"

# Verify installation
if ! command -v quantum >/dev/null 2>&1; then
    echo "⚠️  Warning: quantum not in PATH"
    echo "   Add ${INSTALL_DIR} to your PATH or use full path"
fi

echo ""
echo "✅ QuantumHPC installed successfully!"
echo ""
quantum --version
echo ""

# Offer to create Slurm-compatible symlinks
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
read -p "Create Slurm-compatible symlinks (sbatch, squeue, etc.)? [Y/n] " -n 1 -r
echo ""

if [[ $REPLY =~ ^[Yy]$ ]] || [[ -z $REPLY ]]; then
    echo "🔗 Creating symlinks..."

    SYMLINKS=("sbatch" "squeue" "scancel" "sacct" "sinfo")

    for cmd in "${SYMLINKS[@]}"; do
        if [ -w "$INSTALL_DIR" ]; then
            ln -sf "${INSTALL_DIR}/quantum" "${INSTALL_DIR}/${cmd}"
        else
            sudo ln -sf "${INSTALL_DIR}/quantum" "${INSTALL_DIR}/${cmd}"
        fi
        echo "   ✓ ${cmd} -> quantum"
    done

    echo ""
    echo "✅ Symlinks created! You can now use:"
    echo "   sbatch, squeue, scancel, sacct, sinfo"
fi

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "🚀 Next steps:"
echo ""
echo "   1. Deploy a cluster:"
echo "      cd infrastructure/aws && terraform apply"
echo ""
echo "   2. Configure kubectl:"
echo "      aws eks update-kubeconfig --name quantum-dev --region us-east-1"
echo ""
echo "   3. Submit a job:"
echo "      quantum submit myjob.sh"
echo ""
echo "   4. View queue:"
echo "      quantum queue"
echo ""
echo "📖 Documentation: https://github.com/${REPO}"
echo "🐛 Report issues: https://github.com/${REPO}/issues"
echo ""
