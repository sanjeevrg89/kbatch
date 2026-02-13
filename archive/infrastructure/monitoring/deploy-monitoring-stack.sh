#!/bin/bash

# Quantum HPC Monitoring Stack Deployment Script
# Deploys complete observability stack: Prometheus, Grafana, Jaeger, ELK

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
NAMESPACE="${MONITORING_NAMESPACE:-monitoring}"
GRAFANA_PASSWORD="${GRAFANA_PASSWORD:-ChangeMe123!}"
ELASTICSEARCH_STORAGE="${ELASTICSEARCH_STORAGE:-100Gi}"
PROMETHEUS_STORAGE="${PROMETHEUS_STORAGE:-100Gi}"

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Quantum HPC Monitoring Stack Deployment${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""
echo -e "${YELLOW}Configuration:${NC}"
echo -e "  Namespace: ${GREEN}${NAMESPACE}${NC}"
echo -e "  Grafana Password: ${GREEN}${GRAFANA_PASSWORD}${NC}"
echo -e "  Elasticsearch Storage: ${GREEN}${ELASTICSEARCH_STORAGE}${NC}"
echo -e "  Prometheus Storage: ${GREEN}${PROMETHEUS_STORAGE}${NC}"
echo ""

# Function to check if command exists
command_exists() {
    command -v "$1" >/dev/null 2>&1
}

# Check prerequisites
echo -e "${YELLOW}Checking prerequisites...${NC}"

if ! command_exists kubectl; then
    echo -e "${RED}Error: kubectl is not installed${NC}"
    exit 1
fi

if ! command_exists helm; then
    echo -e "${YELLOW}Warning: helm is not installed (optional)${NC}"
fi

echo -e "${GREEN}✓ Prerequisites check passed${NC}"
echo ""

# Create namespace
echo -e "${YELLOW}Creating namespace...${NC}"
kubectl create namespace ${NAMESPACE} --dry-run=client -o yaml | kubectl apply -f -
kubectl label namespace ${NAMESPACE} monitoring=enabled --overwrite
echo -e "${GREEN}✓ Namespace created${NC}"
echo ""

# Deploy Prometheus
echo -e "${YELLOW}Deploying Prometheus...${NC}"
kubectl apply -f manifests/prometheus-stack.yaml
echo "Waiting for Prometheus to be ready..."
kubectl wait --for=condition=ready pod -l app=prometheus -n ${NAMESPACE} --timeout=300s
echo -e "${GREEN}✓ Prometheus deployed${NC}"
echo ""

# Deploy Alertmanager
echo -e "${YELLOW}Deploying Alertmanager...${NC}"
cat <<EOF | kubectl apply -f -
apiVersion: apps/v1
kind: Deployment
metadata:
  name: alertmanager
  namespace: ${NAMESPACE}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: alertmanager
  template:
    metadata:
      labels:
        app: alertmanager
    spec:
      containers:
      - name: alertmanager
        image: prom/alertmanager:v0.26.0
        ports:
        - containerPort: 9093
        volumeMounts:
        - name: config
          mountPath: /etc/alertmanager
      volumes:
      - name: config
        configMap:
          name: alertmanager-config
---
apiVersion: v1
kind: Service
metadata:
  name: alertmanager
  namespace: ${NAMESPACE}
spec:
  selector:
    app: alertmanager
  ports:
  - port: 9093
    targetPort: 9093
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: alertmanager-config
  namespace: ${NAMESPACE}
data:
  alertmanager.yml: |
    global:
      resolve_timeout: 5m
    route:
      group_by: ['alertname', 'severity']
      group_wait: 10s
      group_interval: 10s
      repeat_interval: 12h
      receiver: 'slack'
    receivers:
    - name: 'slack'
      slack_configs:
      - api_url: 'SLACK_WEBHOOK_URL_HERE'
        channel: '#quantum-alerts'
        text: '{{ range .Alerts }}{{ .Annotations.summary }}\n{{ .Annotations.description }}\n{{ end }}'
    - name: 'pagerduty'
      pagerduty_configs:
      - service_key: 'PAGERDUTY_KEY_HERE'
        severity: '{{ .CommonLabels.severity }}'
EOF
echo -e "${GREEN}✓ Alertmanager deployed${NC}"
echo ""

# Apply alert rules
echo -e "${YELLOW}Applying alert rules...${NC}"
kubectl apply -f alerts/prometheus-alerts.yaml
echo -e "${GREEN}✓ Alert rules applied${NC}"
echo ""

# Deploy Elasticsearch
echo -e "${YELLOW}Deploying Elasticsearch...${NC}"
kubectl apply -f manifests/elasticsearch-deployment.yaml
echo "Waiting for Elasticsearch to be ready (this may take a few minutes)..."
kubectl wait --for=condition=ready pod -l app=elasticsearch -n ${NAMESPACE} --timeout=600s
echo -e "${GREEN}✓ Elasticsearch deployed${NC}"
echo ""

# Deploy Jaeger
echo -e "${YELLOW}Deploying Jaeger...${NC}"
kubectl apply -f manifests/jaeger-deployment.yaml
echo "Waiting for Jaeger to be ready..."
kubectl wait --for=condition=ready pod -l app=jaeger -n ${NAMESPACE} --timeout=300s
echo -e "${GREEN}✓ Jaeger deployed${NC}"
echo ""

# Deploy Fluent Bit
echo -e "${YELLOW}Deploying Fluent Bit...${NC}"
kubectl apply -f logging/fluent-bit-config.yaml
echo "Waiting for Fluent Bit to be ready..."
sleep 30
echo -e "${GREEN}✓ Fluent Bit deployed${NC}"
echo ""

# Update Grafana secret with password
echo -e "${YELLOW}Configuring Grafana...${NC}"
kubectl create secret generic grafana-secrets \
  --from-literal=admin-password=${GRAFANA_PASSWORD} \
  -n ${NAMESPACE} \
  --dry-run=client -o yaml | kubectl apply -f -

# Deploy Grafana
kubectl apply -f manifests/grafana-deployment.yaml
echo "Waiting for Grafana to be ready..."
kubectl wait --for=condition=ready pod -l app=grafana -n ${NAMESPACE} --timeout=300s
echo -e "${GREEN}✓ Grafana deployed${NC}"
echo ""

# Import Grafana dashboards
echo -e "${YELLOW}Importing Grafana dashboards...${NC}"
kubectl create configmap grafana-dashboards \
  --from-file=dashboards/ \
  -n ${NAMESPACE} \
  --dry-run=client -o yaml | kubectl apply -f -
echo -e "${GREEN}✓ Dashboards imported${NC}"
echo ""

# Deploy Node Exporter (for node metrics)
echo -e "${YELLOW}Deploying Node Exporter...${NC}"
cat <<EOF | kubectl apply -f -
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: node-exporter
  namespace: ${NAMESPACE}
spec:
  selector:
    matchLabels:
      app: node-exporter
  template:
    metadata:
      labels:
        app: node-exporter
    spec:
      hostNetwork: true
      hostPID: true
      containers:
      - name: node-exporter
        image: prom/node-exporter:v1.6.1
        args:
        - '--path.procfs=/host/proc'
        - '--path.sysfs=/host/sys'
        - '--path.rootfs=/host/root'
        - '--collector.filesystem.mount-points-exclude=^/(sys|proc|dev|host|etc)($$|/)'
        ports:
        - containerPort: 9100
          name: metrics
        volumeMounts:
        - name: proc
          mountPath: /host/proc
          readOnly: true
        - name: sys
          mountPath: /host/sys
          readOnly: true
        - name: root
          mountPath: /host/root
          readOnly: true
      volumes:
      - name: proc
        hostPath:
          path: /proc
      - name: sys
        hostPath:
          path: /sys
      - name: root
        hostPath:
          path: /
---
apiVersion: v1
kind: Service
metadata:
  name: node-exporter
  namespace: ${NAMESPACE}
spec:
  clusterIP: None
  selector:
    app: node-exporter
  ports:
  - port: 9100
    name: metrics
EOF
echo -e "${GREEN}✓ Node Exporter deployed${NC}"
echo ""

# Wait for all components to be ready
echo -e "${YELLOW}Verifying deployment...${NC}"
sleep 10

# Check pod status
echo ""
echo -e "${BLUE}Pod Status:${NC}"
kubectl get pods -n ${NAMESPACE}
echo ""

# Get service URLs
echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Deployment Complete!${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""
echo -e "${GREEN}Access URLs (use port-forward):${NC}"
echo ""

GRAFANA_URL="http://localhost:3000"
PROMETHEUS_URL="http://localhost:9090"
JAEGER_URL="http://localhost:16686"
ALERTMANAGER_URL="http://localhost:9093"

echo -e "${YELLOW}Grafana:${NC}"
echo -e "  kubectl port-forward -n ${NAMESPACE} svc/grafana 3000:80"
echo -e "  URL: ${GREEN}${GRAFANA_URL}${NC}"
echo -e "  Username: ${GREEN}admin${NC}"
echo -e "  Password: ${GREEN}${GRAFANA_PASSWORD}${NC}"
echo ""

echo -e "${YELLOW}Prometheus:${NC}"
echo -e "  kubectl port-forward -n ${NAMESPACE} svc/prometheus 9090:9090"
echo -e "  URL: ${GREEN}${PROMETHEUS_URL}${NC}"
echo ""

echo -e "${YELLOW}Jaeger:${NC}"
echo -e "  kubectl port-forward -n ${NAMESPACE} svc/jaeger-query 16686:16686"
echo -e "  URL: ${GREEN}${JAEGER_URL}${NC}"
echo ""

echo -e "${YELLOW}Alertmanager:${NC}"
echo -e "  kubectl port-forward -n ${NAMESPACE} svc/alertmanager 9093:9093"
echo -e "  URL: ${GREEN}${ALERTMANAGER_URL}${NC}"
echo ""

echo -e "${BLUE}Next Steps:${NC}"
echo "1. Access Grafana and explore the 7 dashboards"
echo "2. Configure PagerDuty/Slack webhooks in Alertmanager"
echo "3. Run load tests: ./load-test.sh"
echo "4. Review operations runbook: OPERATIONS-RUNBOOK.md"
echo ""

echo -e "${GREEN}✓ Monitoring stack deployed successfully!${NC}"
