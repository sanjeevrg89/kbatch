#!/bin/bash
# Terraform State Backup Script
# Backs up Terraform state from S3 to local and secondary S3 location

set -e

# Configuration
PRIMARY_BUCKET="quantumhpc-terraform-state"
BACKUP_BUCKET="quantumhpc-terraform-state-backups"
REGION="us-east-1"
DR_REGION="us-west-2"
TIMESTAMP=$(date +%Y%m%d-%H%M%S)
BACKUP_DIR="/tmp/terraform-backup-${TIMESTAMP}"

echo "Starting Terraform state backup at ${TIMESTAMP}"

# Create backup directory
mkdir -p ${BACKUP_DIR}

# List all state files in the primary bucket
echo "Listing Terraform state files..."
aws s3 ls s3://${PRIMARY_BUCKET}/ --recursive | while read -r line; do
  FILE_PATH=$(echo $line | awk '{print $2}')
  FILE_SIZE=$(echo $line | awk '{print $3}')

  echo "Backing up: ${FILE_PATH} (${FILE_SIZE} bytes)"

  # Download state file
  aws s3 cp s3://${PRIMARY_BUCKET}/${FILE_PATH} ${BACKUP_DIR}/$(basename ${FILE_PATH})

  # Verify download
  if [ ! -f ${BACKUP_DIR}/$(basename ${FILE_PATH}) ]; then
    echo "ERROR: Failed to download ${FILE_PATH}"
    exit 1
  fi
done

# Create tarball
echo "Creating backup tarball..."
tar -czf ${BACKUP_DIR}.tar.gz -C ${BACKUP_DIR} .

# Upload to backup bucket
echo "Uploading to backup bucket..."
aws s3 cp ${BACKUP_DIR}.tar.gz s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}.tar.gz

# Copy to DR region
echo "Copying to DR region..."
aws s3 cp s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}.tar.gz \
  s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}.tar.gz \
  --region ${DR_REGION} \
  --source-region ${REGION}

# Create backup metadata
cat > ${BACKUP_DIR}-metadata.json << EOF
{
  "timestamp": "${TIMESTAMP}",
  "region": "${REGION}",
  "primary_bucket": "${PRIMARY_BUCKET}",
  "backup_bucket": "${BACKUP_BUCKET}",
  "dr_region": "${DR_REGION}",
  "backup_file": "terraform-state-${TIMESTAMP}.tar.gz",
  "state_files": $(aws s3 ls s3://${PRIMARY_BUCKET}/ --recursive | wc -l)
}
EOF

aws s3 cp ${BACKUP_DIR}-metadata.json \
  s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}-metadata.json

# Clean up old backups (keep last 30 days)
echo "Cleaning old backups..."
aws s3 ls s3://${BACKUP_BUCKET}/ | while read -r line; do
  FILE_DATE=$(echo $line | awk '{print $1}' | tr -d '/')
  FILE_NAME=$(echo $line | awk '{print $4}')

  # Skip metadata files
  if [[ "${FILE_NAME}" == *"metadata"* ]]; then
    continue
  fi

  # Parse date and compare
  FILE_TIMESTAMP=$(date -d "${FILE_DATE}" +%s 2>/dev/null || echo "0")
  CUTOFF_TIMESTAMP=$(date -d "-30 days" +%s)

  if [ "${FILE_TIMESTAMP}" -lt "${CUTOFF_TIMESTAMP}" ] && [ "${FILE_TIMESTAMP}" -gt "0" ]; then
    echo "Deleting old backup: ${FILE_NAME}"
    aws s3 rm s3://${BACKUP_BUCKET}/${FILE_NAME}
  fi
done

# Clean up local files
rm -rf ${BACKUP_DIR} ${BACKUP_DIR}.tar.gz ${BACKUP_DIR}-metadata.json

echo "Terraform state backup completed successfully"
echo "Backup location: s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}.tar.gz"

# Verify backup
echo "Verifying backup..."
aws s3 ls s3://${BACKUP_BUCKET}/terraform-state-${TIMESTAMP}.tar.gz
if [ $? -eq 0 ]; then
  echo "✓ Backup verified"
  exit 0
else
  echo "✗ Backup verification failed"
  exit 1
fi
