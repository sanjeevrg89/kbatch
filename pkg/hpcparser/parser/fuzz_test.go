//go:build go1.18

package parser_test

import (
	"strings"
	"testing"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/schedulers"
)

// FuzzParseSlurm tests the Slurm parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseSlurm(f *testing.F) {
	// Seed corpus with valid Slurm scripts
	f.Add([]byte(`#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
#SBATCH --time=01:00:00
echo "hello"`))

	f.Add([]byte(`#!/bin/bash
#SBATCH --array=1-100
#SBATCH --output=out.%a.txt
echo "array job"`))

	f.Add([]byte(`#!/bin/bash
#SBATCH --job-name=gpu-job
#SBATCH --gres=gpu:4
#SBATCH --partition=gpu
nvidia-smi`))

	f.Add([]byte(`#!/bin/bash
#SBATCH -J short
#SBATCH -N 1
#SBATCH -c 8
#SBATCH -t 30:00
echo "short flags"`))

	f.Add([]byte(`#!/bin/bash
#SBATCH --job-name=dependencies
#SBATCH --dependency=afterok:12345:67890
echo "dependent job"`))

	f.Fuzz(func(t *testing.T, data []byte) {
		// Parser should never panic, even on malformed input
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("slurm")
		if !exists {
			t.Skip("slurm parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			// Error is acceptable for malformed input
			return
		}
		// If no error, spec should be valid
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParsePBS tests the PBS parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParsePBS(f *testing.F) {
	// Seed corpus with valid PBS scripts
	f.Add([]byte(`#!/bin/bash
#PBS -N test
#PBS -l nodes=4:ppn=16
#PBS -l walltime=02:00:00
echo "hello"`))

	f.Add([]byte(`#!/bin/bash
#PBS -N gpu-job
#PBS -l nodes=1:gpus=4
#PBS -q gpu
nvidia-smi`))

	f.Add([]byte(`#!/bin/bash
#PBS -N array-job
#PBS -t 1-100
echo "array task"`))

	f.Add([]byte(`#!/bin/bash
#PBS -l select=2:ncpus=24:mem=64gb
#PBS -l place=pack
echo "select syntax"`))

	f.Add([]byte(`#!/bin/bash
#PBS -N mpi-job
#PBS -l nodes=8:ppn=32
#PBS -l feature=intel
mpirun -np 256 ./myapp`))

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("pbs")
		if !exists {
			t.Skip("pbs parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			return
		}
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParseLSF tests the LSF parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseLSF(f *testing.F) {
	// Seed corpus with valid LSF scripts
	f.Add([]byte(`#!/bin/bash
#BSUB -J test
#BSUB -n 16
#BSUB -W 2:00
#BSUB -q normal
echo "hello"`))

	f.Add([]byte(`#!/bin/bash
#BSUB -J gpu-job
#BSUB -n 8
#BSUB -gpu "num=4"
#BSUB -q gpu
nvidia-smi`))

	f.Add([]byte(`#!/bin/bash
#BSUB -J array-job
#BSUB -J "array[1-100]"
echo "array task"`))

	f.Add([]byte(`#!/bin/bash
#BSUB -J mpi-job
#BSUB -n 256
#BSUB -R "span[ptile=32]"
#BSUB -R "select[h100]"
mpirun -np 256 ./myapp`))

	f.Add([]byte(`#!/bin/bash
#BSUB -J span-job
#BSUB -n 64
#BSUB -R "span[hosts=1]"
echo "single node"`))

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("lsf")
		if !exists {
			t.Skip("lsf parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			return
		}
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParseGridEngine tests the Grid Engine parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseGridEngine(f *testing.F) {
	// Seed corpus with valid Grid Engine scripts
	f.Add([]byte(`#!/bin/bash
#$ -N test
#$ -q normal
#$ -l h_rt=01:00:00
#$ -pe mpi 32
echo "hello"`))

	f.Add([]byte(`#!/bin/bash
#$ -N gpu-job
#$ -q gpu
#$ -l gpu=4
#$ -l h_vmem=32G
nvidia-smi`))

	f.Add([]byte(`#!/bin/bash
#$ -N array-job
#$ -t 1-100
echo "array task"`))

	f.Add([]byte(`#!/bin/bash
#$ -N smp-job
#$ -pe smp 64
#$ -l h_rt=04:00:00
echo "SMP parallel"`))

	f.Add([]byte(`#!/bin/bash
#$ -N output-merge
#$ -o output.txt
#$ -e error.txt
#$ -j y
#$ -cwd
echo "merged output"`))

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("gridengine")
		if !exists {
			t.Skip("gridengine parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			return
		}
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParseHTCondor tests the HTCondor parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseHTCondor(f *testing.F) {
	// Seed corpus with valid HTCondor submit files
	f.Add([]byte(`executable = /bin/echo
arguments = hello
output = out.txt
error = err.txt
log = log.txt
queue`))

	f.Add([]byte(`executable = python
arguments = train.py --epochs 100
request_cpus = 8
request_memory = 16 GB
request_gpus = 1
+JobName = "ml-training"
queue 1`))

	f.Add([]byte(`executable = ./simulation
arguments = $(Process)
output = out.$(Process).txt
error = err.$(Process).txt
queue 10`))

	f.Add([]byte(`executable = mpi_program
arguments = input.dat
universe = mpi
request_cpus = 64
+JobName = "mpi-sim"
queue`))

	f.Add([]byte(`executable = python
arguments = process.py $(Item)
output = out.txt
transfer_input_files = data/*.csv
queue var in (alpha beta gamma)`))

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("htcondor")
		if !exists {
			t.Skip("htcondor parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			return
		}
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParseLoadLeveler tests the LoadLeveler parser against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseLoadLeveler(f *testing.F) {
	// Seed corpus with valid LoadLeveler scripts
	f.Add([]byte(`#!/bin/bash
# @ job_name = test
# @ node = 4
# @ tasks_per_node = 16
# @ wall_clock_limit = 02:00:00
# @ queue
echo "hello"`))

	f.Add([]byte(`#!/bin/bash
# @ job_name = mpi-job
# @ node = 8
# @ tasks_per_node = 32
# @ job_type = parallel
# @ wall_clock_limit = 12:00:00
# @ class = normal
# @ queue
poe ./myapp`))

	f.Add([]byte(`#!/bin/bash
# @ job_name = gpu-job
# @ node = 1
# @ tasks_per_node = 4
# @ wall_clock_limit = 04:00:00
# @ requirements = (Feature == "gpu")
# @ queue
nvidia-smi`))

	f.Add([]byte(`#!/bin/bash
# @ job_name = checkpoint
# @ node = 2
# @ checkpoint = yes
# @ wall_clock_limit = 24:00:00
# @ queue
./checkpointable_app`))

	f.Add([]byte(`#!/bin/bash
# @ job_name = blocking
# @ node = 4
# @ blocking = total
# @ tasks_per_node = 16
# @ wall_clock_limit = 08:00:00
# @ queue
mpirun ./parallel_job`))

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()
		p, exists := registry.Get("loadleveler")
		if !exists {
			t.Skip("loadleveler parser not registered")
		}

		spec, err := p.Parse(strings.NewReader(string(data)))
		if err != nil {
			return
		}
		if spec != nil {
			_ = spec.JobName
		}
	})
}

// FuzzParseWithDetection tests the registry's auto-detection against malformed input.
// The parser should never panic, even on invalid input.
func FuzzParseWithDetection(f *testing.F) {
	// Seed corpus with various scheduler scripts
	f.Add([]byte(`#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
echo "slurm"`))

	f.Add([]byte(`#!/bin/bash
#PBS -N test
#PBS -l nodes=4:ppn=16
echo "pbs"`))

	f.Add([]byte(`#!/bin/bash
#BSUB -J test
#BSUB -n 16
echo "lsf"`))

	f.Add([]byte(`#!/bin/bash
#$ -N test
#$ -q normal
echo "sge"`))

	f.Add([]byte(`executable = /bin/echo
arguments = hello
queue`))

	f.Add([]byte(`#!/bin/bash
# @ job_name = test
# @ node = 4
# @ queue
echo "loadleveler"`))

	// Add edge cases
	f.Add([]byte(""))                                      // Empty input
	f.Add([]byte("#!/bin/bash\necho hello"))               // No directives
	f.Add([]byte("#SBATCH\n#PBS\n#BSUB\n#$"))              // Malformed directives
	f.Add([]byte("\x00\x01\x02\x03"))                      // Binary garbage
	f.Add([]byte("#SBATCH " + strings.Repeat("A", 10000))) // Very long line

	f.Fuzz(func(t *testing.T, data []byte) {
		registry := schedulers.NewDefaultRegistry()

		result, err := registry.ParseWithDetection(strings.NewReader(string(data)))
		if err != nil {
			// Error is acceptable for malformed input
			return
		}
		// If no error, result should be valid
		if result != nil && result.Spec != nil {
			_ = result.Spec.JobName
		}
	})
}
