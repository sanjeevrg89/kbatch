package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/translate"
	"github.com/spf13/cobra"
)

// Flags for k8s command
var (
	k8sType      string
	k8sOutput    string
	k8sNamespace string
	k8sScheduler string
	k8sCloud     string
	k8sImage     string
	k8sPVC       string
	k8sDryRun    bool
)

var k8sCmd = &cobra.Command{
	Use:   "k8s [file]",
	Short: "Convert HPC script to Kubernetes manifest",
	Long: `Convert any HPC job script to a native Kubernetes workload manifest.

Auto-detects the ML framework from script content and generates the appropriate
Kubernetes resource type (PyTorchJob, MPIJob, RayJob, etc.).

Use --type to override auto-detection when the script doesn't contain
framework-specific imports.

Supported target types:
  pytorchjob    Kubeflow PyTorchJob
  tfjob         Kubeflow TFJob
  jaxjob        Kubeflow JAXJob
  mpijob        MPI Operator MPIJob
  xgboostjob    Kubeflow XGBoostJob
  rayjob        KubeRay RayJob
  rayservice    KubeRay RayService
  daskjob       Dask Operator DaskJob
  sparkjob      Spark Operator SparkApplication
  vllm          vLLM Deployment
  kserve        KServe InferenceService
  job           Plain Kubernetes Job

Examples:
  kbatch k8s job.sh                    Auto-detect and generate K8s YAML
  kbatch k8s job.sh --type pytorchjob  Force PyTorchJob output
  kbatch k8s job.sh --type mpijob      Force MPIJob output
  kbatch k8s job.sh -o manifest.yaml   Write to file
  kbatch k8s job.sh --namespace ml     Set namespace
  cat job.sh | kbatch k8s --type job   Read from stdin
  kbatch k8s job.sh --dry-run          Show what would be generated`,
	Args: cobra.MaximumNArgs(1),
	RunE: runK8s,
}

func init() {
	k8sCmd.Flags().StringVarP(&k8sType, "type", "t", "", "Target K8s workload type (overrides auto-detection)")
	k8sCmd.Flags().StringVarP(&k8sOutput, "output", "o", "", "Output file path (default: stdout)")
	k8sCmd.Flags().StringVarP(&k8sNamespace, "namespace", "n", "default", "Kubernetes namespace")
	k8sCmd.Flags().StringVarP(&k8sScheduler, "scheduler", "s", "", "Source scheduler (overrides auto-detection)")
	k8sCmd.Flags().StringVar(&k8sCloud, "cloud", "generic", "Cloud profile: generic, aws, gcp, azure, coreweave")
	k8sCmd.Flags().StringVar(&k8sImage, "image", "", "Override default container image")
	k8sCmd.Flags().StringVar(&k8sPVC, "pvc", "", "Mount a PersistentVolumeClaim at /scratch")
	k8sCmd.Flags().BoolVar(&k8sDryRun, "dry-run", false, "Show detection info and YAML without writing")
}

func runK8s(cmd *cobra.Command, args []string) error {
	// Validate --type flag if provided
	if k8sType != "" {
		if _, ok := translate.WorkloadTypeFromString(k8sType); !ok {
			return fmt.Errorf("unknown workload type %q; available: %s",
				k8sType, strings.Join(translate.ListSupportedTypes(), ", "))
		}
	}

	// Read input from file or stdin
	var content []byte
	var err error
	var filename string
	fromStdin := len(args) == 0

	if fromStdin {
		filename = "stdin"
		content, err = io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("failed to read from stdin: %w", err)
		}
	} else {
		filename = args[0]
		f, openErr := os.Open(filename)
		if openErr != nil {
			return fmt.Errorf("cannot open file %q: %w", filename, openErr)
		}
		defer f.Close()
		content, err = io.ReadAll(f)
		if err != nil {
			return fmt.Errorf("failed to read file %q: %w", filename, err)
		}
	}

	scriptBody := string(content)

	// Parse with registry (auto-detect or explicit scheduler)
	var sourceScheduler string
	var irSpec *ir.JobSpec

	if k8sScheduler != "" {
		// Explicit source scheduler
		k8sScheduler = strings.ToLower(k8sScheduler)
		if _, ok := registry.Get(k8sScheduler); !ok {
			return fmt.Errorf("unknown source scheduler %q; available: %s",
				k8sScheduler, strings.Join(registry.List(), ", "))
		}
		sourceScheduler = k8sScheduler
		irSpec, err = registry.Parse(k8sScheduler, strings.NewReader(scriptBody))
		if err != nil {
			return fmt.Errorf("parse error: %w", err)
		}
		irSpec.SourceScheduler = k8sScheduler
	} else {
		// Auto-detect source scheduler
		result, detectErr := registry.ParseWithDetection(strings.NewReader(scriptBody))
		if detectErr != nil {
			return fmt.Errorf("failed to detect source scheduler: %w", detectErr)
		}
		sourceScheduler = result.DetectedScheduler
		irSpec = result.Spec
		if irSpec.SourceScheduler == "" {
			irSpec.SourceScheduler = sourceScheduler
		}
	}

	// Resolve workload type with priority:
	// 1. User --type flag  2. Extensions["workloadType"]  3. Auto-detect from script body
	workloadType, reason := translate.ResolveWorkloadType(irSpec, k8sType)

	// Bridge ir.JobSpec -> slurm.JobSpec for the translate pipeline
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	// Apply framework configuration (namespace, cloud profile, image, PVC)
	fc := translate.DefaultFrameworkConfig()
	if k8sNamespace != "" {
		fc.Namespace = k8sNamespace
	}
	fc.CloudProfile = k8sCloud
	fc.Image = k8sImage
	fc.StoragePVC = k8sPVC
	translate.SetFrameworkConfig(fc)
	defer translate.SetFrameworkConfig(nil)

	// Translate to Kubernetes object
	obj, translateErr := translate.TranslateJob(slurmSpec, workloadType)
	if translateErr != nil {
		return fmt.Errorf("translation error: %w", translateErr)
	}

	// Serialize to YAML
	yamlBytes, serErr := translate.ToYAMLBytes(obj)
	if serErr != nil {
		return fmt.Errorf("YAML serialization error: %w", serErr)
	}

	// Dry-run: print detection summary before YAML
	if k8sDryRun {
		recommendation := translate.GetRecommendedTranslator(workloadType)
		fmt.Fprintf(os.Stderr, "--- Detection Summary ---\n")
		fmt.Fprintf(os.Stderr, "Source file:      %s\n", filename)
		fmt.Fprintf(os.Stderr, "Source scheduler: %s\n", sourceScheduler)
		fmt.Fprintf(os.Stderr, "Workload type:    %s (%s)\n", workloadType, reason)
		fmt.Fprintf(os.Stderr, "K8s resource:     %s\n", recommendation)
		fmt.Fprintf(os.Stderr, "Namespace:        %s\n", k8sNamespace)
		if k8sType != "" {
			fmt.Fprintf(os.Stderr, "Type override:    %s\n", k8sType)
		}
		fmt.Fprintf(os.Stderr, "-------------------------\n")
	}

	// Output YAML to file or stdout
	if k8sOutput != "" && !k8sDryRun {
		if writeErr := os.WriteFile(k8sOutput, yamlBytes, 0644); writeErr != nil {
			return fmt.Errorf("failed to write output file %q: %w", k8sOutput, writeErr)
		}
		fmt.Fprintf(os.Stderr, "Wrote %s manifest to %s\n",
			translate.GetRecommendedTranslator(workloadType), k8sOutput)
	} else {
		fmt.Print(string(yamlBytes))
	}

	return nil
}
