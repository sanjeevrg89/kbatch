// Package cli provides CLI utilities for Quantum
package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// ProgressBar displays a progress bar with status updates
type ProgressBar struct {
	total       int
	current     int
	width       int
	description string
	startTime   time.Time
	mu          sync.Mutex
	writer      io.Writer
	done        bool
	spinner     int
	spinChars   []string
}

// NewProgressBar creates a new progress bar
func NewProgressBar(total int, description string) *ProgressBar {
	return &ProgressBar{
		total:       total,
		width:       40,
		description: description,
		startTime:   time.Now(),
		writer:      os.Stdout,
		spinChars:   []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

// Increment increments the progress by 1
func (p *ProgressBar) Increment() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current++
	p.render()
}

// Set sets the current progress
func (p *ProgressBar) Set(current int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = current
	p.render()
}

// SetDescription updates the description
func (p *ProgressBar) SetDescription(desc string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.description = desc
	p.render()
}

// Finish completes the progress bar
func (p *ProgressBar) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = p.total
	p.done = true
	p.render()
	fmt.Fprintln(p.writer)
}

// FinishWithMessage completes with a custom message
func (p *ProgressBar) FinishWithMessage(message string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done = true
	fmt.Fprintf(p.writer, "\r\033[K✅ %s\n", message)
}

// FailWithMessage shows failure message
func (p *ProgressBar) FailWithMessage(message string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done = true
	fmt.Fprintf(p.writer, "\r\033[K❌ %s\n", message)
}

func (p *ProgressBar) render() {
	if p.done {
		return
	}

	percent := float64(p.current) / float64(p.total)
	if p.total == 0 {
		percent = 0
	}

	filled := int(percent * float64(p.width))
	if filled > p.width {
		filled = p.width
	}

	bar := strings.Repeat("█", filled) + strings.Repeat("░", p.width-filled)

	elapsed := time.Since(p.startTime)
	var eta string
	if percent > 0 && percent < 1 {
		remaining := time.Duration(float64(elapsed) / percent * (1 - percent))
		eta = fmt.Sprintf("ETA: %s", formatDuration(remaining))
	} else if percent >= 1 {
		eta = fmt.Sprintf("Done in %s", formatDuration(elapsed))
	} else {
		eta = "Calculating..."
	}

	// Clear line and print progress
	fmt.Fprintf(p.writer, "\r\033[K%s %s |%s| %d/%d (%.0f%%) %s",
		p.spinChars[p.spinner%len(p.spinChars)],
		p.description,
		bar,
		p.current,
		p.total,
		percent*100,
		eta,
	)

	p.spinner++
}

// Spinner is an indeterminate progress indicator
type Spinner struct {
	message   string
	writer    io.Writer
	stopCh    chan struct{}
	doneCh    chan struct{}
	mu        sync.Mutex
	running   bool
	spinChars []string
}

// NewSpinner creates a new spinner
func NewSpinner(message string) *Spinner {
	return &Spinner{
		message:   message,
		writer:    os.Stdout,
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
		spinChars: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

// Start starts the spinner
func (s *Spinner) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	go func() {
		defer close(s.doneCh)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		i := 0
		for {
			select {
			case <-s.stopCh:
				return
			case <-ticker.C:
				s.mu.Lock()
				msg := s.message
				s.mu.Unlock()
				fmt.Fprintf(s.writer, "\r\033[K%s %s", s.spinChars[i%len(s.spinChars)], msg)
				i++
			}
		}
	}()
}

// SetMessage updates the spinner message
func (s *Spinner) SetMessage(message string) {
	s.mu.Lock()
	s.message = message
	s.mu.Unlock()
}

// Stop stops the spinner with a success message
func (s *Spinner) Stop(message string) {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.mu.Unlock()

	close(s.stopCh)
	<-s.doneCh
	fmt.Fprintf(s.writer, "\r\033[K✅ %s\n", message)
}

// Fail stops the spinner with a failure message
func (s *Spinner) Fail(message string) {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.mu.Unlock()

	close(s.stopCh)
	<-s.doneCh
	fmt.Fprintf(s.writer, "\r\033[K❌ %s\n", message)
}

// MultiStepProgress tracks progress across multiple steps
type MultiStepProgress struct {
	steps       []Step
	currentStep int
	writer      io.Writer
	startTime   time.Time
}

// Step represents a single step in a multi-step process
type Step struct {
	Name        string
	Description string
	Status      StepStatus
	Duration    time.Duration
	Error       error
}

// StepStatus represents the status of a step
type StepStatus int

const (
	StepPending StepStatus = iota
	StepRunning
	StepCompleted
	StepFailed
	StepSkipped
)

// NewMultiStepProgress creates a new multi-step progress tracker
func NewMultiStepProgress(steps []string) *MultiStepProgress {
	m := &MultiStepProgress{
		steps:     make([]Step, len(steps)),
		writer:    os.Stdout,
		startTime: time.Now(),
	}
	for i, name := range steps {
		m.steps[i] = Step{Name: name, Status: StepPending}
	}
	return m
}

// StartStep starts the current step
func (m *MultiStepProgress) StartStep(description string) {
	if m.currentStep >= len(m.steps) {
		return
	}
	m.steps[m.currentStep].Status = StepRunning
	m.steps[m.currentStep].Description = description
	m.render()
}

// CompleteStep completes the current step and moves to next
func (m *MultiStepProgress) CompleteStep() {
	if m.currentStep >= len(m.steps) {
		return
	}
	m.steps[m.currentStep].Status = StepCompleted
	m.currentStep++
	m.render()
}

// FailStep marks the current step as failed
func (m *MultiStepProgress) FailStep(err error) {
	if m.currentStep >= len(m.steps) {
		return
	}
	m.steps[m.currentStep].Status = StepFailed
	m.steps[m.currentStep].Error = err
	m.render()
}

// SkipStep skips the current step
func (m *MultiStepProgress) SkipStep(reason string) {
	if m.currentStep >= len(m.steps) {
		return
	}
	m.steps[m.currentStep].Status = StepSkipped
	m.steps[m.currentStep].Description = reason
	m.currentStep++
	m.render()
}

func (m *MultiStepProgress) render() {
	fmt.Fprintf(m.writer, "\n")
	for i, step := range m.steps {
		var icon string
		switch step.Status {
		case StepPending:
			icon = "○"
		case StepRunning:
			icon = "◐"
		case StepCompleted:
			icon = "✓"
		case StepFailed:
			icon = "✗"
		case StepSkipped:
			icon = "⊘"
		}

		stepNum := fmt.Sprintf("[%d/%d]", i+1, len(m.steps))
		desc := step.Description
		if desc == "" {
			desc = step.Name
		}

		fmt.Fprintf(m.writer, "  %s %s %s\n", icon, stepNum, desc)
		if step.Error != nil {
			fmt.Fprintf(m.writer, "       └─ Error: %v\n", step.Error)
		}
	}
	fmt.Fprintf(m.writer, "\n")
}

// Finish prints the final summary
func (m *MultiStepProgress) Finish() {
	elapsed := time.Since(m.startTime)
	completed := 0
	failed := 0
	skipped := 0

	for _, step := range m.steps {
		switch step.Status {
		case StepCompleted:
			completed++
		case StepFailed:
			failed++
		case StepSkipped:
			skipped++
		}
	}

	if failed > 0 {
		fmt.Fprintf(m.writer, "❌ Failed: %d completed, %d failed, %d skipped (%s)\n",
			completed, failed, skipped, formatDuration(elapsed))
	} else {
		fmt.Fprintf(m.writer, "✅ Complete: %d steps in %s\n",
			completed, formatDuration(elapsed))
	}
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
}
