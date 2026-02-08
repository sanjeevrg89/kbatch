// Package symphony provides IBM Spectrum Symphony to Kubernetes migration toolkit.
//
// This package enables enterprises to migrate from legacy IBM Symphony workloads
// to modern Kubernetes-based orchestration. It supports:
//
//   - Parsing Symphony XML application profiles and deployment descriptors
//   - Generating Kubernetes manifests (CRDs, Jobs, Services, ConfigMaps)
//   - Translating SOAM programming model to Kubernetes operators
//   - Converting EGO resource allocation to Kubernetes ResourceQuota/LimitRange
//   - CLI tools for analysis, validation, and migration execution
//
// Architecture Overview:
//
//	Symphony Application Profile (XML)
//	      ↓
//	Parser (profile.go)
//	      ↓
//	Internal Representation (Application, Service, Resources)
//	      ↓
//	Translator (translator.go)
//	      ↓
//	Kubernetes Manifests (YAML)
//	      ↓
//	Meta-Scheduler Integration (pkg/meta)
//
// Key Components:
//
//   - Parser: Reads Symphony XML files (application profiles, deployment.xml, sd.xml)
//   - Translator: Converts Symphony concepts to K8s equivalents
//   - Generator: Creates Kubernetes YAML manifests
//   - Validator: Ensures migration readiness and compatibility
//   - Migrator: Orchestrates the actual migration process
//
// Symphony to Kubernetes Mapping:
//
//	| Symphony Component       | Kubernetes Equivalent        |
//	|--------------------------|------------------------------|
//	| Application Profile (XML)| SymphonyJob CRD              |
//	| Service                  | Job/CronJob                  |
//	| Session Manager (SSM)    | Job Controller               |
//	| Service Instance Manager | ReplicaSet/Deployment        |
//	| Consumer                 | Namespace/Project            |
//	| Provider                 | Node                         |
//	| EGO Resource Allocation  | ResourceQuota/LimitRange     |
//	| deployment.xml           | PodSpec                      |
//	| sd.xml                   | Container definition         |
//
// Usage:
//
//	// Parse a Symphony application profile
//	profile, err := symphony.ParseProfile("SampleApp.xml")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Translate to Kubernetes
//	k8sManifests, err := symphony.TranslateToKubernetes(profile)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Apply to cluster
//	err = symphony.ApplyManifests(context.Background(), k8sManifests)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
// CLI Tool:
//
//	symphony2k8s analyze --cluster /path/to/symphony
//	symphony2k8s generate --app Profile.xml --output ./k8s/
//	symphony2k8s validate --source symphony://cluster --dest k8s://cluster
//	symphony2k8s migrate --parallel 10
//
// Sources:
//   - IBM Spectrum Symphony Documentation: https://www.ibm.com/docs/en/spectrum-symphony/7.3.2
//   - IBM Symphony Operator: https://github.com/IBM/ibm-spectrum-symphony-operator
//   - Application Profile Reference: https://www.ibm.com/docs/en/spectrum-symphony/7.3.2?topic=reference-application-profile
//   - SOAM Programming: https://www.ibm.com/docs/en/spectrum-symphony/7.3.2?topic=sampleapp-your-first-spectrum-symphony-c-service
package symphony
