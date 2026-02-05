#!/bin/bash
# DNS Failover Script - Updates DNS records to point to DR region

set -e

# Configuration
TARGET_REGION="${1:-us-west-2}"
PRIMARY_REGION="${PRIMARY_REGION:-us-east-1}"
DNS_ZONE="${DNS_ZONE:-quantumhpc.io}"
DR_API_ENDPOINT="${DR_API_ENDPOINT:-api-dr.quantumhpc.io}"
PRIMARY_API_ENDPOINT="${PRIMARY_API_ENDPOINT:-api.quantumhpc.io}"
HEALTH_CHECK_URL="${HEALTH_CHECK_URL:-https://api.quantumhpc.io/health}"

# Cloud provider configuration
CLOUD_PROVIDER="${CLOUD_PROVIDER:-gcp}"  # aws, gcp, azure

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Logging functions
log_info() { echo -e "${GREEN}[INFO]${NC} $@"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $@"; }
log_error() { echo -e "${RED}[ERROR]${NC} $@"; }

# Confirmation prompt
confirm() {
    read -p "$1 (yes/no): " response
    if [ "$response" != "yes" ]; then
        log_error "DNS failover cancelled"
        exit 1
    fi
}

# Check if failover is needed
check_failover_needed() {
    log_info "Checking if failover is needed..."

    # Check primary region health
    if curl -f -s -o /dev/null --max-time 10 ${HEALTH_CHECK_URL}; then
        log_info "Primary region is healthy - failover not needed"
        return 1
    else
        log_warn "Primary region is unhealthy - failover recommended"
        return 0
    fi
}

# Check DR region health
check_dr_health() {
    log_info "Checking DR region health..."

    local dr_health_url="https://${DR_API_ENDPOINT}/health"

    if curl -f -s -o /dev/null --max-time 10 ${dr_health_url}; then
        log_info "DR region is healthy"
        return 0
    else
        log_error "DR region is unhealthy - cannot failover"
        return 1
    fi
}

# AWS Route53 failover
failover_route53() {
    log_info "Performing Route53 failover..."

    local hosted_zone_id=$(aws route53 list-hosted-zones \
        --query "HostedZones[?Name=='${DNS_ZONE}.'].Id" \
        --output text | head -1)

    if [ -z "${hosted_zone_id}" ]; then
        log_error "Hosted zone not found for ${DNS_ZONE}"
        return 1
    fi

    log_info "Hosted zone ID: ${hosted_zone_id}"

    # Get current record
    local current_ip=$(dig +short ${PRIMARY_API_ENDPOINT})
    log_info "Current IP: ${current_ip}"

    # Get DR IP
    local dr_ip=$(dig +short ${DR_API_ENDPOINT})
    log_info "DR IP: ${dr_ip}"

    if [ -z "${dr_ip}" ]; then
        log_error "Cannot resolve DR endpoint"
        return 1
    fi

    # Update DNS record
    log_info "Updating DNS record to point to DR region..."

    aws route53 change-resource-record-sets \
        --hosted-zone-id ${hosted_zone_id} \
        --change-batch "{
            \"Changes\": [{
                \"Action\": \"UPSERT\",
                \"ResourceRecordSet\": {
                    \"Name\": \"api.${DNS_ZONE}\",
                    \"Type\": \"A\",
                    \"TTL\": 60,
                    \"ResourceRecords\": [{\"Value\": \"${dr_ip}\"}]
                }
            }]
        }"

    log_info "Route53 failover completed"
}

# GCP Cloud DNS failover
failover_cloud_dns() {
    log_info "Performing Cloud DNS failover..."

    local zone_name=$(gcloud dns managed-zones list \
        --filter="dnsName=${DNS_ZONE}." \
        --format="value(name)")

    if [ -z "${zone_name}" ]; then
        log_error "DNS zone not found for ${DNS_ZONE}"
        return 1
    fi

    log_info "Zone name: ${zone_name}"

    # Get current record
    local current_ip=$(dig +short ${PRIMARY_API_ENDPOINT})
    log_info "Current IP: ${current_ip}"

    # Get DR IP
    local dr_ip=$(dig +short ${DR_API_ENDPOINT})
    log_info "DR IP: ${dr_ip}"

    if [ -z "${dr_ip}" ]; then
        log_error "Cannot resolve DR endpoint"
        return 1
    fi

    # Transaction to update record
    local transaction_file=$(mktemp)

    cat > ${transaction_file} << EOF
{
  "additions": [
    {
      "name": "api.${DNS_ZONE}.",
      "type": "A",
      "ttl": 60,
      "rrdatas": ["${dr_ip}"]
    }
  ],
  "deletions": [
    {
      "name": "api.${DNS_ZONE}.",
      "type": "A",
      "ttl": 60,
      "rrdatas": ["${current_ip}"]
    }
  ]
}
EOF

    gcloud dns record-sets transaction start \
        --zone=${zone_name} \
        --transaction-file=${transaction_file}

    gcloud dns record-sets transaction execute \
        --zone=${zone_name} \
        --transaction-file=${transaction_file}

    rm -f ${transaction_file}

    log_info "Cloud DNS failover completed"
}

# Azure DNS failover
failover_azure_dns() {
    log_info "Performing Azure DNS failover..."

    local resource_group="${RESOURCE_GROUP:-quantumhpc-rg}"
    local zone_name="${AZURE_ZONE_NAME:-quantumhpc}"

    # Get current record
    local current_ip=$(dig +short ${PRIMARY_API_ENDPOINT})
    log_info "Current IP: ${current_ip}"

    # Get DR IP
    local dr_ip=$(dig +short ${DR_API_ENDPOINT})
    log_info "DR IP: ${dr_ip}"

    if [ -z "${dr_ip}" ]; then
        log_error "Cannot resolve DR endpoint"
        return 1
    fi

    # Remove old record
    az network dns record-set a remove-record \
        --resource-group ${resource_group} \
        --zone-name ${zone_name} \
        --record-set-name api \
        --ipv4-address ${current_ip}

    # Add new record
    az network dns record-set a add-record \
        --resource-group ${resource_group} \
        --zone-name ${zone_name} \
        --record-set-name api \
        --ipv4-address ${dr_ip}

    log_info "Azure DNS failover completed"
}

# Verify DNS propagation
verify_propagation() {
    log_info "Verifying DNS propagation..."

    local expected_ip="${1}"
    local max_attempts=60
    local attempt=0

    while [ ${attempt} -lt ${max_attempts} ]; do
        local current_ip=$(dig +short ${PRIMARY_API_ENDPOINT})

        if [ "${current_ip}" = "${expected_ip}" ]; then
            log_info "DNS propagation successful"
            return 0
        fi

        log_info "Waiting for DNS propagation... (attempt $((attempt + 1))/${max_attempts})"
        sleep 5
        attempt=$((attempt + 1))
    done

    log_warn "DNS propagation may not be complete - please verify manually"
    return 1
}

# Update failover state
update_failover_state() {
    log_info "Updating failover state..."

    local state_file="${STATE_FILE:-/var/lib/quantumhpc/failover-state.json}"

    cat > ${state_file} << EOF
{
  "active_region": "${TARGET_REGION}",
  "failover_time": "$(date -Iseconds)",
  "previous_region": "${PRIMARY_REGION}",
  "dr_endpoint": "${DR_API_ENDPOINT}",
  "status": "active"
}
EOF

    # Upload to storage
    if [ "${CLOUD_PROVIDER}" = "gcp" ]; then
        gsutil cp ${state_file} gs://quantumhpc-dr-state/failover-state.json
    elif [ "${CLOUD_PROVIDER}" = "aws" ]; then
        aws s3 cp ${state_file} s3://quantumhpc-dr-state/failover-state.json
    fi

    log_info "Failover state updated"
}

# Send notification
send_notification() {
    local message="$1"

    if [ -n "${SLACK_WEBHOOK_URL}" ]; then
        curl -X POST -H 'Content-type: application/json' \
            --data "{\"text\": \"QuantumHPC DNS Failover\", \"attachments\": [{\"color\": \"warning\", \"text\": \"${message}\"}]}" \
            ${SLACK_WEBHOOK_URL}
    fi

    if [ -n "${ALERT_EMAIL}" ]; then
        echo "${message}" | mail -s "QuantumHPC DNS Failover" ${ALERT_EMAIL}
    fi
}

# Main execution
main() {
    log_info "==========================================="
    log_info "DNS Failover Script"
    log_info "==========================================="
    log_info "Target region: ${TARGET_REGION}"
    log_info "Primary region: ${PRIMARY_REGION}"
    log_info "DNS zone: ${DNS_ZONE}"
    log_info "==========================================="

    # Check if failover is needed
    if ! check_failover_needed; then
        confirm "Primary region is healthy. Do you still want to failover?"
    fi

    # Check DR health
    if ! check_dr_health; then
        log_error "DR region is not healthy - cannot proceed with failover"
        exit 1
    fi

    # Confirm failover
    confirm "Do you want to proceed with DNS failover to ${TARGET_REGION}?"

    # Perform cloud-specific failover
    case "${CLOUD_PROVIDER}" in
        aws)
            failover_route53
            ;;
        gcp)
            failover_cloud_dns
            ;;
        azure)
            failover_azure_dns
            ;;
        *)
            log_error "Unsupported cloud provider: ${CLOUD_PROVIDER}"
            exit 1
            ;;
    esac

    # Get DR IP for verification
    local dr_ip=$(dig +short ${DR_API_ENDPOINT})

    # Verify propagation
    verify_propagation ${dr_ip}

    # Update state
    update_failover_state

    # Send notification
    send_notification "DNS failover to ${TARGET_REGION} completed"

    log_info "==========================================="
    log_info "DNS Failover Summary"
    log_info "==========================================="
    log_info "Active region: ${TARGET_REGION}"
    log_info "API endpoint: ${PRIMARY_API_ENDPOINT}"
    log_info "DR IP: ${dr_ip}"
    log_info "Failover time: $(date)"
    log_info "==========================================="
    log_info "DNS failover completed successfully"
}

# Trap errors
trap 'log_error "DNS failover interrupted"; exit 1' INT TERM

# Main execution
main "$@"
