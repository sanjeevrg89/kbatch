# QuantumHPC RBAC Configuration

This directory contains Kubernetes RBAC manifests for QuantumHPC components.

## Overview

QuantumHPC uses a comprehensive RBAC system following the principle of least privilege:

- **Admin**: Full administrative access to all resources
- **Operator**: Manage clusters, queues, and jobs across namespaces
- **User**: Submit and manage own jobs
- **Developer**: Enhanced user role with debugging capabilities
- **Viewer**: Read-only access to view jobs and cluster status

## Service Accounts

### System Service Accounts

- `quantumhpc-admin`: Full system administration
- `quantumhpc-operator`: Cluster and job operations
- `quantumhpc-controller`: Orchestration controllers
- `quantumhpc-api-server`: API server access
- `quantumhpc-status-sync`: Status synchronization
- `quantumhpc-agent`: Cluster agents
- `quantumhpc-webhook`: Admission webhook
- `quantumhpc-user`: Regular user operations
- `quantumhpc-viewer`: Read-only access

## Roles and ClusterRoles

### Cluster Roles

| Role | Description | File |
|------|-------------|------|
| `quantumhpc:admin` | Full admin access | `02-cluster-admin.yaml` |
| `quantumhpc:operator` | Manage clusters and jobs | `03-cluster-operator.yaml` |
| `quantumhpc:viewer-cluster` | Cluster-wide read access | `05-rolebindings-user.yaml` |
| `quantumhpc:webhook` | Admission webhook access | `06-webhook-role.yaml` |
| `quantumhpc:api-server` | API server access | `07-api-server-role.yaml` |
| `quantumhpc:agent` | Agent access | `08-agent-role.yaml` |

### Namespace Roles

| Role | Description | File |
|------|-------------|------|
| `quantumhpc:user` | User job management | `04-roles-user.yaml` |
| `quantumhpc:developer` | Enhanced user role | `04-roles-user.yaml` |
| `quantumhpc:viewer` | Namespace read access | `04-roles-user.yaml` |

## Installation

Apply all RBAC manifests:

```bash
kubectl apply -f k8s/rbac/
```

Apply individual components:

```bash
# Service accounts
kubectl apply -f k8s/rbac/01-serviceaccounts.yaml

# Admin role
kubectl apply -f k8s/rbac/02-cluster-admin.yaml

# Operator role
kubectl apply -f k8s/rbac/03-cluster-operator.yaml

# User roles
kubectl apply -f k8s/rbac/04-roles-user.yaml

# User role bindings
kubectl apply -f k8s/rbac/05-rolebindings-user.yaml

# Webhook role
kubectl apply -f k8s/rbac/06-webhook-role.yaml

# API server role
kubectl apply -f k8s/rbac/07-api-server-role.yaml

# Agent role
kubectl apply -f k8s/rbac/08-agent-role.yaml
```

## Usage

### Assigning Roles to Users

To assign a role to a user in a specific namespace:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: user-role-binding
  namespace: my-namespace
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: quantumhpc:user
subjects:
- kind: User
  name: user@example.com
  apiGroup: rbac.authorization.k8s.io
```

### Creating Custom Roles

You can create custom roles based on the predefined ones:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: quantumhpc:custom-role
  namespace: my-namespace
rules:
# Copy rules from existing roles and modify as needed
- apiGroups:
  - quantum.io
  resources:
  - quantumjobs
  verbs:
  - get
  - list
  - watch
  - create
```

## Permissions Reference

### Admin Role Permissions

- All resources (full access)

### Operator Role Permissions

- **Jobs**: Create, read, update, delete, view logs
- **Queues**: Full management access
- **Clusters**: Read and update
- **Pods**: Read and execute
- **Nodes**: Read-only
- **Metrics**: Read access
- **Audit Logs**: Read access

### User Role Permissions

- **Jobs**: Create, read, update, delete (own only)
- **Clusters**: Read-only
- **Queues**: Read-only
- **Metrics**: Read access

### Developer Role Permissions

- **Jobs**: Full access (own only)
- **Workflows**: Full access (own only)
- **Pods**: Read, logs, execute
- **ConfigMaps**: Full access (namespace)
- **Secrets**: Full access (namespace)

### Viewer Role Permissions

- **Jobs**: Read-only
- **Clusters**: Read-only
- **Queues**: Read-only
- **Metrics**: Read-only

## Security Considerations

1. **Least Privilege**: Each role has only the permissions it needs
2. **Namespace Isolation**: User roles are namespace-scoped
3. **Audit Trail**: All actions are logged via audit logging
4. **No Wildcard Usage**: Specific resources and verbs are defined
5. **Regular Review**: Review and update permissions regularly

## Integration with Go RBAC Package

The Kubernetes RBAC manifests work in conjunction with the Go RBAC package in `pkg/rbac/`:

- Service accounts map to User entities
- ClusterRoles and Roles map to Role entities
- RoleBindings map to RoleBinding entities
- Authorization decisions respect both Kubernetes and application-level RBAC

## Troubleshooting

### Check Permissions

```bash
# Check if a service account can create a pod
kubectl auth can-i create pods --as=system:serviceaccount:quantumhpc-system:quantumhpc-user

# Check all permissions for a service account
kubectl auth can-i --list --as=system:serviceaccount:quantumhpc-system:quantumhpc-operator
```

### View Role Bindings

```bash
# List all role bindings
kubectl get rolebindings --all-namespaces

# List all cluster role bindings
kubectl get clusterrolebindings

# Describe a specific role binding
kubectl describe rolebinding quantumhpc:user-binding -n default
```

### View Roles

```bash
# List all roles
kubectl get roles --all-namespaces

# List all cluster roles
kubectl get clusterroles | grep quantumhpc

# Describe a specific role
kubectl describe clusterrole quantumhpc:operator
```

## Additional Resources

- [Kubernetes RBAC Documentation](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [QuantumHPC RBAC Go Package](../../pkg/rbac/)
- [Security Best Practices](../../docs/security.md)
