#!/bin/bash
# Cleanup orphaned VPC resources

set -e

VPC_ID="${1:-vpc-0c1a12db0e86abe7a}"

echo "🧹 Cleaning up VPC: $VPC_ID"

# Delete NAT Gateways
echo "Checking for NAT Gateways..."
NAT_GWS=$(aws ec2 describe-nat-gateways --filter "Name=vpc-id,Values=$VPC_ID" --query 'NatGateways[?State!=`deleted`].NatGatewayId' --output text)
if [ -n "$NAT_GWS" ]; then
    for nat in $NAT_GWS; do
        echo "  Deleting NAT Gateway: $nat"
        aws ec2 delete-nat-gateway --nat-gateway-id $nat
    done
    echo "  Waiting for NAT Gateways to delete..."
    sleep 30
fi

# Delete Internet Gateways
echo "Checking for Internet Gateways..."
IGW=$(aws ec2 describe-internet-gateways --filters "Name=attachment.vpc-id,Values=$VPC_ID" --query 'InternetGateways[0].InternetGatewayId' --output text)
if [ "$IGW" != "None" ] && [ -n "$IGW" ]; then
    echo "  Detaching and deleting Internet Gateway: $IGW"
    aws ec2 detach-internet-gateway --internet-gateway-id $IGW --vpc-id $VPC_ID || true
    aws ec2 delete-internet-gateway --internet-gateway-id $IGW || true
fi

# Delete Subnets
echo "Checking for Subnets..."
SUBNETS=$(aws ec2 describe-subnets --filters "Name=vpc-id,Values=$VPC_ID" --query 'Subnets[*].SubnetId' --output text)
if [ -n "$SUBNETS" ]; then
    for subnet in $SUBNETS; do
        echo "  Deleting Subnet: $subnet"
        aws ec2 delete-subnet --subnet-id $subnet || true
    done
fi

# Delete Route Tables (except main)
echo "Checking for Route Tables..."
ROUTE_TABLES=$(aws ec2 describe-route-tables --filters "Name=vpc-id,Values=$VPC_ID" --query 'RouteTables[?Associations[0].Main!=`true`].RouteTableId' --output text)
if [ -n "$ROUTE_TABLES" ]; then
    for rt in $ROUTE_TABLES; do
        echo "  Deleting Route Table: $rt"
        aws ec2 delete-route-table --route-table-id $rt || true
    done
fi

# Delete Security Groups (except default)
echo "Checking for Security Groups..."
SGS=$(aws ec2 describe-security-groups --filters "Name=vpc-id,Values=$VPC_ID" --query 'SecurityGroups[?GroupName!=`default`].GroupId' --output text)
if [ -n "$SGS" ]; then
    # First pass: remove all rules
    for sg in $SGS; do
        echo "  Removing rules from Security Group: $sg"
        # Remove ingress rules
        aws ec2 describe-security-groups --group-ids $sg --query 'SecurityGroups[0].IpPermissions' --output json > /tmp/sg-ingress.json
        if [ -s /tmp/sg-ingress.json ] && [ "$(cat /tmp/sg-ingress.json)" != "[]" ]; then
            aws ec2 revoke-security-group-ingress --group-id $sg --ip-permissions file:///tmp/sg-ingress.json 2>/dev/null || true
        fi
        # Remove egress rules
        aws ec2 describe-security-groups --group-ids $sg --query 'SecurityGroups[0].IpPermissionsEgress' --output json > /tmp/sg-egress.json
        if [ -s /tmp/sg-egress.json ] && [ "$(cat /tmp/sg-egress.json)" != "[]" ]; then
            aws ec2 revoke-security-group-egress --group-id $sg --ip-permissions file:///tmp/sg-egress.json 2>/dev/null || true
        fi
    done
    # Second pass: delete security groups
    for sg in $SGS; do
        echo "  Deleting Security Group: $sg"
        aws ec2 delete-security-group --group-id $sg || true
    done
fi

# Delete VPC
echo "Deleting VPC: $VPC_ID"
aws ec2 delete-vpc --vpc-id $VPC_ID

echo "✅ VPC cleanup complete!"
