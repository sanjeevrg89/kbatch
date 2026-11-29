package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/generator"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/parser"
	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers"
	"github.com/sanjeevrg89/kbatch/pkg/intelligence"
	"github.com/sanjeevrg89/kbatch/pkg/translate"
)

//go:embed static/index.html
var staticFS embed.FS

var (
	registry    *parser.Registry
	genRegistry *generator.GeneratorRegistry
)

func main() {
	port := flag.Int("port", 3000, "HTTP server port")
	flag.Parse()

	// Initialize registries
	registry = schedulers.NewDefaultRegistry()
	genRegistry = schedulers.NewDefaultGeneratorRegistry()

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/health", handleHealth)
	mux.HandleFunc("/ready", handleHealth)
	mux.HandleFunc("/api/parse", handleParse)
	mux.HandleFunc("/api/detect", handleDetect)
	mux.HandleFunc("/api/k8s", handleK8s)
	mux.HandleFunc("/api/intelligence", handleIntelligence)
	mux.HandleFunc("/api/convert", handleConvert)

	addr := fmt.Sprintf(":%d", *port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           cors(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("kbatch Playground listening on http://localhost%s", addr)
	log.Fatal(srv.ListenAndServe())
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// cors wraps a handler with permissive CORS headers for local development.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "index.html not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// --- API types ---

type parseRequest struct {
	Script    string `json:"script"`
	Scheduler string `json:"scheduler,omitempty"`
}

type detectResponse struct {
	Scheduler  string   `json:"scheduler"`
	Confidence float64  `json:"confidence"`
	Reasons    []string `json:"reasons"`
}

type convertRequest struct {
	Script string `json:"script"`
	Target string `json:"target"`
}

type intelligenceResponse struct {
	Optimization *intelligence.OptimizationPlan    `json:"optimization,omitempty"`
	Memory       *intelligence.MemoryPrediction    `json:"memory,omitempty"`
	Security     *intelligence.SecurityScan        `json:"security,omitempty"`
	Cost         *intelligence.CostEstimate        `json:"cost,omitempty"`
	Checkpoint   *intelligence.CheckpointStrategy  `json:"checkpoint,omitempty"`
	Elastic      *intelligence.ElasticConfig       `json:"elastic,omitempty"`
	Carbon       *intelligence.CarbonAwareDecision `json:"carbon,omitempty"`
	WorkloadType string                            `json:"workload_type"`
	Reason       string                            `json:"reason"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// --- Helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func readScript(r *http.Request) (string, string, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return "", "", fmt.Errorf("failed to read body: %w", err)
	}
	defer r.Body.Close()

	var req parseRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return "", "", fmt.Errorf("invalid JSON: %w", err)
	}
	if strings.TrimSpace(req.Script) == "" {
		return "", "", fmt.Errorf("script body is empty")
	}
	return req.Script, req.Scheduler, nil
}

// --- Handlers ---

func handleParse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	script, schedulerName, err := readScript(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if schedulerName != "" {
		spec, parseErr := registry.Parse(schedulerName, strings.NewReader(script))
		if parseErr != nil {
			writeError(w, http.StatusUnprocessableEntity, parseErr.Error())
			return
		}
		spec.SourceScheduler = schedulerName
		writeJSON(w, http.StatusOK, spec)
		return
	}

	result, parseErr := registry.ParseWithDetection(strings.NewReader(script))
	if parseErr != nil {
		writeError(w, http.StatusUnprocessableEntity, parseErr.Error())
		return
	}
	if result.Spec != nil && result.Spec.SourceScheduler == "" {
		result.Spec.SourceScheduler = result.DetectedScheduler
	}
	writeJSON(w, http.StatusOK, result.Spec)
}

func handleDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	script, _, err := readScript(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, detectErr := registry.ParseWithDetection(strings.NewReader(script))
	if detectErr != nil {
		writeJSON(w, http.StatusOK, detectResponse{
			Scheduler:  "unknown",
			Confidence: 0,
			Reasons:    []string{detectErr.Error()},
		})
		return
	}

	writeJSON(w, http.StatusOK, detectResponse{
		Scheduler:  result.DetectedScheduler,
		Confidence: result.ConfidenceScore,
		Reasons:    result.DetectionReasons,
	})
}

func handleK8s(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	script, _, err := readScript(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Parse and detect
	result, parseErr := registry.ParseWithDetection(strings.NewReader(script))
	if parseErr != nil {
		writeError(w, http.StatusUnprocessableEntity, parseErr.Error())
		return
	}
	irSpec := result.Spec
	if irSpec.SourceScheduler == "" {
		irSpec.SourceScheduler = result.DetectedScheduler
	}

	// Resolve workload type and translate
	workloadType, _ := translate.ResolveWorkloadType(irSpec, "")
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	obj, translateErr := translate.TranslateJob(slurmSpec, workloadType)
	if translateErr != nil {
		writeError(w, http.StatusInternalServerError, translateErr.Error())
		return
	}

	yamlBytes, serErr := translate.ToYAMLBytes(obj)
	if serErr != nil {
		writeError(w, http.StatusInternalServerError, serErr.Error())
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(yamlBytes)
}

func handleIntelligence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	script, _, err := readScript(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Parse
	result, parseErr := registry.ParseWithDetection(strings.NewReader(script))
	if parseErr != nil {
		writeError(w, http.StatusUnprocessableEntity, parseErr.Error())
		return
	}
	irSpec := result.Spec
	if irSpec.SourceScheduler == "" {
		irSpec.SourceScheduler = result.DetectedScheduler
	}

	workloadType, reason := translate.ResolveWorkloadType(irSpec, "")
	slurmSpec := translate.IRToSlurmSpec(irSpec)

	// Run all intelligence modules
	plan := intelligence.Optimize(slurmSpec, workloadType)
	mem := intelligence.PredictMemory(slurmSpec, workloadType)
	scan := intelligence.ScanScript(script)
	cost := intelligence.EstimateCost(slurmSpec, workloadType)
	ckpt := intelligence.RecommendCheckpoint(slurmSpec, workloadType, mem)
	elastic := intelligence.RecommendElastic(slurmSpec, workloadType)
	carbon := intelligence.RecommendCarbonAware(slurmSpec, workloadType)

	writeJSON(w, http.StatusOK, intelligenceResponse{
		Optimization: plan,
		Memory:       mem,
		Security:     scan,
		Cost:         cost,
		Checkpoint:   ckpt,
		Elastic:      elastic,
		Carbon:       carbon,
		WorkloadType: workloadType.String(),
		Reason:       reason,
	})
}

func handleConvert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req convertRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(req.Script) == "" {
		writeError(w, http.StatusBadRequest, "script body is empty")
		return
	}
	if strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "target scheduler is required")
		return
	}

	target := strings.ToLower(strings.TrimSpace(req.Target))

	// Validate target generator exists
	if _, ok := genRegistry.Get(target); !ok {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown target scheduler %q; available: %s",
			target, strings.Join(genRegistry.List(), ", ")))
		return
	}

	// Parse source script with auto-detection
	result, parseErr := registry.ParseWithDetection(strings.NewReader(req.Script))
	if parseErr != nil {
		writeError(w, http.StatusUnprocessableEntity, parseErr.Error())
		return
	}
	irSpec := result.Spec
	if irSpec.SourceScheduler == "" {
		irSpec.SourceScheduler = result.DetectedScheduler
	}

	// Generate target script
	genOpts := []generator.GenerateOption{
		generator.WithSourceScheduler(result.DetectedScheduler),
	}
	output, genErr := genRegistry.Generate(target, irSpec, genOpts...)
	if genErr != nil {
		writeError(w, http.StatusInternalServerError, genErr.Error())
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, output)
}
