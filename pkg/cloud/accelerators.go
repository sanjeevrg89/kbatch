// QuantumHPC - Comprehensive Accelerator Support
// All AWS, GCP, Azure GPU/TPU/Inf/Trainium instances
package cloud

// AcceleratorType represents different accelerator types
type AcceleratorType string

const (
	// NVIDIA GPUs
	AccelNVIDIA_T4      AcceleratorType = "nvidia-tesla-t4"
	AccelNVIDIA_V100    AcceleratorType = "nvidia-tesla-v100"
	AccelNVIDIA_A10G    AcceleratorType = "nvidia-a10g"
	AccelNVIDIA_A100    AcceleratorType = "nvidia-tesla-a100"
	AccelNVIDIA_H100    AcceleratorType = "nvidia-h100-80gb"
	AccelNVIDIA_L4      AcceleratorType = "nvidia-l4"
	AccelNVIDIA_L40     AcceleratorType = "nvidia-l40"

	// AWS Inferentia
	AccelAWS_Inf1       AcceleratorType = "aws-inferentia"
	AccelAWS_Inf2       AcceleratorType = "aws-inferentia2"

	// AWS Trainium
	AccelAWS_Trn1       AcceleratorType = "aws-trainium"
	AccelAWS_Trn1n      AcceleratorType = "aws-trainium1n"

	// Google TPUs
	AccelGCP_TPUv3      AcceleratorType = "tpu-v3"
	AccelGCP_TPUv4      AcceleratorType = "tpu-v4"
	AccelGCP_TPUv5      AcceleratorType = "tpu-v5-litepod"
	AccelGCP_TPUv5e     AcceleratorType = "tpu-v5e"
	AccelGCP_TPUv5p     AcceleratorType = "tpu-v5p"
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
