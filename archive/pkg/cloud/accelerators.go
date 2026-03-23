//go:build ignore

// QuantumHPC - Comprehensive Accelerator Support
// All AWS, GCP, Azure GPU/TPU/Inf/Trainium + AMD/Intel/Cerebras instances
// Compatible with Slurm GRES for SUNK/Slinky integration
package cloud

import (
	"fmt"
	"strings"
)

// AcceleratorVendor identifies the hardware vendor
type AcceleratorVendor string

const (
	VendorNVIDIA     AcceleratorVendor = "nvidia"
	VendorAMD        AcceleratorVendor = "amd"
	VendorGoogle     AcceleratorVendor = "google"     // TPU
	VendorAWS        AcceleratorVendor = "aws"        // Trainium, Inferentia
	VendorIntel      AcceleratorVendor = "intel"      // Gaudi (formerly Habana)
	VendorGraphcore  AcceleratorVendor = "graphcore"  // IPU
	VendorCerebras   AcceleratorVendor = "cerebras"   // WSE
	VendorSambaNova  AcceleratorVendor = "sambanova"  // RDU
	VendorGroq       AcceleratorVendor = "groq"       // LPU
	VendorTenstorrent AcceleratorVendor = "tenstorrent" // Wormhole
)

// AcceleratorType represents different accelerator types
type AcceleratorType string

const (
	// NVIDIA GPUs - Data Center
	AccelNVIDIA_T4      AcceleratorType = "nvidia-tesla-t4"
	AccelNVIDIA_V100    AcceleratorType = "nvidia-tesla-v100"
	AccelNVIDIA_A10G    AcceleratorType = "nvidia-a10g"
	AccelNVIDIA_A100    AcceleratorType = "nvidia-tesla-a100"
	AccelNVIDIA_A100_80 AcceleratorType = "nvidia-a100-80gb"
	AccelNVIDIA_H100    AcceleratorType = "nvidia-h100-80gb"
	AccelNVIDIA_H100_SXM AcceleratorType = "nvidia-h100-sxm"
	AccelNVIDIA_H200    AcceleratorType = "nvidia-h200"
	AccelNVIDIA_L4      AcceleratorType = "nvidia-l4"
	AccelNVIDIA_L40     AcceleratorType = "nvidia-l40"
	AccelNVIDIA_L40S    AcceleratorType = "nvidia-l40s"

	// NVIDIA Blackwell (Next-gen)
	AccelNVIDIA_B100    AcceleratorType = "nvidia-b100"
	AccelNVIDIA_B200    AcceleratorType = "nvidia-b200"
	AccelNVIDIA_GB200   AcceleratorType = "nvidia-gb200" // Grace Blackwell

	// AMD Instinct GPUs
	AccelAMD_MI100      AcceleratorType = "amd-mi100"
	AccelAMD_MI210      AcceleratorType = "amd-mi210"
	AccelAMD_MI250      AcceleratorType = "amd-mi250"
	AccelAMD_MI250X     AcceleratorType = "amd-mi250x"
	AccelAMD_MI300X     AcceleratorType = "amd-mi300x"
	AccelAMD_MI300A     AcceleratorType = "amd-mi300a" // APU

	// AWS Inferentia
	AccelAWS_Inf1       AcceleratorType = "aws-inferentia"
	AccelAWS_Inf2       AcceleratorType = "aws-inferentia2"

	// AWS Trainium
	AccelAWS_Trn1       AcceleratorType = "aws-trainium"
	AccelAWS_Trn1n      AcceleratorType = "aws-trainium1n"
	AccelAWS_Trn2       AcceleratorType = "aws-trainium2"

	// Google TPUs
	AccelGCP_TPUv2      AcceleratorType = "tpu-v2"
	AccelGCP_TPUv3      AcceleratorType = "tpu-v3"
	AccelGCP_TPUv4      AcceleratorType = "tpu-v4"
	AccelGCP_TPUv5      AcceleratorType = "tpu-v5-litepod"
	AccelGCP_TPUv5e     AcceleratorType = "tpu-v5e"
	AccelGCP_TPUv5p     AcceleratorType = "tpu-v5p"

	// Intel Gaudi (Habana)
	AccelIntel_Gaudi1   AcceleratorType = "intel-gaudi1"
	AccelIntel_Gaudi2   AcceleratorType = "intel-gaudi2"
	AccelIntel_Gaudi3   AcceleratorType = "intel-gaudi3"

	// Other Accelerators
	AccelGraphcore_Bow  AcceleratorType = "graphcore-bow"
	AccelCerebras_CS2   AcceleratorType = "cerebras-cs2"
	AccelCerebras_CS3   AcceleratorType = "cerebras-cs3"
	AccelSambaNova_SN30 AcceleratorType = "sambanova-sn30"
	AccelSambaNova_SN40 AcceleratorType = "sambanova-sn40"
	AccelGroq_LPU       AcceleratorType = "groq-lpu"
)

// AcceleratorSpec defines accelerator specifications
type AcceleratorSpec struct {
	Type         AcceleratorType
	Count        int
	Memory       string  // e.g., "40GB", "80GB"
	Interconnect string  // e.g., "nvlink", "nvswitch", "efa", "ib"
	TFLOPs       int     // Performance
	Price        float64 // $/hour on-demand
}

// AWSInstanceTypes - Comprehensive AWS GPU/Accelerator instances
var AWSInstanceTypes = map[string]InstanceType{
	// G4dn - NVIDIA T4 (Inference/Small Training)
	"g4dn.xlarge":    {Name: "g4dn.xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.526}}},
	"g4dn.2xlarge":   {Name: "g4dn.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.752}}},
	"g4dn.4xlarge":   {Name: "g4dn.4xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 1.204}}},
	"g4dn.8xlarge":   {Name: "g4dn.8xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 2.176}}},
	"g4dn.12xlarge":  {Name: "g4dn.12xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 4, Memory: "16GB", TFLOPs: 260, Price: 3.912}}},
	"g4dn.16xlarge":  {Name: "g4dn.16xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 4.352}}},
	"g4dn.metal":     {Name: "g4dn.metal", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 8, Memory: "16GB", TFLOPs: 520, Price: 7.824}}},

	// G5 - NVIDIA A10G (Training/Inference)
	"g5.xlarge":      {Name: "g5.xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 1, Memory: "24GB", TFLOPs: 125, Price: 1.006}}},
	"g5.2xlarge":     {Name: "g5.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 1, Memory: "24GB", TFLOPs: 125, Price: 1.212}}},
	"g5.4xlarge":     {Name: "g5.4xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 1, Memory: "24GB", TFLOPs: 125, Price: 1.624}}},
	"g5.8xlarge":     {Name: "g5.8xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 1, Memory: "24GB", TFLOPs: 125, Price: 2.448}}},
	"g5.12xlarge":    {Name: "g5.12xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 4, Memory: "24GB", TFLOPs: 500, Price: 5.672}}},
	"g5.16xlarge":    {Name: "g5.16xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 1, Memory: "24GB", TFLOPs: 125, Price: 4.096}}},
	"g5.24xlarge":    {Name: "g5.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 4, Memory: "24GB", TFLOPs: 500, Price: 8.144}}},
	"g5.48xlarge":    {Name: "g5.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A10G, Count: 8, Memory: "24GB", TFLOPs: 1000, Price: 16.288}}},

	// G5g - ARM Graviton2 + NVIDIA T4G
	"g5g.xlarge":     {Name: "g5g.xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.556}}},
	"g5g.2xlarge":    {Name: "g5g.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.752}}},
	"g5g.4xlarge":    {Name: "g5g.4xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 1.144}}},
	"g5g.8xlarge":    {Name: "g5g.8xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 1.928}}},
	"g5g.16xlarge":   {Name: "g5g.16xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 2, Memory: "16GB", TFLOPs: 130, Price: 3.496}}},
	"g5g.metal":      {Name: "g5g.metal", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 2, Memory: "16GB", TFLOPs: 130, Price: 3.496}}},

	// P3 - NVIDIA V100 (Training)
	"p3.2xlarge":     {Name: "p3.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 1, Memory: "16GB", Interconnect: "nvlink", TFLOPs: 125, Price: 3.06}}},
	"p3.8xlarge":     {Name: "p3.8xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 4, Memory: "16GB", Interconnect: "nvlink", TFLOPs: 500, Price: 12.24}}},
	"p3.16xlarge":    {Name: "p3.16xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 8, Memory: "16GB", Interconnect: "nvlink", TFLOPs: 1000, Price: 24.48}}},
	"p3dn.24xlarge":  {Name: "p3dn.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 8, Memory: "32GB", Interconnect: "nvlink+efa", TFLOPs: 1000, Price: 31.218}}},

	// P4d - NVIDIA A100 40GB (Large-scale Training)
	"p4d.24xlarge":   {Name: "p4d.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 8, Memory: "40GB", Interconnect: "nvswitch+efa", TFLOPs: 2496, Price: 32.77}}},

	// P4de - NVIDIA A100 80GB (Ultra Large-scale Training)
	"p4de.24xlarge":  {Name: "p4de.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 8, Memory: "80GB", Interconnect: "nvswitch+efa", TFLOPs: 2496, Price: 40.96}}},

	// P5 - NVIDIA H100 80GB (Flagship Training)
	"p5.48xlarge":    {Name: "p5.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 8, Memory: "80GB", Interconnect: "nvswitch+efa", TFLOPs: 4000, Price: 98.32}}},

	// Inf1 - AWS Inferentia (Inference)
	"inf1.xlarge":    {Name: "inf1.xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf1, Count: 1, TFLOPs: 128, Price: 0.368}}},
	"inf1.2xlarge":   {Name: "inf1.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf1, Count: 1, TFLOPs: 128, Price: 0.584}}},
	"inf1.6xlarge":   {Name: "inf1.6xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf1, Count: 4, TFLOPs: 512, Price: 1.904}}},
	"inf1.24xlarge":  {Name: "inf1.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf1, Count: 16, TFLOPs: 2048, Price: 7.616}}},

	// Inf2 - AWS Inferentia2 (Next-gen Inference)
	"inf2.xlarge":    {Name: "inf2.xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf2, Count: 1, TFLOPs: 380, Price: 0.76}}},
	"inf2.8xlarge":   {Name: "inf2.8xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf2, Count: 1, TFLOPs: 380, Price: 1.97}}},
	"inf2.24xlarge":  {Name: "inf2.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf2, Count: 6, TFLOPs: 2280, Price: 6.49}}},
	"inf2.48xlarge":  {Name: "inf2.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Inf2, Count: 12, TFLOPs: 4560, Price: 12.98}}},

	// Trn1 - AWS Trainium (Training)
	"trn1.2xlarge":   {Name: "trn1.2xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn1, Count: 1, TFLOPs: 210, Price: 1.34}}},
	"trn1.32xlarge":  {Name: "trn1.32xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn1, Count: 16, TFLOPs: 3360, Price: 21.50}}},

	// Trn1n - AWS Trainium with NeuronLink
	"trn1n.32xlarge": {Name: "trn1n.32xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn1n, Count: 16, Interconnect: "neuronlink", TFLOPs: 3360, Price: 24.78}}},
}

// GCPInstanceTypes - Comprehensive GCP GPU/TPU instances
var GCPInstanceTypes = map[string]InstanceType{
	// A2 - NVIDIA A100 40GB
	"a2-highgpu-1g":   {Name: "a2-highgpu-1g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 1, Memory: "40GB", TFLOPs: 312, Price: 3.67}}},
	"a2-highgpu-2g":   {Name: "a2-highgpu-2g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 2, Memory: "40GB", TFLOPs: 624, Price: 7.34}}},
	"a2-highgpu-4g":   {Name: "a2-highgpu-4g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 4, Memory: "40GB", TFLOPs: 1248, Price: 14.68}}},
	"a2-highgpu-8g":   {Name: "a2-highgpu-8g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 8, Memory: "40GB", TFLOPs: 2496, Price: 29.36}}},
	"a2-megagpu-16g":  {Name: "a2-megagpu-16g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 16, Memory: "40GB", Interconnect: "nvswitch", TFLOPs: 4992, Price: 58.72}}},

	// A2 Ultra - NVIDIA A100 80GB
	"a2-ultragpu-1g":  {Name: "a2-ultragpu-1g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 1, Memory: "80GB", TFLOPs: 312, Price: 4.89}}},
	"a2-ultragpu-2g":  {Name: "a2-ultragpu-2g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 2, Memory: "80GB", TFLOPs: 624, Price: 9.78}}},
	"a2-ultragpu-4g":  {Name: "a2-ultragpu-4g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 4, Memory: "80GB", TFLOPs: 1248, Price: 19.56}}},
	"a2-ultragpu-8g":  {Name: "a2-ultragpu-8g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 8, Memory: "80GB", TFLOPs: 2496, Price: 39.12}}},

	// A3 - NVIDIA H100 80GB (Latest)
	"a3-highgpu-1g":   {Name: "a3-highgpu-1g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 1, Memory: "80GB", TFLOPs: 500, Price: 12.01}}},
	"a3-highgpu-2g":   {Name: "a3-highgpu-2g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 2, Memory: "80GB", TFLOPs: 1000, Price: 24.02}}},
	"a3-highgpu-4g":   {Name: "a3-highgpu-4g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 4, Memory: "80GB", TFLOPs: 2000, Price: 48.04}}},
	"a3-highgpu-8g":   {Name: "a3-highgpu-8g", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 8, Memory: "80GB", Interconnect: "nvswitch", TFLOPs: 4000, Price: 96.08}}},

	// G2 - NVIDIA L4 (Inference)
	"g2-standard-4":   {Name: "g2-standard-4", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 1, Memory: "24GB", TFLOPs: 120, Price: 0.96}}},
	"g2-standard-8":   {Name: "g2-standard-8", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 1, Memory: "24GB", TFLOPs: 120, Price: 1.35}}},
	"g2-standard-12":  {Name: "g2-standard-12", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 1, Memory: "24GB", TFLOPs: 120, Price: 1.74}}},
	"g2-standard-16":  {Name: "g2-standard-16", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 1, Memory: "24GB", TFLOPs: 120, Price: 2.13}}},
	"g2-standard-24":  {Name: "g2-standard-24", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 2, Memory: "24GB", TFLOPs: 240, Price: 2.91}}},
	"g2-standard-32":  {Name: "g2-standard-32", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 2, Memory: "24GB", TFLOPs: 240, Price: 3.70}}},
	"g2-standard-48":  {Name: "g2-standard-48", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 4, Memory: "24GB", TFLOPs: 480, Price: 5.28}}},
	"g2-standard-96":  {Name: "g2-standard-96", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_L4, Count: 8, Memory: "24GB", TFLOPs: 960, Price: 10.56}}},

	// TPU v3 (pods)
	"tpu-v3-8":        {Name: "tpu-v3-8", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 8, TFLOPs: 840, Price: 8.00}}},
	"tpu-v3-32":       {Name: "tpu-v3-32", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 32, TFLOPs: 3360, Price: 32.00}}},
	"tpu-v3-128":      {Name: "tpu-v3-128", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 128, TFLOPs: 13440, Price: 128.00}}},
	"tpu-v3-256":      {Name: "tpu-v3-256", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 256, TFLOPs: 26880, Price: 256.00}}},
	"tpu-v3-512":      {Name: "tpu-v3-512", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 512, TFLOPs: 53760, Price: 512.00}}},
	"tpu-v3-1024":     {Name: "tpu-v3-1024", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 1024, TFLOPs: 107520, Price: 1024.00}}},
	"tpu-v3-2048":     {Name: "tpu-v3-2048", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv3, Count: 2048, TFLOPs: 215040, Price: 2048.00}}},

	// TPU v4 (latest generation pods)
	"tpu-v4-8":        {Name: "tpu-v4-8", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 8, TFLOPs: 1100, Price: 11.00}}},
	"tpu-v4-16":       {Name: "tpu-v4-16", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 16, TFLOPs: 2200, Price: 22.00}}},
	"tpu-v4-32":       {Name: "tpu-v4-32", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 32, TFLOPs: 4400, Price: 44.00}}},
	"tpu-v4-128":      {Name: "tpu-v4-128", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 128, TFLOPs: 17600, Price: 176.00}}},
	"tpu-v4-256":      {Name: "tpu-v4-256", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 256, TFLOPs: 35200, Price: 352.00}}},
	"tpu-v4-512":      {Name: "tpu-v4-512", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 512, TFLOPs: 70400, Price: 704.00}}},
	"tpu-v4-1024":     {Name: "tpu-v4-1024", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 1024, TFLOPs: 140800, Price: 1408.00}}},
	"tpu-v4-2048":     {Name: "tpu-v4-2048", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 2048, TFLOPs: 281600, Price: 2816.00}}},
	"tpu-v4-4096":     {Name: "tpu-v4-4096", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv4, Count: 4096, TFLOPs: 563200, Price: 5632.00}}},

	// TPU v5e (cost-optimized)
	"tpu-v5-litepod-1": {Name: "tpu-v5-litepod-1", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 1, TFLOPs: 197, Price: 1.20}}},
	"tpu-v5-litepod-4": {Name: "tpu-v5-litepod-4", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 4, TFLOPs: 788, Price: 4.80}}},
	"tpu-v5-litepod-8": {Name: "tpu-v5-litepod-8", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 8, TFLOPs: 1576, Price: 9.60}}},
	"tpu-v5-litepod-16": {Name: "tpu-v5-litepod-16", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 16, TFLOPs: 3152, Price: 19.20}}},
	"tpu-v5-litepod-32": {Name: "tpu-v5-litepod-32", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 32, TFLOPs: 6304, Price: 38.40}}},
	"tpu-v5-litepod-64": {Name: "tpu-v5-litepod-64", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 64, TFLOPs: 12608, Price: 76.80}}},
	"tpu-v5-litepod-128": {Name: "tpu-v5-litepod-128", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 128, TFLOPs: 25216, Price: 153.60}}},
	"tpu-v5-litepod-256": {Name: "tpu-v5-litepod-256", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5e, Count: 256, TFLOPs: 50432, Price: 307.20}}},

	// TPU v5p (flagship performance)
	"tpu-v5p-8":       {Name: "tpu-v5p-8", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 8, TFLOPs: 1740, Price: 17.40}}},
	"tpu-v5p-16":      {Name: "tpu-v5p-16", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 16, TFLOPs: 3480, Price: 34.80}}},
	"tpu-v5p-32":      {Name: "tpu-v5p-32", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 32, TFLOPs: 6960, Price: 69.60}}},
	"tpu-v5p-64":      {Name: "tpu-v5p-64", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 64, TFLOPs: 13920, Price: 139.20}}},
	"tpu-v5p-128":     {Name: "tpu-v5p-128", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 128, TFLOPs: 27840, Price: 278.40}}},
	"tpu-v5p-256":     {Name: "tpu-v5p-256", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 256, TFLOPs: 55680, Price: 556.80}}},
	"tpu-v5p-512":     {Name: "tpu-v5p-512", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 512, TFLOPs: 111360, Price: 1113.60}}},
	"tpu-v5p-1024":    {Name: "tpu-v5p-1024", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 1024, TFLOPs: 222720, Price: 2227.20}}},
	"tpu-v5p-2048":    {Name: "tpu-v5p-2048", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 2048, TFLOPs: 445440, Price: 4454.40}}},
	"tpu-v5p-4096":    {Name: "tpu-v5p-4096", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 4096, TFLOPs: 890880, Price: 8908.80}}},
	"tpu-v5p-8192":    {Name: "tpu-v5p-8192", GPUs: []AcceleratorSpec{{Type: AccelGCP_TPUv5p, Count: 8192, TFLOPs: 1781760, Price: 17817.60}}},
}

// AzureInstanceTypes - Comprehensive Azure GPU instances
var AzureInstanceTypes = map[string]InstanceType{
	// NC series - NVIDIA T4 (Entry-level)
	"Standard_NC4as_T4_v3":    {Name: "Standard_NC4as_T4_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.526}}},
	"Standard_NC8as_T4_v3":    {Name: "Standard_NC8as_T4_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 0.752}}},
	"Standard_NC16as_T4_v3":   {Name: "Standard_NC16as_T4_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 1, Memory: "16GB", TFLOPs: 65, Price: 1.204}}},
	"Standard_NC64as_T4_v3":   {Name: "Standard_NC64as_T4_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_T4, Count: 4, Memory: "16GB", TFLOPs: 260, Price: 3.056}}},

	// NCv3 - NVIDIA V100 (Training)
	"Standard_NC6s_v3":        {Name: "Standard_NC6s_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 1, Memory: "16GB", TFLOPs: 125, Price: 3.06}}},
	"Standard_NC12s_v3":       {Name: "Standard_NC12s_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 2, Memory: "16GB", TFLOPs: 250, Price: 6.12}}},
	"Standard_NC24s_v3":       {Name: "Standard_NC24s_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 4, Memory: "16GB", TFLOPs: 500, Price: 12.24}}},
	"Standard_NC24rs_v3":      {Name: "Standard_NC24rs_v3", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_V100, Count: 4, Memory: "16GB", Interconnect: "infiniband", TFLOPs: 500, Price: 13.46}}},

	// ND A100 v4 - NVIDIA A100 40GB (Large Training)
	"Standard_ND96asr_v4":     {Name: "Standard_ND96asr_v4", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_A100, Count: 8, Memory: "40GB", Interconnect: "infiniband", TFLOPs: 2496, Price: 27.20}}},

	// ND H100 v5 - NVIDIA H100 80GB (Flagship)
	"Standard_ND96isr_H100_v5": {Name: "Standard_ND96isr_H100_v5", GPUs: []AcceleratorSpec{{Type: AccelNVIDIA_H100, Count: 8, Memory: "80GB", Interconnect: "infiniband", TFLOPs: 4000, Price: 81.24}}},

	// NV series - AMD MI25 (AMD GPUs)
	"Standard_NV6":            {Name: "Standard_NV6", GPUs: []AcceleratorSpec{{Type: "amd-mi25", Count: 1, TFLOPs: 8, Price: 1.14}}},
	"Standard_NV12":           {Name: "Standard_NV12", GPUs: []AcceleratorSpec{{Type: "amd-mi25", Count: 2, TFLOPs: 16, Price: 2.28}}},
	"Standard_NV24":           {Name: "Standard_NV24", GPUs: []AcceleratorSpec{{Type: "amd-mi25", Count: 4, TFLOPs: 32, Price: 4.56}}},
}

// InstanceType represents a cloud instance type
type InstanceType struct {
	Name         string
	GPUs         []AcceleratorSpec
	CPUs         int
	MemoryGB     int
	NetworkGbps  int
	StorageGB    int
}

// =============================================================================
// AMD GPU Instance Types
// =============================================================================

// AWSAMDInstanceTypes - AMD GPU instances
var AWSAMDInstanceTypes = map[string]InstanceType{
	// No AMD GPU instances on AWS yet
}

// AzureAMDInstanceTypes - Azure AMD GPU instances
var AzureAMDInstanceTypes = map[string]InstanceType{
	// ND MI300X v5 - AMD MI300X (Latest)
	"Standard_ND96isr_MI300X_v5": {Name: "Standard_ND96isr_MI300X_v5", GPUs: []AcceleratorSpec{{Type: AccelAMD_MI300X, Count: 8, Memory: "192GB", Interconnect: "infiniband", TFLOPs: 10456, Price: 65.00}}},
}

// =============================================================================
// Intel Gaudi Instance Types
// =============================================================================

// AWSGaudiInstanceTypes - Intel Gaudi instances on AWS
var AWSGaudiInstanceTypes = map[string]InstanceType{
	// DL1 - Intel Gaudi (First-gen)
	"dl1.24xlarge": {Name: "dl1.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelIntel_Gaudi1, Count: 8, Memory: "32GB", TFLOPs: 1728, Price: 13.11}}},

	// DL2q - Intel Gaudi2
	"dl2q.24xlarge": {Name: "dl2q.24xlarge", GPUs: []AcceleratorSpec{{Type: AccelIntel_Gaudi2, Count: 8, Memory: "96GB", Interconnect: "efa", TFLOPs: 3456, Price: 21.50}}},
}

// AzureGaudiInstanceTypes - Intel Gaudi instances on Azure
var AzureGaudiInstanceTypes = map[string]InstanceType{
	// ND Gaudi2 - Intel Gaudi2
	"Standard_ND96isr_Gaudi2_v1": {Name: "Standard_ND96isr_Gaudi2_v1", GPUs: []AcceleratorSpec{{Type: AccelIntel_Gaudi2, Count: 8, Memory: "96GB", Interconnect: "infiniband", TFLOPs: 3456, Price: 25.00}}},
}

// =============================================================================
// AWS Trainium2 Instance Types
// =============================================================================

// AWSTrainium2InstanceTypes - AWS Trainium2 instances
var AWSTrainium2InstanceTypes = map[string]InstanceType{
	// Trn2 - AWS Trainium2 (Latest)
	"trn2.48xlarge":  {Name: "trn2.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn2, Count: 16, Memory: "96GB", Interconnect: "neuronlink-v2", TFLOPs: 6080, Price: 24.78}}},
	"trn2n.48xlarge": {Name: "trn2n.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn2, Count: 16, Memory: "96GB", Interconnect: "neuronlink-v2+efa", TFLOPs: 6080, Price: 28.50}}},

	// Trn2 UltraServers (coming)
	"trn2u.48xlarge": {Name: "trn2u.48xlarge", GPUs: []AcceleratorSpec{{Type: AccelAWS_Trn2, Count: 16, Memory: "96GB", Interconnect: "neuronlink-v2+efa", TFLOPs: 6080, Price: 30.00}}},
}

// =============================================================================
// Kubernetes Resource Name Mapping
// =============================================================================

// K8sResourceNames maps vendors to Kubernetes resource names
var K8sResourceNames = map[AcceleratorVendor]string{
	VendorNVIDIA:     "nvidia.com/gpu",
	VendorAMD:        "amd.com/gpu",
	VendorGoogle:     "google.com/tpu",
	VendorAWS:        "aws.amazon.com/neuron",
	VendorIntel:      "habana.ai/gaudi",
	VendorGraphcore:  "graphcore.ai/ipu",
	VendorCerebras:   "cerebras.net/cs",
	VendorSambaNova:  "sambanova.ai/rdu",
	VendorGroq:       "groq.com/lpu",
	VendorTenstorrent: "tenstorrent.com/wormhole",
}

// AcceleratorToVendor maps accelerator types to vendors
var AcceleratorToVendor = map[AcceleratorType]AcceleratorVendor{
	// NVIDIA
	AccelNVIDIA_T4:      VendorNVIDIA,
	AccelNVIDIA_V100:    VendorNVIDIA,
	AccelNVIDIA_A10G:    VendorNVIDIA,
	AccelNVIDIA_A100:    VendorNVIDIA,
	AccelNVIDIA_A100_80: VendorNVIDIA,
	AccelNVIDIA_H100:    VendorNVIDIA,
	AccelNVIDIA_H100_SXM: VendorNVIDIA,
	AccelNVIDIA_H200:    VendorNVIDIA,
	AccelNVIDIA_L4:      VendorNVIDIA,
	AccelNVIDIA_L40:     VendorNVIDIA,
	AccelNVIDIA_L40S:    VendorNVIDIA,
	AccelNVIDIA_B100:    VendorNVIDIA,
	AccelNVIDIA_B200:    VendorNVIDIA,
	AccelNVIDIA_GB200:   VendorNVIDIA,

	// AMD
	AccelAMD_MI100:  VendorAMD,
	AccelAMD_MI210:  VendorAMD,
	AccelAMD_MI250:  VendorAMD,
	AccelAMD_MI250X: VendorAMD,
	AccelAMD_MI300X: VendorAMD,
	AccelAMD_MI300A: VendorAMD,

	// AWS
	AccelAWS_Inf1:  VendorAWS,
	AccelAWS_Inf2:  VendorAWS,
	AccelAWS_Trn1:  VendorAWS,
	AccelAWS_Trn1n: VendorAWS,
	AccelAWS_Trn2:  VendorAWS,

	// Google
	AccelGCP_TPUv2:  VendorGoogle,
	AccelGCP_TPUv3:  VendorGoogle,
	AccelGCP_TPUv4:  VendorGoogle,
	AccelGCP_TPUv5:  VendorGoogle,
	AccelGCP_TPUv5e: VendorGoogle,
	AccelGCP_TPUv5p: VendorGoogle,

	// Intel
	AccelIntel_Gaudi1: VendorIntel,
	AccelIntel_Gaudi2: VendorIntel,
	AccelIntel_Gaudi3: VendorIntel,

	// Others
	AccelGraphcore_Bow:  VendorGraphcore,
	AccelCerebras_CS2:   VendorCerebras,
	AccelCerebras_CS3:   VendorCerebras,
	AccelSambaNova_SN30: VendorSambaNova,
	AccelSambaNova_SN40: VendorSambaNova,
	AccelGroq_LPU:       VendorGroq,
}

// GetK8sResourceName returns the Kubernetes resource name for an accelerator type
func GetK8sResourceName(accelType AcceleratorType) string {
	if vendor, ok := AcceleratorToVendor[accelType]; ok {
		if resource, ok := K8sResourceNames[vendor]; ok {
			return resource
		}
	}
	return "nvidia.com/gpu" // Default to NVIDIA
}

// =============================================================================
// Slurm GRES Mapping (for SUNK/Slinky compatibility)
// =============================================================================

// SlurmGRESMapping maps Slurm GRES types to accelerator types
var SlurmGRESMapping = map[string]AcceleratorType{
	// NVIDIA GPUs
	"gpu":             AccelNVIDIA_A100,    // Default
	"gpu:nvidia":      AccelNVIDIA_A100,
	"gpu:h200":        AccelNVIDIA_H200,
	"gpu:h100":        AccelNVIDIA_H100_SXM,
	"gpu:h100_sxm":    AccelNVIDIA_H100_SXM,
	"gpu:h100_pcie":   AccelNVIDIA_H100,
	"gpu:a100":        AccelNVIDIA_A100,
	"gpu:a100_80gb":   AccelNVIDIA_A100_80,
	"gpu:a100_40gb":   AccelNVIDIA_A100,
	"gpu:a10g":        AccelNVIDIA_A10G,
	"gpu:l40s":        AccelNVIDIA_L40S,
	"gpu:l40":         AccelNVIDIA_L40,
	"gpu:l4":          AccelNVIDIA_L4,
	"gpu:t4":          AccelNVIDIA_T4,
	"gpu:v100":        AccelNVIDIA_V100,
	"gpu:b200":        AccelNVIDIA_B200,
	"gpu:gb200":       AccelNVIDIA_GB200,

	// AMD GPUs
	"gpu:amd":         AccelAMD_MI300X,
	"gpu:mi300x":      AccelAMD_MI300X,
	"gpu:mi300a":      AccelAMD_MI300A,
	"gpu:mi250x":      AccelAMD_MI250X,
	"gpu:mi250":       AccelAMD_MI250,
	"gpu:mi210":       AccelAMD_MI210,
	"gpu:mi100":       AccelAMD_MI100,

	// Google TPUs
	"tpu":             AccelGCP_TPUv5p,
	"tpu:v5p":         AccelGCP_TPUv5p,
	"tpu:v5e":         AccelGCP_TPUv5e,
	"tpu:v4":          AccelGCP_TPUv4,
	"tpu:v3":          AccelGCP_TPUv3,

	// AWS Neuron
	"neuron":            AccelAWS_Trn2,
	"neuron:trainium2":  AccelAWS_Trn2,
	"neuron:trainium":   AccelAWS_Trn1,
	"neuron:inferentia2": AccelAWS_Inf2,
	"neuron:inferentia": AccelAWS_Inf1,

	// Intel Gaudi
	"gaudi":           AccelIntel_Gaudi3,
	"gaudi:gaudi3":    AccelIntel_Gaudi3,
	"gaudi:gaudi2":    AccelIntel_Gaudi2,
	"gaudi:gaudi1":    AccelIntel_Gaudi1,
	"habana":          AccelIntel_Gaudi2,
}

// ParseSlurmGRES parses a Slurm GRES specification and returns accelerator type and count
func ParseSlurmGRES(gres string) (AcceleratorType, int, error) {
	// Formats: gpu:4, gpu:type:4, type:4
	parts := strings.Split(strings.ToLower(gres), ":")

	if len(parts) < 2 {
		return "", 0, fmt.Errorf("invalid GRES format: %s", gres)
	}

	var gresKey string
	var countStr string

	if len(parts) == 2 {
		// gpu:4 or type:4
		gresKey = parts[0]
		countStr = parts[1]
	} else {
		// gpu:type:4
		gresKey = parts[0] + ":" + parts[1]
		countStr = parts[2]
	}

	// Parse count
	var count int
	_, err := fmt.Sscanf(countStr, "%d", &count)
	if err != nil {
		count = 1
	}

	// Look up accelerator type
	if accelType, ok := SlurmGRESMapping[gresKey]; ok {
		return accelType, count, nil
	}

	// Default to generic GPU
	if strings.HasPrefix(gresKey, "gpu") {
		return AccelNVIDIA_A100, count, nil
	}

	return "", count, fmt.Errorf("unknown GRES type: %s", gresKey)
}

// ToSlurmGRES converts accelerator type to Slurm GRES format
func ToSlurmGRES(accelType AcceleratorType, count int) string {
	for gres, at := range SlurmGRESMapping {
		if at == accelType && strings.Contains(gres, ":") {
			return fmt.Sprintf("%s:%d", gres, count)
		}
	}
	return fmt.Sprintf("gpu:%d", count)
}

// =============================================================================
// Framework Compatibility Matrix (2026)
// =============================================================================

// FrameworkSupport indicates which ML frameworks work with which accelerators
// Updated for 2026: Removed deprecated TGI, added SGLang, TensorRT-LLM, LMDeploy
type FrameworkSupport struct {
	// Training Frameworks
	PyTorch    bool // PyTorch 2.x with torch.compile
	JAX        bool // JAX/Flax/Pax
	MLX        bool // Apple MLX (Apple Silicon)

	// Inference Frameworks (2026)
	vLLM        bool // vLLM - PagedAttention
	SGLang      bool // SGLang - RadixAttention, structured generation
	TensorRTLLM bool // NVIDIA TensorRT-LLM
	LMDeploy    bool // LMDeploy - TurboMind
	Triton      bool // NVIDIA Triton Inference Server
	NIM         bool // NVIDIA NIM
	Ollama      bool // Ollama (llama.cpp backend)

	// Fine-tuning
	Unsloth  bool // Unsloth - 2x faster LoRA
	Axolotl  bool // Axolotl - unified fine-tuning
	Torchtune bool // PyTorch native fine-tuning
}

// AcceleratorFrameworks maps vendors to supported frameworks
var AcceleratorFrameworks = map[AcceleratorVendor]*FrameworkSupport{
	VendorNVIDIA: {
		PyTorch:     true,
		JAX:         true,
		MLX:         false,
		vLLM:        true,
		SGLang:      true,
		TensorRTLLM: true,  // Native NVIDIA
		LMDeploy:    true,
		Triton:      true,
		NIM:         true,  // Native NVIDIA
		Ollama:      true,
		Unsloth:     true,
		Axolotl:     true,
		Torchtune:   true,
	},
	VendorAMD: {
		PyTorch:     true,  // ROCm 6.x
		JAX:         true,  // ROCm
		MLX:         false,
		vLLM:        true,  // vLLM ROCm
		SGLang:      true,  // SGLang ROCm
		TensorRTLLM: false,
		LMDeploy:    true,
		Triton:      false,
		NIM:         false,
		Ollama:      true,  // ROCm backend
		Unsloth:     true,  // ROCm support
		Axolotl:     true,
		Torchtune:   true,
	},
	VendorGoogle: {
		PyTorch:     true,  // PyTorch/XLA
		JAX:         true,  // Native - Pax, MaxText
		MLX:         false,
		vLLM:        true,  // vLLM TPU (2025+)
		SGLang:      true,  // SGLang TPU
		TensorRTLLM: false,
		LMDeploy:    false,
		Triton:      false,
		NIM:         false,
		Ollama:      false,
		Unsloth:     false,
		Axolotl:     true,  // TPU support
		Torchtune:   true,
	},
	VendorAWS: {
		PyTorch:     true,  // NeuronX 2.x
		JAX:         true,  // NeuronX JAX
		MLX:         false,
		vLLM:        true,  // neuronx-vllm
		SGLang:      true,  // SGLang Neuron
		TensorRTLLM: false,
		LMDeploy:    false,
		Triton:      false,
		NIM:         false,
		Ollama:      false,
		Unsloth:     false,
		Axolotl:     true,  // Neuron support
		Torchtune:   true,
	},
	VendorIntel: {
		PyTorch:     true,  // Gaudi SDK 2.x
		JAX:         true,  // Gaudi JAX (2025+)
		MLX:         false,
		vLLM:        true,  // vLLM-Gaudi
		SGLang:      true,  // SGLang Gaudi
		TensorRTLLM: false,
		LMDeploy:    false,
		Triton:      false,
		NIM:         false,
		Ollama:      false,
		Unsloth:     true,  // Gaudi support
		Axolotl:     true,
		Torchtune:   true,
	},
}

// SupportsFramework checks if an accelerator vendor supports a framework
func SupportsFramework(vendor AcceleratorVendor, framework string) bool {
	support, ok := AcceleratorFrameworks[vendor]
	if !ok {
		return false
	}

	switch strings.ToLower(framework) {
	case "pytorch":
		return support.PyTorch
	case "jax":
		return support.JAX
	case "mlx":
		return support.MLX
	case "vllm":
		return support.vLLM
	case "sglang":
		return support.SGLang
	case "tensorrt-llm", "tensorrtllm", "trtllm":
		return support.TensorRTLLM
	case "lmdeploy":
		return support.LMDeploy
	case "triton":
		return support.Triton
	case "nim":
		return support.NIM
	case "ollama":
		return support.Ollama
	case "unsloth":
		return support.Unsloth
	case "axolotl":
		return support.Axolotl
	case "torchtune":
		return support.Torchtune
	default:
		return false
	}
}

// =============================================================================
// Accelerator Capabilities
// =============================================================================

// AcceleratorCapability defines what an accelerator can do well
type AcceleratorCapability string

const (
	CapTrainingSmall   AcceleratorCapability = "training-small"   // <8 GPUs
	CapTrainingLarge   AcceleratorCapability = "training-large"   // 8+ GPUs, NVLink
	CapTrainingMassive AcceleratorCapability = "training-massive" // 256+ GPUs, NVSwitch
	CapInferenceBatch  AcceleratorCapability = "inference-batch"
	CapInferenceRealtime AcceleratorCapability = "inference-realtime"
	CapFineTuning      AcceleratorCapability = "fine-tuning"
	CapHPC             AcceleratorCapability = "hpc"           // Traditional HPC
	CapMIG             AcceleratorCapability = "mig"           // MIG partitioning
)

// AcceleratorCapabilities maps accelerators to their best use cases
var AcceleratorCapabilities = map[AcceleratorType][]AcceleratorCapability{
	// NVIDIA Data Center
	AccelNVIDIA_H200:    {CapTrainingLarge, CapTrainingMassive, CapInferenceBatch, CapMIG},
	AccelNVIDIA_H100_SXM: {CapTrainingLarge, CapTrainingMassive, CapInferenceBatch, CapMIG},
	AccelNVIDIA_H100:    {CapTrainingLarge, CapInferenceBatch, CapMIG},
	AccelNVIDIA_A100_80: {CapTrainingLarge, CapInferenceBatch, CapFineTuning, CapMIG},
	AccelNVIDIA_A100:    {CapTrainingSmall, CapTrainingLarge, CapInferenceBatch, CapMIG},
	AccelNVIDIA_L40S:    {CapTrainingSmall, CapInferenceBatch, CapInferenceRealtime},
	AccelNVIDIA_L4:      {CapInferenceRealtime, CapFineTuning},
	AccelNVIDIA_A10G:    {CapInferenceRealtime, CapFineTuning},
	AccelNVIDIA_T4:      {CapInferenceRealtime},

	// NVIDIA Blackwell
	AccelNVIDIA_B200:  {CapTrainingMassive, CapTrainingLarge, CapInferenceBatch, CapMIG},
	AccelNVIDIA_GB200: {CapTrainingMassive, CapInferenceBatch, CapMIG},

	// AMD
	AccelAMD_MI300X: {CapTrainingLarge, CapTrainingMassive, CapInferenceBatch},
	AccelAMD_MI300A: {CapTrainingLarge, CapInferenceBatch, CapHPC},
	AccelAMD_MI250X: {CapTrainingLarge, CapHPC},

	// AWS
	AccelAWS_Trn2:  {CapTrainingLarge, CapTrainingMassive},
	AccelAWS_Trn1:  {CapTrainingSmall, CapTrainingLarge},
	AccelAWS_Inf2:  {CapInferenceRealtime, CapInferenceBatch},

	// Google TPU
	AccelGCP_TPUv5p: {CapTrainingMassive, CapTrainingLarge},
	AccelGCP_TPUv5e: {CapTrainingSmall, CapInferenceBatch},
	AccelGCP_TPUv4:  {CapTrainingLarge, CapTrainingMassive},

	// Intel Gaudi
	AccelIntel_Gaudi3: {CapTrainingLarge, CapInferenceBatch},
	AccelIntel_Gaudi2: {CapTrainingSmall, CapTrainingLarge, CapInferenceBatch},
}

// HasCapability checks if an accelerator has a specific capability
func HasCapability(accelType AcceleratorType, cap AcceleratorCapability) bool {
	caps, ok := AcceleratorCapabilities[accelType]
	if !ok {
		return false
	}
	for _, c := range caps {
		if c == cap {
			return true
		}
	}
	return false
}

// GetBestAcceleratorForCapability returns the best accelerator for a capability
func GetBestAcceleratorForCapability(cap AcceleratorCapability, vendor AcceleratorVendor) AcceleratorType {
	// Priority order for each capability
	switch cap {
	case CapTrainingMassive:
		switch vendor {
		case VendorNVIDIA:
			return AccelNVIDIA_H200
		case VendorAMD:
			return AccelAMD_MI300X
		case VendorAWS:
			return AccelAWS_Trn2
		case VendorGoogle:
			return AccelGCP_TPUv5p
		case VendorIntel:
			return AccelIntel_Gaudi3
		}
	case CapTrainingLarge:
		switch vendor {
		case VendorNVIDIA:
			return AccelNVIDIA_H100_SXM
		case VendorAMD:
			return AccelAMD_MI300X
		case VendorAWS:
			return AccelAWS_Trn2
		case VendorGoogle:
			return AccelGCP_TPUv4
		case VendorIntel:
			return AccelIntel_Gaudi2
		}
	case CapInferenceRealtime:
		switch vendor {
		case VendorNVIDIA:
			return AccelNVIDIA_L4
		case VendorAWS:
			return AccelAWS_Inf2
		}
	case CapInferenceBatch:
		switch vendor {
		case VendorNVIDIA:
			return AccelNVIDIA_H100
		case VendorAMD:
			return AccelAMD_MI300X
		case VendorAWS:
			return AccelAWS_Inf2
		case VendorGoogle:
			return AccelGCP_TPUv5e
		case VendorIntel:
			return AccelIntel_Gaudi2
		}
	}
	return AccelNVIDIA_A100 // Default
}

// =============================================================================
// Cloud Pricing (2026 prices)
// =============================================================================

// CloudPricing maps accelerator types to per-hour prices across clouds
var CloudPricing = map[AcceleratorType]map[string]float64{
	// NVIDIA H100
	AccelNVIDIA_H100_SXM: {
		"coreweave":  3.85, // Best for H100
		"lambda":     3.99,
		"aws":        5.12,
		"gcp":        5.07,
		"azure":      5.15,
		"oracle":     4.25,
	},
	AccelNVIDIA_H100: {
		"coreweave":  3.60,
		"lambda":     3.80,
		"aws":        4.76,
		"gcp":        4.68,
		"azure":      4.80,
		"oracle":     4.10,
	},
	AccelNVIDIA_H200: {
		"coreweave": 4.25,
		"lambda":    4.50,
	},
	// NVIDIA A100
	AccelNVIDIA_A100_80: {
		"coreweave":  2.21,
		"lambda":     2.49,
		"aws":        3.97,
		"gcp":        3.67,
		"azure":      3.80,
	},
	AccelNVIDIA_A100: {
		"coreweave":  2.06,
		"lambda":     2.29,
		"aws":        3.67,
		"gcp":        3.18,
		"azure":      3.40,
	},
	// NVIDIA L40S/L4
	AccelNVIDIA_L40S: {
		"coreweave": 1.49,
		"aws":       2.78,
		"gcp":       2.68,
		"azure":     2.85,
	},
	AccelNVIDIA_L4: {
		"aws":   0.81,
		"gcp":   0.73,
		"azure": 0.79,
	},
	// AMD MI300X
	AccelAMD_MI300X: {
		"azure":  3.99,
		"oracle": 4.15,
	},
	// AWS Trainium/Inferentia
	AccelAWS_Trn2: {
		"aws": 2.45,
	},
	AccelAWS_Trn1: {
		"aws": 1.34,
	},
	AccelAWS_Inf2: {
		"aws": 0.76,
	},
	// Google TPU
	AccelGCP_TPUv5p: {
		"gcp": 4.20,
	},
	AccelGCP_TPUv5e: {
		"gcp": 1.20,
	},
	// Intel Gaudi
	AccelIntel_Gaudi3: {
		"aws":   2.15,
		"azure": 2.25,
	},
	AccelIntel_Gaudi2: {
		"aws":   1.58,
		"azure": 1.65,
	},
}

// FindCheapestCloud returns the cheapest cloud and hourly price for an accelerator
func FindCheapestCloud(accelType AcceleratorType) (string, float64) {
	prices, ok := CloudPricing[accelType]
	if !ok || len(prices) == 0 {
		return "aws", 0 // Default fallback
	}

	var cheapestCloud string
	var cheapestPrice float64 = 999999.0

	for cloud, price := range prices {
		if price < cheapestPrice {
			cheapestPrice = price
			cheapestCloud = cloud
		}
	}

	return cheapestCloud, cheapestPrice
}

// GetCloudPrice returns the price for an accelerator on a specific cloud
func GetCloudPrice(accelType AcceleratorType, cloudProvider string) float64 {
	prices, ok := CloudPricing[accelType]
	if !ok {
		return 0
	}
	return prices[cloudProvider]
}

// CompareCloudPrices returns all cloud prices for an accelerator, sorted by price
func CompareCloudPrices(accelType AcceleratorType) []struct {
	Cloud string
	Price float64
} {
	prices, ok := CloudPricing[accelType]
	if !ok {
		return nil
	}

	result := make([]struct {
		Cloud string
		Price float64
	}, 0, len(prices))

	for cloud, price := range prices {
		result = append(result, struct {
			Cloud string
			Price float64
		}{cloud, price})
	}

	// Sort by price
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j].Price < result[i].Price {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	return result
}
