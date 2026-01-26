#!/bin/bash
# Quantum Agent Installation Script
# Installs the Quantum Agent on a Slurm head node
#
# Usage:
#   curl -sSL https://get.quantumhpc.dev/agent.sh | bash
#
# Or with options:
#   curl -sSL https://get.quantumhpc.dev/agent.sh | bash -s -- \
#     --control-plane wss://quantum.example.com/relay/connect \
#     --cluster-id prod-slurm \
#     --token abc123

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/quantum-agent"
SERVICE_USER="quantum-agent"
VERSION="${QUANTUM_AGENT_VERSION:-latest}"
DOWNLOAD_URL="https://github.com/quantumhpc/quantum/releases/download"

# Parse arguments
CONTROL_PLANE=""
CLUSTER_ID=""
CLUSTER_NAME=""
TOKEN=""

while [[ $# -gt 0 ]]; do
    case $1 in
        --control-plane)
            CONTROL_PLANE="$2"
            shift 2
            ;;
        --cluster-id)
            CLUSTER_ID="$2"
            shift 2
            ;;
        --cluster-name)
            CLUSTER_NAME="$2"
            shift 2
            ;;
        --token)
            TOKEN="$2"
            shift 2
            ;;
        --version)
            VERSION="$2"
            shift 2
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            exit 1
            ;;
    esac
done

echo -e "${BLUE}"
echo "╔═══════════════════════════════════════════════════════════════════╗"
echo "║                     QUANTUM AGENT INSTALLER                       ║"
echo "║                                                                   ║"
echo "║  World-class architecture for Slurm integration                   ║"
echo "║  - Agent connects OUTBOUND (no inbound firewall rules)           ║"
echo "║  - Jobs submitted locally via sbatch (zero latency)              ║"
echo "║  - Minimal egress (only metadata over wire)                      ║"
echo "╚═══════════════════════════════════════════════════════════════════╝"
echo -e "${NC}"

# Check if running as root
if [[ $EUID -ne 0 ]]; then
    echo -e "${RED}This script must be run as root${NC}"
    exit 1
fi

# Detect OS
OS="$(uname -s)"
ARCH="$(uname -m)"

case "$OS" in
    Linux)
        OS="linux"
        ;;
    Darwin)
        OS="darwin"
        ;;
    *)
        echo -e "${RED}Unsupported OS: $OS${NC}"
        exit 1
        ;;
esac

case "$ARCH" in
    x86_64)
        ARCH="amd64"
        ;;
    aarch64|arm64)
        ARCH="arm64"
        ;;
    *)
        echo -e "${RED}Unsupported architecture: $ARCH${NC}"
        exit 1
        ;;
esac

echo -e "${GREEN}Detected:${NC} $OS/$ARCH"

# Check for Slurm
echo -e "\n${BLUE}Checking for Slurm...${NC}"
if command -v sbatch &> /dev/null; then
    SLURM_VERSION=$(sbatch --version 2>&1 || echo "unknown")
    echo -e "${GREEN}Found Slurm:${NC} $SLURM_VERSION"
else
    echo -e "${YELLOW}Warning: sbatch not found in PATH${NC}"
    echo "Make sure Slurm is installed and sbatch is accessible"
fi

# Create service user
echo -e "\n${BLUE}Creating service user...${NC}"
if ! id "$SERVICE_USER" &>/dev/null; then
    useradd --system --no-create-home --shell /bin/false "$SERVICE_USER"
    echo -e "${GREEN}Created user:${NC} $SERVICE_USER"
else
    echo -e "${GREEN}User exists:${NC} $SERVICE_USER"
fi

# Download binary
echo -e "\n${BLUE}Downloading quantum-agent...${NC}"
BINARY_NAME="quantum-agent-${OS}-${ARCH}"

if [[ "$VERSION" == "latest" ]]; then
    DOWNLOAD_PATH="${DOWNLOAD_URL}/latest/download/${BINARY_NAME}"
else
    DOWNLOAD_PATH="${DOWNLOAD_URL}/${VERSION}/${BINARY_NAME}"
fi

# For now, build from source if binary not available
if ! curl -fsSL "$DOWNLOAD_PATH" -o "${INSTALL_DIR}/quantum-agent" 2>/dev/null; then
    echo -e "${YELLOW}Binary not available, will need to build from source${NC}"
    echo "See: https://github.com/quantumhpc/quantum for build instructions"

    # Create placeholder
    cat > "${INSTALL_DIR}/quantum-agent" << 'PLACEHOLDER'
#!/bin/bash
echo "Quantum Agent binary not installed"
echo "Please build from source: go build -o /usr/local/bin/quantum-agent ./cmd/quantum-agent"
exit 1
PLACEHOLDER
fi

chmod +x "${INSTALL_DIR}/quantum-agent"
echo -e "${GREEN}Installed:${NC} ${INSTALL_DIR}/quantum-agent"

# Create config directory
echo -e "\n${BLUE}Creating config directory...${NC}"
mkdir -p "$CONFIG_DIR"
chown "$SERVICE_USER:$SERVICE_USER" "$CONFIG_DIR"
chmod 700 "$CONFIG_DIR"
echo -e "${GREEN}Created:${NC} $CONFIG_DIR"

# Create systemd service
echo -e "\n${BLUE}Creating systemd service...${NC}"
cat > /etc/systemd/system/quantum-agent.service << EOF
[Unit]
Description=Quantum Agent - Slurm to Kubernetes Relay
Documentation=https://github.com/quantumhpc/quantum
After=network-online.target slurmd.service
Wants=network-online.target

[Service]
Type=simple
User=$SERVICE_USER
Group=$SERVICE_USER
ExecStart=${INSTALL_DIR}/quantum-agent run --config ${CONFIG_DIR}/agent.yaml
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

# Security hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=${CONFIG_DIR}
PrivateTmp=true

# Allow access to Slurm commands
Environment=PATH=/usr/local/bin:/usr/bin:/bin:/usr/local/slurm/bin
Environment=SLURM_CONF=/etc/slurm/slurm.conf

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
echo -e "${GREEN}Created:${NC} /etc/systemd/system/quantum-agent.service"

# Initialize if credentials provided
if [[ -n "$CONTROL_PLANE" && -n "$CLUSTER_ID" && -n "$TOKEN" ]]; then
    echo -e "\n${BLUE}Initializing agent...${NC}"

    if [[ -z "$CLUSTER_NAME" ]]; then
        CLUSTER_NAME="$CLUSTER_ID"
    fi

    "${INSTALL_DIR}/quantum-agent" init \
        --control-plane "$CONTROL_PLANE" \
        --cluster-id "$CLUSTER_ID" \
        --cluster-name "$CLUSTER_NAME" \
        --token "$TOKEN"

    # Fix permissions
    chown -R "$SERVICE_USER:$SERVICE_USER" "$CONFIG_DIR"

    echo -e "\n${BLUE}Starting agent...${NC}"
    systemctl enable quantum-agent
    systemctl start quantum-agent

    echo -e "${GREEN}Agent started successfully!${NC}"
else
    echo -e "\n${YELLOW}Agent installed but not initialized.${NC}"
    echo ""
    echo "To initialize, run:"
    echo -e "${BLUE}quantum-agent init \\${NC}"
    echo -e "${BLUE}  --control-plane wss://quantum.example.com/relay/connect \\${NC}"
    echo -e "${BLUE}  --cluster-id your-cluster-id \\${NC}"
    echo -e "${BLUE}  --cluster-name \"Your Cluster Name\" \\${NC}"
    echo -e "${BLUE}  --token your-registration-token${NC}"
    echo ""
    echo "Then start the service:"
    echo -e "${BLUE}systemctl enable quantum-agent${NC}"
    echo -e "${BLUE}systemctl start quantum-agent${NC}"
fi

echo -e "\n${GREEN}╔═══════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${GREEN}║                    INSTALLATION COMPLETE                          ║${NC}"
echo -e "${GREEN}╚═══════════════════════════════════════════════════════════════════╝${NC}"
echo ""
echo "Useful commands:"
echo -e "  ${BLUE}systemctl status quantum-agent${NC}   - Check agent status"
echo -e "  ${BLUE}journalctl -u quantum-agent -f${NC}   - View agent logs"
echo -e "  ${BLUE}quantum-agent status${NC}             - Show agent info"
echo ""
