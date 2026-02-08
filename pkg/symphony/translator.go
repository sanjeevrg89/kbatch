package symphony

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
	"time"
)

// Translator converts IBM Symphony definitions to Kubernetes manifests.
type Translator struct {
	// namespace is the target namespace for generated resources
	namespace string
	// scheduler is the target scheduler (volcano, kueue, yunikorn, meta)
	scheduler string
	// storageClass is the default storage class
	storageClass string
	// preserveNetwork indicates if network addresses should be preserved
	preserveNetwork bool
	// enableRBAC indicates if RBAC resources should be generated
	enableRBAC bool
	// enableNetworkPolicy indicates if network policies should be generated
	enableNetworkPolicy bool
}

// NewTranslator creates a new Symphony to Kubernetes translator.
func NewTranslator(opts ...TranslatorOption) *Translator {
	t := &Translator{
		namespace:           "symphony-migrated",
		scheduler:           "meta",
		storageClass:        "standard",
		preserveNetwork:     false,
		enableRBAC:          true,
		enableNetworkPolicy: true,
	}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// TranslatorOption configures the translator.
type TranslatorOption func(*Translator)

// WithNamespace sets the target namespace.
func WithNamespace(ns string) TranslatorOption {
	return func(t *Translator) {
		t.namespace = ns
	}
}

// WithScheduler sets the target scheduler.
func WithScheduler(scheduler string) TranslatorOption {
	return func(t *Translator) {
		t.scheduler = scheduler
	}
}

// WithStorageClass sets the default storage class.
func WithStorageClass(sc string) TranslatorOption {
	return func(t *Translator) {
		t.storageClass = sc
	}
}

// PreserveNetwork preserves network addresses.
func PreserveNetwork(preserve bool) TranslatorOption {
	return func(t *Translator) {
		t.preserveNetwork = preserve
	}
}

// EnableRBAC enables RBAC resource generation.
func EnableRBAC(enable bool) TranslatorOption {
	return func(t *Translator) {
		t.enableRBAC = enable
	}
}

// EnableNetworkPolicy enables network policy generation.
func EnableNetworkPolicy(enable bool) TranslatorOption {
	return func(t *Translator) {
		t.enableNetworkPolicy = enable
	}
}

// TranslateToKubernetes converts a Symphony application to Kubernetes manifests.
func (t *Translator) TranslateToKubernetes(app *SymphonyApplication) (*GeneratedManifests, error) {
	manifests := &GeneratedManifests{}

	// Generate namespace
	manifests.Namespace = t.generateNamespace()

	// Generate service account
	if t.enableRBAC {
		manifests.ServiceAccounts = append(manifests.ServiceAccounts,
			t.generateServiceAccount(app))
	}

	// Generate RBAC
	if t.enableRBAC {
		roles, roleBindings := t.generateRBAC(app)
		manifests.RBAC = append(manifests.RBAC, roles...)
		manifests.RBAC = append(manifests.RBAC, roleBindings...)
	}

	// Generate resource quota
	manifests.ResourceQuotas = append(manifests.ResourceQuotas,
		t.generateResourceQuota(app))

	// Generate limit range
	manifests.LimitRanges = append(manifests.LimitRanges,
		t.generateLimitRange(app))

	// Generate config map for application config
	manifests.ConfigMaps = append(manifests.ConfigMaps,
		t.generateApplicationConfig(app))

	// Generate services and workloads for each service
	for _, svc := range app.Services {
		// Generate headless service for service discovery
		if t.enableNetworkPolicy {
			manifests.Services = append(manifests.Services,
				t.generateService(app, &svc))
		}

		// Generate deployment/job
		workload, err := t.generateWorkload(app, &svc)
		if err != nil {
			return nil, fmt.Errorf("failed to generate workload for service %s: %w",
				svc.Name, err)
		}
		manifests.Workloads = append(manifests.Workloads, workload)
	}

	// Generate network policies
	if t.enableNetworkPolicy {
		manifests.NetworkPolicies = append(manifests.NetworkPolicies,
			t.generateNetworkPolicy(app))
	}

	return manifests, nil
}

// translateAll converts multiple Symphony applications to Kubernetes.
func (t *Translator) TranslateAll(apps []*SymphonyApplication) (*GeneratedManifests, error) {
	manifests := &GeneratedManifests{}

	// Generate namespace once
	manifests.Namespace = t.generateNamespace()

	// Process all applications
	for _, app := range apps {
		appManifests, err := t.TranslateToKubernetes(app)
		if err != nil {
			return nil, fmt.Errorf("failed to translate application %s: %w", app.Name, err)
		}

		// Merge manifests
		manifests.CRDs = append(manifests.CRDs, appManifests.CRDs...)
		manifests.ConfigMaps = append(manifests.ConfigMaps, appManifests.ConfigMaps...)
		manifests.Services = append(manifests.Services, appManifests.Services...)
		manifests.Workloads = append(manifests.Workloads, appManifests.Workloads...)
		manifests.ResourceQuotas = append(manifests.ResourceQuotas, appManifests.ResourceQuotas...)
		manifests.LimitRanges = append(manifests.LimitRanges, appManifests.LimitRanges...)
		manifests.NetworkPolicies = append(manifests.NetworkPolicies, appManifests.NetworkPolicies...)
		manifests.PVCs = append(manifests.PVCs, appManifests.PVCs...)
	}

	return manifests, nil
}

// generateNamespace creates a namespace manifest.
func (t *Translator) generateNamespace() string {
	return fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: %s
  labels:
    app.kubernetes.io/name: symphony-migrated
    app.kubernetes.io/component: namespace
    quantumhpc.io/scheduler: %s
`, t.namespace, t.scheduler)
}

// generateServiceAccount creates a service account for the application.
func (t *Translator) generateServiceAccount(app *SymphonyApplication) string {
	name := toK8sName(app.Name)
	return fmt.Sprintf(`apiVersion: v1
kind: ServiceAccount
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/component: service-account
    symphony.ibm.com/application: %s
`, name, t.namespace, name, app.Name)
}

// generateRBAC creates role and rolebinding for the service account.
func (t *Translator) generateRBAC(app *SymphonyApplication) ([]string, []string) {
	name := toK8sName(app.Name)

	role := fmt.Sprintf(`apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
rules:
- apiGroups: [""]
  resources: ["configmaps", "secrets", "pods"]
  verbs: ["get", "list", "watch"]
- apiGroups: [""]
  resources: ["pods/log", "pods/exec"]
  verbs: ["get", "create"]
- apiGroups: ["batch"]
  resources: ["jobs"]
  verbs: ["get", "list", "watch", "create"]
`, name, t.namespace, name, app.Name)

	roleBinding := fmt.Sprintf(`apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: %s
subjects:
- kind: ServiceAccount
  name: %s
  namespace: %s
`, name, t.namespace, name, app.Name, name, name, t.namespace)

	return []string{role}, []string{roleBinding}
}

// generateResourceQuota creates resource quota based on Symphony allocation.
func (t *Translator) generateResourceQuota(app *SymphonyApplication) string {
	name := toK8sName(app.Name)
	maxCPU := "4"
	maxMemory := "8Gi"

	// Calculate from services if available
	for _, svc := range app.Services {
		if svc.Resources.MaxCPU > 0 {
			maxCPU = fmt.Sprintf("%d", svc.Resources.MaxCPU/100)
		}
		if svc.Resources.MaxMemory > 0 {
			maxMemory = fmt.Sprintf("%dMi", svc.Resources.MaxMemory)
		}
	}

	return fmt.Sprintf(`apiVersion: v1
kind: ResourceQuota
metadata:
  name: %s-quota
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
    symphony.ibm.com/consumer: %s
spec:
  hard:
    requests.cpu: "%s"
    requests.memory: "%s"
    limits.cpu: "%s"
    limits.memory: "%s"
    persistentvolumeclaims: "10"
`, name, t.namespace, name, app.Name, app.Consumer,
		maxCPU, maxMemory, maxCPU, maxMemory)
}

// generateLimitRange creates limit range for pods.
func (t *Translator) generateLimitRange(app *SymphonyApplication) string {
	name := toK8sName(app.Name)

	return fmt.Sprintf(`apiVersion: v1
kind: LimitRange
metadata:
  name: %s-limits
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
spec:
  limits:
  - default:
      cpu: "500m"
      memory: "512Mi"
    defaultRequest:
      cpu: "250m"
      memory: "256Mi"
  - type: Container
    max:
      cpu: "4"
      memory: "8Gi"
    min:
      cpu: "100m"
      memory: "128Mi"
`, name, t.namespace, name, app.Name)
}

// generateApplicationConfig creates a ConfigMap with application configuration.
func (t *Translator) generateApplicationConfig(app *SymphonyApplication) string {
	name := toK8sName(app.Name)

	return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: %s-config
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
    symphony.ibm.com/consumer: %s
data:
  application.name: "%s"
  application.consumer: "%s"
  application.version: "%s"
  scheduling.policy: "%s"
  scheduling.queue: "%s"
  scheduling.priority: "%d"
  scheduling.gang-scheduling: "%t"
`, name, t.namespace, name, app.Name, app.Consumer,
		app.Name, app.Consumer, app.Version,
		app.Scheduling.Policy, app.Scheduling.QueueName,
		app.Scheduling.Priority, app.Scheduling.GangScheduling)
}

// generateService creates a Kubernetes service for a Symphony service.
func (t *Translator) generateService(app *SymphonyApplication, svc *Service) string {
	svcName := toK8sName(fmt.Sprintf("%s-%s", app.Name, svc.Name))

	return fmt.Sprintf(`apiVersion: v1
kind: Service
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/component: service
    app.kubernetes.io/instance: %s
    symphony.ibm.com/application: %s
    symphony.ibm.com/service: %s
spec:
  type: ClusterIP
  clusterIP: None
  selector:
    app.kubernetes.io/name: %s
    app.kubernetes.io/instance: %s
  ports:
  - name: service
    port: 8080
    protocol: TCP
    targetPort: 8080
`, svcName, t.namespace, svcName, app.Name, app.Name, svc.Name,
		svcName, app.Name)
}

// generateWorkload creates a deployment or job for a Symphony service.
func (t *Translator) generateWorkload(app *SymphonyApplication, svc *Service) (string, error) {
	// Determine workload type based on container type
	if svc.ContainerType == "async" || svc.Instances.MaxInstances > 1 {
		return t.generateDeployment(app, svc)
	}
	return t.generateJob(app, svc)
}

// generateDeployment creates a Deployment for a service.
func (t *Translator) generateDeployment(app *SymphonyApplication, svc *Service) (string, error) {
	name := toK8sName(fmt.Sprintf("%s-%s", app.Name, svc.Name))
	replicas := svc.Instances.InitialInstances
	if replicas < 1 {
		replicas = 1
	}

	// Calculate resource requests/limits
	cpuRequest := "250m"
	memoryRequest := "256Mi"
	cpuLimit := "500m"
	memoryLimit := "512Mi"

	if svc.Resources.MinCPU > 0 {
		cpuRequest = fmt.Sprintf("%dm", svc.Resources.MinCPU)
	}
	if svc.Resources.MinMemory > 0 {
		memoryRequest = fmt.Sprintf("%dMi", svc.Resources.MinMemory)
	}
	if svc.Resources.MaxCPU > 0 {
		cpuLimit = fmt.Sprintf("%dm", svc.Resources.MaxCPU)
	}
	if svc.Resources.MaxMemory > 0 {
		memoryLimit = fmt.Sprintf("%dMi", svc.Resources.MaxMemory)
	}

	// Build environment variables
	envVars := ""
	for _, env := range svc.Environment {
		envVars += fmt.Sprintf("        - name: %s\n          value: \"%s\"\n", env.Name, env.Value)
	}

	// Add GPU resources if specified
	resources := fmt.Sprintf(`        requests:
          cpu: "%s"
          memory: "%s"
        limits:
          cpu: "%s"
          memory: "%s"`, cpuRequest, memoryRequest, cpuLimit, memoryLimit)

	for _, cr := range svc.Resources.CustomResources {
		if strings.ToUpper(cr.Type) == "GPU" {
			// Standard Kubernetes GPU resource naming: vendor.com/gpu
			resources += fmt.Sprintf("\n          %s.com/gpu: \"%d\"", strings.ToLower(cr.Vendor), cr.Count)
		}
	}

	deployment := fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/component: service
    app.kubernetes.io/instance: %s
    symphony.ibm.com/application: %s
    symphony.ibm.com/service: %s
spec:
  replicas: %d
  selector:
    matchLabels:
      app.kubernetes.io/name: %s
      app.kubernetes.io/instance: %s
  template:
    metadata:
      labels:
        app.kubernetes.io/name: %s
        app.kubernetes.io/instance: %s
        app.kubernetes.io/component: service
        symphony.ibm.com/application: %s
        symphony.ibm.com/service: %s
      annotations:
        quantumhpc.io/scheduler: %s
        %s
    spec:
      serviceAccountName: %s
      restartPolicy: Always
%s
      containers:
      - name: %s
        image: %s:latest
        command: ["/bin/sh", "-c"]
        args: ["%s"]
%s
        volumeMounts:
        - name: workdir
          mountPath: /workspace
      volumes:
      - name: workdir
        emptyDir: {}
`,
		name, t.namespace, name, app.Name, app.Name, svc.Name,
		replicas, name, app.Name, name, app.Name, app.Name, svc.Name,
		t.scheduler,
		t.generateSchedulerAnnotations(app, svc),
		toK8sName(app.Name),
		resources,
		name, "symphony-service", svc.Executable,
		envVars,
	)

	return deployment, nil
}

// generateJob creates a Job for a one-time service.
func (t *Translator) generateJob(app *SymphonyApplication, svc *Service) (string, error) {
	name := toK8sName(fmt.Sprintf("%s-%s", app.Name, svc.Name))

	// Calculate resource requests/limits
	cpuRequest := "250m"
	memoryRequest := "256Mi"
	cpuLimit := "500m"
	memoryLimit := "512Mi"

	if svc.Resources.MinCPU > 0 {
		cpuRequest = fmt.Sprintf("%dm", svc.Resources.MinCPU)
	}
	if svc.Resources.MinMemory > 0 {
		memoryRequest = fmt.Sprintf("%dMi", svc.Resources.MinMemory)
	}
	if svc.Resources.MaxCPU > 0 {
		cpuLimit = fmt.Sprintf("%dm", svc.Resources.MaxCPU)
	}
	if svc.Resources.MaxMemory > 0 {
		memoryLimit = fmt.Sprintf("%dMi", svc.Resources.MaxMemory)
	}

	// Build environment variables
	envVars := ""
	for _, env := range svc.Environment {
		envVars += fmt.Sprintf("        - name: %s\n          value: \"%s\"\n", env.Name, env.Value)
	}

	// Add GPU resources if specified
	resources := fmt.Sprintf(`        requests:
          cpu: "%s"
          memory: "%s"
        limits:
          cpu: "%s"
          memory: "%s"`, cpuRequest, memoryRequest, cpuLimit, memoryLimit)

	for _, cr := range svc.Resources.CustomResources {
		if strings.ToUpper(cr.Type) == "GPU" {
			// Standard Kubernetes GPU resource naming: vendor.com/gpu
			resources += fmt.Sprintf("\n          %s.com/gpu: \"%d\"", strings.ToLower(cr.Vendor), cr.Count)
		}
	}

	job := fmt.Sprintf(`apiVersion: batch/v1
kind: Job
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    app.kubernetes.io/component: job
    app.kubernetes.io/instance: %s
    symphony.ibm.com/application: %s
    symphony.ibm.com/service: %s
spec:
  backoffLimit: %d
  activeDeadlineSeconds: %d
  template:
    metadata:
      labels:
        app.kubernetes.io/name: %s
        app.kubernetes.io/instance: %s
        symphony.ibm.com/application: %s
        symphony.ibm.com/service: %s
      annotations:
        quantumhpc.io/scheduler: %s
        %s
    spec:
      serviceAccountName: %s
      restartPolicy: OnFailure
%s
      containers:
      - name: %s
        image: %s:latest
        command: ["/bin/sh", "-c"]
        args: ["%s"]
%s
        volumeMounts:
        - name: workdir
          mountPath: /workspace
      volumes:
      - name: workdir
        emptyDir: {}
`,
		name, t.namespace, name, app.Name, app.Name, svc.Name,
		app.SSMConfig.TaskRetryCount,
		int(app.SSMConfig.SessionDeadline().Seconds()),
		name, app.Name, app.Name, svc.Name,
		t.scheduler,
		t.generateSchedulerAnnotations(app, svc),
		toK8sName(app.Name),
		resources,
		name, "symphony-service", svc.Executable,
		envVars,
	)

	return job, nil
}

// generateSchedulerAnnotations creates scheduler-specific annotations.
func (t *Translator) generateSchedulerAnnotations(app *SymphonyApplication, svc *Service) string {
	var annotations []string

	switch t.scheduler {
	case "volcano":
		if app.Scheduling.GangScheduling {
			annotations = append(annotations,
				"volcano.sh/gang-scheduling: \"true\"",
				"volcano.sh/gang-min-members: \"1\"")
		}
		if app.Scheduling.QueueName != "" {
			annotations = append(annotations,
				fmt.Sprintf("volcano.sh/queue-name: \"%s\"", app.Scheduling.QueueName))
		}
		if app.Scheduling.Priority > 0 {
			annotations = append(annotations,
				fmt.Sprintf("volcano.sh/task-priority: \"%d\"", app.Scheduling.Priority))
		}

	case "kueue":
		annotations = append(annotations,
			"kueue.x-k8s.io/queue-name: "+app.Scheduling.QueueName)
		if app.Scheduling.GangScheduling {
			annotations = append(annotations, "kueue.x-k8s.io/gang-scheduling: \"true\"")
		}

	case "yunikorn":
		if app.Scheduling.QueueName != "" {
			annotations = append(annotations,
				fmt.Sprintf("yunikorn.apache.org/queue-name: \"%s\"", app.Scheduling.QueueName))
		}
		if app.Scheduling.GangScheduling {
			annotations = append(annotations,
				"yunikorn.apache.org/gang-scheduling: \"true\"")
		}

	case "meta":
		// Meta-scheduler uses QuantumHPC custom annotations
		annotations = append(annotations,
			fmt.Sprintf("quantumhpc.io/gang-scheduling: \"%t\"", app.Scheduling.GangScheduling),
			fmt.Sprintf("quantumhpc.io/queue-name: \"%s\"", app.Scheduling.QueueName),
			fmt.Sprintf("quantumhpc.io/priority: \"%d\"", app.Scheduling.Priority),
			fmt.Sprintf("quantumhpc.io/preemptible: \"%t\"", app.Scheduling.Preemptive))
	}

	if len(annotations) == 0 {
		return ""
	}

	return strings.Join(annotations, "\n        ")
}

// generateNetworkPolicy creates a network policy for the application.
func (t *Translator) generateNetworkPolicy(app *SymphonyApplication) string {
	name := toK8sName(app.Name)

	return fmt.Sprintf(`apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: %s-network-policy
  namespace: %s
  labels:
    app.kubernetes.io/name: %s
    symphony.ibm.com/application: %s
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/instance: %s
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: %s
    ports:
    - protocol: TCP
      port: 8080
  egress:
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 53
  - to:
    - namespaceSelector:
        matchLabels:
          name: kube-system
`, name, t.namespace, name, app.Name, app.Name, t.namespace)
}

// SessionDeadline calculates session deadline from SSM config.
func (sm *SessionManagerConfig) SessionDeadline() time.Duration {
	if sm.SessionTimeout == 0 {
		return 24 * time.Hour
	}
	return sm.SessionTimeout
}

// toK8sName converts a Symphony name to a valid Kubernetes resource name.
// Kubernetes names must be lowercase DNS-1123 subdomains:
// - consist of lower case alphanumeric characters, '-' or '.'
// - start with an alphanumeric character
// - end with an alphanumeric character
func toK8sName(name string) string {
	// Convert to lowercase
	result := strings.ToLower(name)

	// Replace invalid characters with hyphens
	result = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			return r
		}
		return '-'
	}, result)

	// Limit to 250 characters first (leave room for prefix/suffix)
	if len(result) > 250 {
		result = result[:250]
	}

	// Ensure it starts with alphanumeric
	if len(result) > 0 && (result[0] == '-' || result[0] == '.') {
		result = "a" + result
	}

	// Ensure it ends with alphanumeric
	if len(result) > 0 {
		last := result[len(result)-1]
		if last == '-' || last == '.' {
			result = result + "a"
		}
	}

	// Final limit to 253 characters
	if len(result) > 253 {
		result = result[:253]
		// After truncation, ensure we still end with alphanumeric
		last := result[len(result)-1]
		if last == '-' || last == '.' {
			result = result + "a"
		}
	}

	return result
}

// RenderTemplate renders a Go template with data.
func RenderTemplate(tmplStr string, data interface{}) (string, error) {
	tmpl, err := template.New("manifest").Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	return buf.String(), nil
}
