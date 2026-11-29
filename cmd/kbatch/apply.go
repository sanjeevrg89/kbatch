package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	"github.com/sanjeevrg89/kbatch/pkg/translate"
	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// Flags for apply command
var (
	applyType       string
	applyNamespace  string
	applyScheduler  string
	applyCloud      string
	applyImage      string
	applyPVC        string
	applyDryRun     bool
	applyWait       bool
	applyContext    string
	applyKubeconfig string
)

var applyCmd = &cobra.Command{
	Use:   "apply [file]",
	Short: "Translate and deploy HPC script to Kubernetes",
	Long: `Translate any HPC job script to a Kubernetes manifest and apply it
directly to your cluster. One command from Slurm script to running workload.

Requires kubectl configured with a valid kubeconfig.

Examples:
  kbatch apply train.sh                     Parse, translate, and deploy
  kbatch apply train.sh --type pytorchjob   Force workload type
  kbatch apply train.sh --namespace ml      Deploy to specific namespace
  kbatch apply train.sh --dry-run           Show what would be applied
  kbatch apply train.sh --wait              Wait for workload to be ready
  kbatch apply train.sh --context prod      Use specific kubeconfig context
  cat job.sh | kbatch apply --type job      Pipe support`,
	Args: cobra.MaximumNArgs(1),
	RunE: runApply,
}

func init() {
	applyCmd.Flags().StringVarP(&applyType, "type", "t", "", "Target K8s workload type (overrides auto-detection)")
	applyCmd.Flags().StringVarP(&applyNamespace, "namespace", "n", "default", "Kubernetes namespace")
	applyCmd.Flags().StringVarP(&applyScheduler, "scheduler", "s", "", "Source scheduler (overrides auto-detection)")
	applyCmd.Flags().StringVar(&applyCloud, "cloud", "generic", "Cloud profile: generic, aws, gcp, azure, coreweave")
	applyCmd.Flags().StringVar(&applyImage, "image", "", "Override default container image")
	applyCmd.Flags().StringVar(&applyPVC, "pvc", "", "Mount a PersistentVolumeClaim at /scratch")
	applyCmd.Flags().BoolVar(&applyDryRun, "dry-run", false, "Show manifest and run kubectl dry-run (server-side)")
	applyCmd.Flags().BoolVar(&applyWait, "wait", false, "Wait for workload to become ready (timeout 10m)")
	applyCmd.Flags().StringVar(&applyContext, "context", "", "kubeconfig context to use")
	applyCmd.Flags().StringVar(&applyKubeconfig, "kubeconfig", "", "Path to kubeconfig file")
}

func runApply(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	// Check for early cancellation
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Validate --type flag if provided
	if applyType != "" {
		if _, ok := translate.WorkloadTypeFromString(applyType); !ok {
			return fmt.Errorf("unknown workload type %q; available: %s",
				applyType, strings.Join(translate.ListSupportedTypes(), ", "))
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

	if applyScheduler != "" {
		applyScheduler = strings.ToLower(applyScheduler)
		if _, ok := registry.Get(applyScheduler); !ok {
			return fmt.Errorf("unknown source scheduler %q; available: %s",
				applyScheduler, strings.Join(registry.List(), ", "))
		}
		sourceScheduler = applyScheduler
		irSpec, err = registry.Parse(applyScheduler, strings.NewReader(scriptBody))
		if err != nil {
			return fmt.Errorf("parse error: %w", err)
		}
		irSpec.SourceScheduler = applyScheduler
	} else {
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

	// Resolve workload type
	workloadType, reason := translate.ResolveWorkloadType(irSpec, applyType)

	// Bridge ir.JobSpec -> slurm.JobSpec for the translate pipeline
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	// Apply framework configuration (namespace, cloud profile, image, PVC)
	fc := translate.DefaultFrameworkConfig()
	if applyNamespace != "" {
		fc.Namespace = applyNamespace
	}
	fc.CloudProfile = applyCloud
	fc.Image = applyImage
	fc.StoragePVC = applyPVC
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

	// Print detection summary to stderr
	recommendation := translate.GetRecommendedTranslator(workloadType)
	fmt.Fprintf(os.Stderr, "--- Detection Summary ---\n")
	fmt.Fprintf(os.Stderr, "Source file:      %s\n", filename)
	fmt.Fprintf(os.Stderr, "Source scheduler: %s\n", sourceScheduler)
	fmt.Fprintf(os.Stderr, "Workload type:    %s (%s)\n", workloadType, reason)
	fmt.Fprintf(os.Stderr, "K8s resource:     %s\n", recommendation)
	fmt.Fprintf(os.Stderr, "Namespace:        %s\n", applyNamespace)
	if applyType != "" {
		fmt.Fprintf(os.Stderr, "Type override:    %s\n", applyType)
	}
	fmt.Fprintf(os.Stderr, "-------------------------\n")

	// Check for cancellation before kubectl
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Verify kubectl is available
	kubectlPath, lookErr := exec.LookPath("kubectl")
	if lookErr != nil {
		return fmt.Errorf("kubectl not found in PATH: %w\nInstall: https://kubernetes.io/docs/tasks/tools/", lookErr)
	}

	// Build kubectl apply args
	kubectlArgs := []string{"apply", "-f", "-"}
	if applyNamespace != "" {
		kubectlArgs = append(kubectlArgs, "-n", applyNamespace)
	}
	if applyContext != "" {
		kubectlArgs = append(kubectlArgs, "--context", applyContext)
	}
	if applyKubeconfig != "" {
		kubectlArgs = append(kubectlArgs, "--kubeconfig", applyKubeconfig)
	}
	if applyDryRun {
		kubectlArgs = append(kubectlArgs, "--dry-run=server")
	}

	// In dry-run mode, also print the manifest
	if applyDryRun {
		fmt.Fprintf(os.Stderr, "\n--- Manifest (dry-run=server) ---\n")
		fmt.Fprint(os.Stdout, string(yamlBytes))
		fmt.Fprintf(os.Stderr, "\n--- kubectl dry-run output ---\n")
	}

	// Run kubectl apply, piping YAML to stdin
	kubectlCmd := exec.CommandContext(ctx, kubectlPath, kubectlArgs...)
	kubectlCmd.Stdin = bytes.NewReader(yamlBytes)
	kubectlCmd.Stdout = os.Stdout
	kubectlCmd.Stderr = os.Stderr

	if runErr := kubectlCmd.Run(); runErr != nil {
		return fmt.Errorf("kubectl apply failed: %w", runErr)
	}

	// If --wait, wait for the workload to become ready
	if applyWait && !applyDryRun {
		kind, name := extractResourceIdentity(obj)
		if kind == "" || name == "" {
			fmt.Fprintf(os.Stderr, "Warning: could not determine resource kind/name for wait\n")
			return nil
		}

		condition := waitConditionForWorkload(workloadType)

		waitArgs := []string{
			"wait",
			"--for=" + condition,
			"--timeout=10m",
			fmt.Sprintf("%s/%s", strings.ToLower(kind), name),
		}
		if applyNamespace != "" {
			waitArgs = append(waitArgs, "-n", applyNamespace)
		}
		if applyContext != "" {
			waitArgs = append(waitArgs, "--context", applyContext)
		}
		if applyKubeconfig != "" {
			waitArgs = append(waitArgs, "--kubeconfig", applyKubeconfig)
		}

		fmt.Fprintf(os.Stderr, "\nWaiting for %s/%s (%s) ...\n", strings.ToLower(kind), name, condition)

		waitCmd := exec.CommandContext(ctx, kubectlPath, waitArgs...)
		waitCmd.Stdout = os.Stdout
		waitCmd.Stderr = os.Stderr

		if waitErr := waitCmd.Run(); waitErr != nil {
			return fmt.Errorf("kubectl wait failed: %w", waitErr)
		}
	}

	return nil
}

// extractResourceIdentity returns the Kubernetes kind and name from a runtime.Object.
func extractResourceIdentity(obj runtime.Object) (string, string) {
	// Get name via ObjectMetaAccessor
	var name string
	if accessor, ok := obj.(metav1.ObjectMetaAccessor); ok {
		meta := accessor.GetObjectMeta()
		name = meta.GetName()
	}

	// Get kind from GVK set on the object (populated by translators)
	kind := obj.GetObjectKind().GroupVersionKind().Kind

	// If GVK Kind is empty, derive from Go type name as fallback.
	// e.g., "*v1.PyTorchJob" -> "PyTorchJob"
	if kind == "" {
		typeName := fmt.Sprintf("%T", obj)
		if idx := strings.LastIndex(typeName, "."); idx >= 0 {
			kind = typeName[idx+1:]
		}
	}

	return kind, name
}

// waitConditionForWorkload returns the kubectl wait condition appropriate for a workload type.
func waitConditionForWorkload(wt slurm.WorkloadType) string {
	switch wt {
	case slurm.WorkloadTypeGenericBatch:
		// Standard K8s Job uses condition=complete
		return "condition=complete"
	case slurm.WorkloadTypeJobSet:
		// Kubernetes JobSet (jobset.x-k8s.io/v1alpha2) uses condition=Completed
		return "condition=Completed"
	case slurm.WorkloadTypeLeaderWorkerSet:
		// LeaderWorkerSet (leaderworkerset.x-k8s.io/v1) uses condition=Available
		return "condition=Available"
	case slurm.WorkloadTypeTrainJob:
		// Kubeflow Trainer v2 (trainer.kubeflow.org/v1alpha1) uses condition=Complete
		return "condition=Complete"
	case slurm.WorkloadTypevLLM:
		// Deployments use condition=available
		return "condition=available"
	case slurm.WorkloadTypeKServe:
		// KServe InferenceService uses condition=Ready
		return "condition=Ready"
	case slurm.WorkloadTypeRayServe:
		// RayService uses condition=Ready
		return "condition=Ready"
	default:
		// Kubeflow training jobs (PyTorchJob, TFJob, MPIJob, etc.),
		// RayJob, DaskJob, SparkApplication all use condition=Succeeded
		return "condition=Succeeded"
	}
}
