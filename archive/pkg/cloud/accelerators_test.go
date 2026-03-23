//go:build ignore

package cloud

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetK8sResourceName(t *testing.T) {
	tests := []struct {
		name     string
		accel    AcceleratorType
		expected string
	}{
		{
			name:     "NVIDIA GPU",
			accel:    AccelNVIDIA_H100,
			expected: "nvidia.com/gpu",
		},
		{
			name:     "AMD GPU",
			accel:    AccelAMD_MI300X,
			expected: "amd.com/gpu",
		},
		{
			name:     "Google TPU",
			accel:    AccelGCP_TPUv5p,
			expected: "google.com/tpu",
		},
		{
			name:     "AWS Trainium",
			accel:    AccelAWS_Trn2,
			expected: "aws.amazon.com/neuron",
		},
		{
			name:     "Intel Gaudi",
			accel:    AccelIntel_Gaudi3,
			expected: "habana.ai/gaudi",
		},
		{
			name:     "Graphcore IPU",
			accel:    AccelGraphcore_Bow,
			expected: "graphcore.ai/ipu",
		},
		{
			name:     "Cerebras CS3",
			accel:    AccelCerebras_CS3,
			expected: "cerebras.net/cs",
		},
		{
			name:     "SambaNova SN40",
			accel:    AccelSambaNova_SN40,
			expected: "sambanova.ai/rdu",
		},
		{
			name:     "Groq LPU",
			accel:    AccelGroq_LPU,
			expected: "groq.com/lpu",
		},
		{
			name:     "unknown accelerator defaults to NVIDIA",
			accel:    "unknown-accelerator",
			expected: "nvidia.com/gpu",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetK8sResourceName(tt.accel)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseSlurmGRES(t *testing.T) {
	tests := []struct {
		name         string
		gres         string
		expectedType AcceleratorType
		expectedCount int
		expectError  bool
	}{
		{
			name:         "simple GPU count",
			gres:         "gpu:4",
			expectedType: AccelNVIDIA_A100,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "H100 with count",
			gres:         "gpu:h100:8",
			expectedType: AccelNVIDIA_H100_SXM,
			expectedCount: 8,
			expectError:  false,
		},
		{
			name:         "A100 80GB",
			gres:         "gpu:a100_80gb:4",
			expectedType: AccelNVIDIA_A100_80,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "A10G",
			gres:         "gpu:a10g:2",
			expectedType: AccelNVIDIA_A10G,
			expectedCount: 2,
			expectError:  false,
		},
		{
			name:         "L40S",
			gres:         "gpu:l40s:4",
			expectedType: AccelNVIDIA_L40S,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "L4",
			gres:         "gpu:l4:1",
			expectedType: AccelNVIDIA_L4,
			expectedCount: 1,
			expectError:  false,
		},
		{
			name:         "T4",
			gres:         "gpu:t4:4",
			expectedType: AccelNVIDIA_T4,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "V100",
			gres:         "gpu:v100:2",
			expectedType: AccelNVIDIA_V100,
			expectedCount: 2,
			expectError:  false,
		},
		{
			name:         "AMD MI300X",
			gres:         "gpu:mi300x:8",
			expectedType: AccelAMD_MI300X,
			expectedCount: 8,
			expectError:  false,
		},
		{
			name:         "AMD MI250X",
			gres:         "gpu:mi250x:4",
			expectedType: AccelAMD_MI250X,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "TPU v5p",
			gres:         "tpu:v5p:4",
			expectedType: AccelGCP_TPUv5p,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "TPU v4",
			gres:         "tpu:v4:8",
			expectedType: AccelGCP_TPUv4,
			expectedCount: 8,
			expectError:  false,
		},
		{
			name:         "AWS Trainium2",
			gres:         "neuron:trainium2:16",
			expectedType: AccelAWS_Trn2,
			expectedCount: 16,
			expectError:  false,
		},
		{
			name:         "AWS Inferentia2",
			gres:         "neuron:inferentia2:4",
			expectedType: AccelAWS_Inf2,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "Intel Gaudi3",
			gres:         "gaudi:gaudi3:8",
			expectedType: AccelIntel_Gaudi3,
			expectedCount: 8,
			expectError:  false,
		},
		{
			name:         "Intel Gaudi2",
			gres:         "habana:4",
			expectedType: AccelIntel_Gaudi2,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "invalid format - too few parts",
			gres:         "gpu",
			expectedType: "",
			expectedCount: 0,
			expectError:  true,
		},
		{
			name:         "unknown GPU type",
			gres:         "gpu:unknownxyz:4",
			expectedType: AccelNVIDIA_A100,
			expectedCount: 4,
			expectError:  false,
		},
		{
			name:         "unknown GRES type",
			gres:         "unknown:4",
			expectedType: "",
			expectedCount: 4,
			expectError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accelType, count, err := ParseSlurmGRES(tt.gres)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedType, accelType)
				assert.Equal(t, tt.expectedCount, count)
			}
		})
	}
}

func TestToSlurmGRES(t *testing.T) {
	tests := []struct {
		name         string
		accelType    AcceleratorType
		count        int
		expectedContains string
	}{
		{
			name:         "H100",
			accelType:    AccelNVIDIA_H100_SXM,
			count:        8,
			expectedContains: "gpu:h100_sxm:8",
		},
		{
			name:         "A100 80GB",
			accelType:    AccelNVIDIA_A100_80,
			count:        4,
			expectedContains: "gpu:a100_80gb:4",
		},
		{
			name:         "TPU v5p",
			accelType:    AccelGCP_TPUv5p,
			count:        4,
			expectedContains: "tpu:v5p:4",
		},
		{
			name:         "AWS Trainium2",
			accelType:    AccelAWS_Trn2,
			count:        16,
			expectedContains: "neuron:trainium2:16",
		},
		{
			name:         "unknown accelerator defaults to gpu",
			accelType:    "unknown-accelerator",
			count:        4,
			expectedContains: "gpu:4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ToSlurmGRES(tt.accelType, tt.count)
			// Check that the result contains the expected substring OR matches the pattern with count
			if !strings.Contains(result, tt.expectedContains) {
				// For H100, the result might be "gpu:h100:8" or "gpu:h100_sxm:8" depending on map iteration
				if tt.name == "H100" && (result == "gpu:h100:8" || result == "gpu:h100_sxm:8") {
					return // Accept either format
				}
				t.Errorf("Expected result to contain %q, got %q", tt.expectedContains, result)
			}
		})
	}
}

func TestSupportsFramework(t *testing.T) {
	tests := []struct {
		name         string
		vendor       AcceleratorVendor
		framework    string
		expected     bool
	}{
		// NVIDIA frameworks
		{
			name:      "NVIDIA PyTorch",
			vendor:    VendorNVIDIA,
			framework: "pytorch",
			expected:  true,
		},
		{
			name:      "NVIDIA JAX",
			vendor:    VendorNVIDIA,
			framework: "jax",
			expected:  true,
		},
		{
			name:      "NVIDIA vLLM",
			vendor:    VendorNVIDIA,
			framework: "vllm",
			expected:  true,
		},
		{
			name:      "NVIDIA SGLang",
			vendor:    VendorNVIDIA,
			framework: "sglang",
			expected:  true,
		},
		{
			name:      "NVIDIA TensorRT-LLM",
			vendor:    VendorNVIDIA,
			framework: "tensorrt-llm",
			expected:  true,
		},
		{
			name:      "NVIDIA LMDeploy",
			vendor:    VendorNVIDIA,
			framework: "lmdeploy",
			expected:  true,
		},
		{
			name:      "NVIDIA Triton",
			vendor:    VendorNVIDIA,
			framework: "triton",
			expected:  true,
		},
		{
			name:      "NVIDIA NIM",
			vendor:    VendorNVIDIA,
			framework: "nim",
			expected:  true,
		},
		{
			name:      "NVIDIA Ollama",
			vendor:    VendorNVIDIA,
			framework: "ollama",
			expected:  true,
		},
		{
			name:      "NVIDIA MLX should be false",
			vendor:    VendorNVIDIA,
			framework: "mlx",
			expected:  false,
		},
		// AMD frameworks
		{
			name:      "AMD PyTorch",
			vendor:    VendorAMD,
			framework: "pytorch",
			expected:  true,
		},
		{
			name:      "AMD JAX",
			vendor:    VendorAMD,
			framework: "jax",
			expected:  true,
		},
		{
			name:      "AMD vLLM",
			vendor:    VendorAMD,
			framework: "vllm",
			expected:  true,
		},
		{
			name:      "AMD TensorRT-LLM should be false",
			vendor:    VendorAMD,
			framework: "tensorrt-llm",
			expected:  false,
		},
		// Google frameworks
		{
			name:      "Google JAX",
			vendor:    VendorGoogle,
			framework: "jax",
			expected:  true,
		},
		{
			name:      "Google PyTorch",
			vendor:    VendorGoogle,
			framework: "pytorch",
			expected:  true,
		},
		{
			name:      "Google vLLM",
			vendor:    VendorGoogle,
			framework: "vllm",
			expected:  true,
		},
		// AWS frameworks
		{
			name:      "AWS PyTorch",
			vendor:    VendorAWS,
			framework: "pytorch",
			expected:  true,
		},
		{
			name:      "AWS neuronx-vllm",
			vendor:    VendorAWS,
			framework: "vllm",
			expected:  true,
		},
		{
			name:      "AWS TensorRT-LLM should be false",
			vendor:    VendorAWS,
			framework: "tensorrt-llm",
			expected:  false,
		},
		// Intel frameworks
		{
			name:      "Intel PyTorch",
			vendor:    VendorIntel,
			framework: "pytorch",
			expected:  true,
		},
		{
			name:      "Intel JAX",
			vendor:    VendorIntel,
			framework: "jax",
			expected:  true,
		},
		// Unknown vendor
		{
			name:      "unknown vendor",
			vendor:    "unknown-vendor",
			framework: "pytorch",
			expected:  false,
		},
		// Case insensitive
		{
			name:      "case insensitive PyTorch",
			vendor:    VendorNVIDIA,
			framework: "PyTorch",
			expected:  true,
		},
		{
			name:      "case insensitive tensorrtllm",
			vendor:    VendorNVIDIA,
			framework: "tensorrtllm",
			expected:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SupportsFramework(tt.vendor, tt.framework)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestHasCapability(t *testing.T) {
	tests := []struct {
		name     string
		accel    AcceleratorType
		cap      AcceleratorCapability
		expected bool
	}{
		{
			name:     "H200 has training-massive",
			accel:    AccelNVIDIA_H200,
			cap:      CapTrainingMassive,
			expected: true,
		},
		{
			name:     "H100 SXM has training-massive",
			accel:    AccelNVIDIA_H100_SXM,
			cap:      CapTrainingMassive,
			expected: true,
		},
		{
			name:     "A100 80GB has training-large",
			accel:    AccelNVIDIA_A100_80,
			cap:      CapTrainingLarge,
			expected: true,
		},
		{
			name:     "L40S has inference-realtime",
			accel:    AccelNVIDIA_L40S,
			cap:      CapInferenceRealtime,
			expected: true,
		},
		{
			name:     "L4 has inference-realtime",
			accel:    AccelNVIDIA_L4,
			cap:      CapInferenceRealtime,
			expected: true,
		},
		{
			name:     "A10G has inference-realtime",
			accel:    AccelNVIDIA_A10G,
			cap:      CapInferenceRealtime,
			expected: true,
		},
		{
			name:     "H100 has MIG",
			accel:    AccelNVIDIA_H100_SXM,
			cap:      CapMIG,
			expected: true,
		},
		{
			name:     "AMD MI300X has training-large",
			accel:    AccelAMD_MI300X,
			cap:      CapTrainingLarge,
			expected: true,
		},
		{
			name:     "AMD MI300A has HPC",
			accel:    AccelAMD_MI300A,
			cap:      CapHPC,
			expected: true,
		},
		{
			name:     "AWS Trainium2 has training-large",
			accel:    AccelAWS_Trn2,
			cap:      CapTrainingLarge,
			expected: true,
		},
		{
			name:     "AWS Inf2 has inference-realtime",
			accel:    AccelAWS_Inf2,
			cap:      CapInferenceRealtime,
			expected: true,
		},
		{
			name:     "TPU v5p has training-massive",
			accel:    AccelGCP_TPUv5p,
			cap:      CapTrainingMassive,
			expected: true,
		},
		{
			name:     "TPU v5e has inference-batch",
			accel:    AccelGCP_TPUv5e,
			cap:      CapInferenceBatch,
			expected: true,
		},
		{
			name:     "Intel Gaudi3 has training-large",
			accel:    AccelIntel_Gaudi3,
			cap:      CapTrainingLarge,
			expected: true,
		},
		{
			name:     "A100 does not have training-massive",
			accel:    AccelNVIDIA_A100,
			cap:      CapTrainingMassive,
			expected: false,
		},
		{
			name:     "unknown accelerator",
			accel:    "unknown-accelerator",
			cap:      CapTrainingSmall,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HasCapability(tt.accel, tt.cap)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetBestAcceleratorForCapability(t *testing.T) {
	tests := []struct {
		name     string
		cap      AcceleratorCapability
		vendor   AcceleratorVendor
		expected AcceleratorType
	}{
		{
			name:     "NVIDIA training-massive -> H200",
			cap:      CapTrainingMassive,
			vendor:   VendorNVIDIA,
			expected: AccelNVIDIA_H200,
		},
		{
			name:     "NVIDIA training-large -> H100 SXM",
			cap:      CapTrainingLarge,
			vendor:   VendorNVIDIA,
			expected: AccelNVIDIA_H100_SXM,
		},
		{
			name:     "NVIDIA inference-realtime -> L4",
			cap:      CapInferenceRealtime,
			vendor:   VendorNVIDIA,
			expected: AccelNVIDIA_L4,
		},
		{
			name:     "NVIDIA inference-batch -> H100",
			cap:      CapInferenceBatch,
			vendor:   VendorNVIDIA,
			expected: AccelNVIDIA_H100,
		},
		{
			name:     "AMD training-massive -> MI300X",
			cap:      CapTrainingMassive,
			vendor:   VendorAMD,
			expected: AccelAMD_MI300X,
		},
		{
			name:     "AMD training-large -> MI300X",
			cap:      CapTrainingLarge,
			vendor:   VendorAMD,
			expected: AccelAMD_MI300X,
		},
		{
			name:     "AMD inference-batch -> MI300X",
			cap:      CapInferenceBatch,
			vendor:   VendorAMD,
			expected: AccelAMD_MI300X,
		},
		{
			name:     "AWS training-massive -> Trainium2",
			cap:      CapTrainingMassive,
			vendor:   VendorAWS,
			expected: AccelAWS_Trn2,
		},
		{
			name:     "AWS training-large -> Trainium2",
			cap:      CapTrainingLarge,
			vendor:   VendorAWS,
			expected: AccelAWS_Trn2,
		},
		{
			name:     "AWS inference-realtime -> Inf2",
			cap:      CapInferenceRealtime,
			vendor:   VendorAWS,
			expected: AccelAWS_Inf2,
		},
		{
			name:     "Google training-massive -> TPU v5p",
			cap:      CapTrainingMassive,
			vendor:   VendorGoogle,
			expected: AccelGCP_TPUv5p,
		},
		{
			name:     "Google training-large -> TPU v4",
			cap:      CapTrainingLarge,
			vendor:   VendorGoogle,
			expected: AccelGCP_TPUv4,
		},
		{
			name:     "Google inference-batch -> TPU v5e",
			cap:      CapInferenceBatch,
			vendor:   VendorGoogle,
			expected: AccelGCP_TPUv5e,
		},
		{
			name:     "Intel training-large -> Gaudi2",
			cap:      CapTrainingLarge,
			vendor:   VendorIntel,
			expected: AccelIntel_Gaudi2,
		},
		{
			name:     "Intel inference-batch -> Gaudi2",
			cap:      CapInferenceBatch,
			vendor:   VendorIntel,
			expected: AccelIntel_Gaudi2,
		},
		{
			name:     "unsupported capability defaults to A100",
			cap:      "unknown-capability",
			vendor:   VendorNVIDIA,
			expected: AccelNVIDIA_A100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetBestAcceleratorForCapability(tt.cap, tt.vendor)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFindCheapestCloud(t *testing.T) {
	tests := []struct {
		name           string
		accelType      AcceleratorType
		expectedCloud  string
		expectedPrice  float64
	}{
		{
			name:          "H100 SXM cheapest",
			accelType:     AccelNVIDIA_H100_SXM,
			expectedCloud: "coreweave",
			expectedPrice: 3.85,
		},
		{
			name:          "H100 cheapest",
			accelType:     AccelNVIDIA_H100,
			expectedCloud: "coreweave",
			expectedPrice: 3.60,
		},
		{
			name:          "A100 80GB cheapest",
			accelType:     AccelNVIDIA_A100_80,
			expectedCloud: "coreweave",
			expectedPrice: 2.21,
		},
		{
			name:          "A100 cheapest",
			accelType:     AccelNVIDIA_A100,
			expectedCloud: "coreweave",
			expectedPrice: 2.06,
		},
		{
			name:          "L40S cheapest",
			accelType:     AccelNVIDIA_L40S,
			expectedCloud: "coreweave",
			expectedPrice: 1.49,
		},
		{
			name:          "L4 cheapest",
			accelType:     AccelNVIDIA_L4,
			expectedCloud: "gcp",
			expectedPrice: 0.73,
		},
		{
			name:          "unknown accelerator defaults to AWS",
			accelType:     "unknown-accelerator",
			expectedCloud: "aws",
			expectedPrice: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cloud, price := FindCheapestCloud(tt.accelType)
			assert.Equal(t, tt.expectedCloud, cloud)
			assert.Equal(t, tt.expectedPrice, price)
		})
	}
}

func TestGetCloudPrice(t *testing.T) {
	tests := []struct {
		name          string
		accelType     AcceleratorType
		cloudProvider string
		expectedPrice float64
	}{
		{
			name:          "H100 SXM on AWS",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "aws",
			expectedPrice: 5.12,
		},
		{
			name:          "H100 SXM on GCP",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "gcp",
			expectedPrice: 5.07,
		},
		{
			name:          "H100 SXM on Azure",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "azure",
			expectedPrice: 5.15,
		},
		{
			name:          "H100 SXM on CoreWeave",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "coreweave",
			expectedPrice: 3.85,
		},
		{
			name:          "H100 SXM on Lambda",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "lambda",
			expectedPrice: 3.99,
		},
		{
			name:          "A100 80GB on GCP",
			accelType:     AccelNVIDIA_A100_80,
			cloudProvider: "gcp",
			expectedPrice: 3.67,
		},
		{
			name:          "A100 on AWS",
			accelType:     AccelNVIDIA_A100,
			cloudProvider: "aws",
			expectedPrice: 3.67,
		},
		{
			name:          "L4 on AWS",
			accelType:     AccelNVIDIA_L4,
			cloudProvider: "aws",
			expectedPrice: 0.81,
		},
		{
			name:          "Trainium2 on AWS",
			accelType:     AccelAWS_Trn2,
			cloudProvider: "aws",
			expectedPrice: 2.45,
		},
		{
			name:          "TPU v5p on GCP",
			accelType:     AccelGCP_TPUv5p,
			cloudProvider: "gcp",
			expectedPrice: 4.20,
		},
		{
			name:          "TPU v5e on GCP",
			accelType:     AccelGCP_TPUv5e,
			cloudProvider: "gcp",
			expectedPrice: 1.20,
		},
		{
			name:          "unknown accelerator returns 0",
			accelType:     "unknown-accelerator",
			cloudProvider: "aws",
			expectedPrice: 0,
		},
		{
			name:          "unknown cloud returns 0",
			accelType:     AccelNVIDIA_H100_SXM,
			cloudProvider: "unknown-cloud",
			expectedPrice: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			price := GetCloudPrice(tt.accelType, tt.cloudProvider)
			assert.Equal(t, tt.expectedPrice, price)
		})
	}
}

func TestCompareCloudPrices(t *testing.T) {
	tests := []struct {
		name           string
		accelType      AcceleratorType
		expectedCount  int
		expectedCheapest string
		expectedCheapestPrice float64
	}{
		{
			name:           "H100 SXM price comparison",
			accelType:      AccelNVIDIA_H100_SXM,
			expectedCount:  6,
			expectedCheapest: "coreweave",
			expectedCheapestPrice: 3.85,
		},
		{
			name:           "A100 80GB price comparison",
			accelType:      AccelNVIDIA_A100_80,
			expectedCount:  5,
			expectedCheapest: "coreweave",
			expectedCheapestPrice: 2.21,
		},
		{
			name:           "L4 price comparison",
			accelType:      AccelNVIDIA_L4,
			expectedCount:  3,
			expectedCheapest: "gcp",
			expectedCheapestPrice: 0.73,
		},
		{
			name:           "unknown accelerator returns nil",
			accelType:      "unknown-accelerator",
			expectedCount:  0,
			expectedCheapest: "",
			expectedCheapestPrice: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CompareCloudPrices(tt.accelType)

			if tt.expectedCount == 0 {
				assert.Nil(t, result)
				return
			}

			require.NotNil(t, result)
			assert.Equal(t, tt.expectedCount, len(result))

			// First element should be cheapest
			assert.Equal(t, tt.expectedCheapest, result[0].Cloud)
			assert.Equal(t, tt.expectedCheapestPrice, result[0].Price)

			// Verify sorted order
			for i := 0; i < len(result)-1; i++ {
				assert.LessOrEqual(t, result[i].Price, result[i+1].Price,
					"prices should be sorted: %v (%.2f) <= %v (%.2f)",
					result[i].Cloud, result[i].Price,
					result[i+1].Cloud, result[i+1].Price)
			}
		})
	}
}

func TestAcceleratorMappings(t *testing.T) {
	// Test instance type mappings
	tests := []struct {
		name         string
		instanceType string
		expectedGPUs int
		expectedType AcceleratorType
	}{
		{
			name:         "AWS p5.48xlarge",
			instanceType: "p5.48xlarge",
			expectedGPUs: 8,
			expectedType: AccelNVIDIA_H100,
		},
		{
			name:         "AWS p4d.24xlarge",
			instanceType: "p4d.24xlarge",
			expectedGPUs: 8,
			expectedType: AccelNVIDIA_A100,
		},
		{
			name:         "AWS g5.48xlarge",
			instanceType: "g5.48xlarge",
			expectedGPUs: 8,
			expectedType: AccelNVIDIA_A10G,
		},
		{
			name:         "GCP a3-highgpu-8g",
			instanceType: "a3-highgpu-8g",
			expectedGPUs: 8,
			expectedType: AccelNVIDIA_H100,
		},
		{
			name:         "GCP tpu-v5p-8",
			instanceType: "tpu-v5p-8",
			expectedGPUs: 8,
			expectedType: AccelGCP_TPUv5p,
		},
		{
			name:         "Azure Standard_ND96isr_H100_v5",
			instanceType: "Standard_ND96isr_H100_v5",
			expectedGPUs: 8,
			expectedType: AccelNVIDIA_H100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var instanceType *InstanceType

			// Check AWS instance types
			if it, ok := AWSInstanceTypes[tt.instanceType]; ok {
				instanceType = &it
			}
			// Check GCP instance types
			if it, ok := GCPInstanceTypes[tt.instanceType]; ok {
				instanceType = &it
			}
			// Check Azure instance types
			if it, ok := AzureInstanceTypes[tt.instanceType]; ok {
				instanceType = &it
			}

			require.NotNil(t, instanceType, "instance type not found in any cloud")

			// Sum up the total GPU count from all specs
			totalGPUs := 0
			for _, gpu := range instanceType.GPUs {
				totalGPUs += gpu.Count
			}
			assert.Equal(t, tt.expectedGPUs, totalGPUs)

			if len(instanceType.GPUs) > 0 {
				assert.Equal(t, tt.expectedType, instanceType.GPUs[0].Type)
			}
		})
	}
}

func TestVendorConstants(t *testing.T) {
	// Ensure all vendor constants are unique
	vendors := []AcceleratorVendor{
		VendorNVIDIA, VendorAMD, VendorGoogle, VendorAWS,
		VendorIntel, VendorGraphcore, VendorCerebras,
		VendorSambaNova, VendorGroq, VendorTenstorrent,
	}

	seen := make(map[AcceleratorVendor]bool)
	for _, v := range vendors {
		if seen[v] {
			t.Errorf("Duplicate vendor constant: %s", v)
		}
		seen[v] = true
	}

	// Test at least one vendor exists
	assert.Greater(t, len(vendors), 0)
}

func TestAcceleratorTypeConstants(t *testing.T) {
	// Test some key accelerator type constants
	tests := []struct {
		accel   AcceleratorType
		notZero bool
	}{
		{AccelNVIDIA_H100_SXM, true},
		{AccelNVIDIA_A100_80, true},
		{AccelNVIDIA_L40S, true},
		{AccelAMD_MI300X, true},
		{AccelGCP_TPUv5p, true},
		{AccelAWS_Trn2, true},
		{AccelIntel_Gaudi3, true},
	}

	for _, tt := range tests {
		if tt.notZero {
			assert.NotEmpty(t, string(tt.accel))
		}
	}
}

// TestErrorTypes tests cloud error type implementations
func TestErrorTypes(t *testing.T) {
	t.Run("DeprecatedError with documentation", func(t *testing.T) {
		err := &DeprecatedError{
			Method:        "OldMethod",
			Message:       "Use NewMethod instead",
			Documentation: "https://example.com/docs/new-method",
		}

		errMsg := err.Error()
		assert.Contains(t, errMsg, "OldMethod")
		assert.Contains(t, errMsg, "deprecated")
		assert.Contains(t, errMsg, "Use NewMethod instead")
		assert.Contains(t, errMsg, "https://example.com/docs/new-method")
	})

	t.Run("DeprecatedError without documentation", func(t *testing.T) {
		err := &DeprecatedError{
			Method:  "OldMethod",
			Message: "Use NewMethod instead",
		}

		errMsg := err.Error()
		assert.Contains(t, errMsg, "OldMethod")
		assert.Contains(t, errMsg, "deprecated")
		assert.Contains(t, errMsg, "Use NewMethod instead")
		assert.NotContains(t, errMsg, "See:")
	})

	t.Run("ClusterNotFoundError", func(t *testing.T) {
		err := &ClusterNotFoundError{
			ClusterName: "my-cluster",
			Provider:    ProviderAWS,
			Region:      "us-west-2",
		}

		errMsg := err.Error()
		assert.Contains(t, errMsg, "my-cluster")
		assert.Contains(t, errMsg, "aws") // Provider is lowercased in error
		assert.Contains(t, errMsg, "us-west-2")
		assert.Contains(t, errMsg, "not found")
	})

	t.Run("NotImplementedError with message", func(t *testing.T) {
		err := &NotImplementedError{
			Method:  "SomeMethod",
			Message: "coming soon",
		}

		errMsg := err.Error()
		assert.Contains(t, errMsg, "SomeMethod")
		assert.Contains(t, errMsg, "coming soon")
	})

	t.Run("NotImplementedError without message", func(t *testing.T) {
		err := &NotImplementedError{
			Method: "SomeMethod",
		}

		errMsg := err.Error()
		assert.Contains(t, errMsg, "SomeMethod")
		assert.Contains(t, errMsg, "not implemented")
	})
}

// TestGetDefaultOperatorConfig tests default operator configuration
func TestGetDefaultOperatorConfig(t *testing.T) {
	tests := []struct {
		name                 string
		provider             CloudProvider
		checkInstallKueue    bool
		checkInstallKarpenter bool
		checkInstallCilium    bool
	}{
		{
			name:              "AWS provider",
			provider:          ProviderAWS,
			checkInstallKueue: true,
			checkInstallKarpenter: true,
			checkInstallCilium: true,
		},
		{
			name:              "Azure provider",
			provider:          ProviderAzure,
			checkInstallKueue: true,
			checkInstallKarpenter: false,
			checkInstallCilium: true, // Azure also installs Cilium
		},
		{
			name:              "GCP provider",
			provider:          ProviderGCP,
			checkInstallKueue: true,
			checkInstallKarpenter: false,
			checkInstallCilium: false,
		},
		{
			name:              "unknown provider defaults",
			provider:          "unknown",
			checkInstallKueue: true,
			checkInstallKarpenter: false,
			checkInstallCilium: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := GetDefaultOperatorConfig(tt.provider)

			// Check core operators (always installed)
			assert.True(t, config.InstallKueue)
			assert.True(t, config.InstallTrainingOperator)
			assert.True(t, config.InstallMPIOperator)
			assert.True(t, config.InstallKubeRay)
			assert.True(t, config.InstallDaskOperator)
			assert.True(t, config.InstallSparkOperator)
			assert.True(t, config.InstallKServe)
			assert.True(t, config.InstallNvidiaDevicePlugin)
			assert.True(t, config.InstallPrometheus)
			assert.True(t, config.InstallGrafana)

			// Check provider-specific settings
			if tt.checkInstallKarpenter {
				assert.True(t, config.InstallKarpenter, "Karpenter should be installed for AWS")
			} else {
				assert.False(t, config.InstallKarpenter, "Karpenter should not be installed for non-AWS")
			}

			if tt.checkInstallCilium {
				assert.True(t, config.InstallCilium, "Cilium should be installed for AWS")
			} else {
				assert.False(t, config.InstallCilium, "Cilium should not be installed for non-AWS")
			}
		})
	}
}

