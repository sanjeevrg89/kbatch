#!/bin/bash
# Initialize Quantum HPC database with all migrations

set -e

# Configuration
DB_HOST="${DB_HOST:-localhost}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-quantum}"
DB_USER="${DB_USER:-quantum}"
DB_PASSWORD="${DB_PASSWORD:-quantum}"

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Logging functions
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

# Check if psql is installed
if ! command -v psql &> /dev/null; then
    log_error "psql not found. Please install PostgreSQL client."
    exit 1
fi

# Test database connection
log_info "Testing database connection to $DB_HOST:$DB_PORT..."
export PGPASSWORD="$DB_PASSWORD"

if ! psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d postgres -c "SELECT 1" &> /dev/null; then
    log_error "Cannot connect to database. Please check your connection settings."
    exit 1
fi

log_info "Database connection successful!"

# Create database if it doesn't exist
log_info "Creating database '$DB_NAME' if it doesn't exist..."
psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d postgres -tc \
    "SELECT 1 FROM pg_database WHERE datname = '$DB_NAME'" | grep -q 1 || \
    psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d postgres -c "CREATE DATABASE $DB_NAME"

log_info "Database '$DB_NAME' is ready."

# Get script directory
SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
MIGRATIONS_DIR="$SCRIPT_DIR/migrations"

# Check if migrations directory exists
if [ ! -d "$MIGRATIONS_DIR" ]; then
    log_error "Migrations directory not found: $MIGRATIONS_DIR"
    exit 1
fi

# Function to check if migration is already applied
is_migration_applied() {
    local version=$1
    result=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc \
        "SELECT 1 FROM schema_migrations WHERE version = $version" 2>/dev/null || echo "0")
    [ "$result" = "1" ]
}

# Apply migrations in order
log_info "Applying database migrations..."

for migration_file in "$MIGRATIONS_DIR"/*.sql; do
    # Extract version number from filename (001_initial_schema.sql -> 1)
    filename=$(basename "$migration_file")
    version=$(echo "$filename" | grep -oE '^[0-9]+' | sed 's/^0*//')

    if [ -z "$version" ]; then
        log_warn "Skipping file with invalid name: $filename"
        continue
    fi

    # Check if migration is already applied
    if is_migration_applied "$version"; then
        log_info "Migration $version already applied, skipping: $filename"
        continue
    fi

    log_info "Applying migration $version: $filename"

    # Apply migration
    if psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -f "$migration_file"; then
        log_info "Migration $version applied successfully!"
    else
        log_error "Failed to apply migration $version: $filename"
        exit 1
    fi
done

# Verify TimescaleDB extension
log_info "Verifying TimescaleDB extension..."
tsdb_version=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc \
    "SELECT extversion FROM pg_extension WHERE extname = 'timescaledb'" 2>/dev/null || echo "")

if [ -n "$tsdb_version" ]; then
    log_info "TimescaleDB $tsdb_version is installed and enabled."
else
    log_warn "TimescaleDB extension not found. Time-series features may not work."
fi

# Display database statistics
log_info "Database initialization complete!"
log_info ""
log_info "Database Statistics:"

# Count tables
table_count=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc \
    "SELECT COUNT(*) FROM pg_tables WHERE schemaname = 'public'")
log_info "  Tables: $table_count"

# Count indexes
index_count=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -tAc \
    "SELECT COUNT(*) FROM pg_indexes WHERE schemaname = 'public'")
log_info "  Indexes: $index_count"

# List applied migrations
log_info ""
log_info "Applied Migrations:"
psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -c \
    "SELECT version, name, applied_at FROM schema_migrations ORDER BY version"

log_info ""
log_info "Database is ready for use!"
log_info "Connection string: postgresql://$DB_USER:***@$DB_HOST:$DB_PORT/$DB_NAME"

# Cleanup
unset PGPASSWORD
