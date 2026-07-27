package gui

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/razorfx9/IllumioOperationsConsole/utils"
)

type queuedJob struct {
	request RunRequest
	status  *JobStatus
}

type JobManager struct {
	paths     PortablePaths
	storage   *Storage
	emit      func(string, any)
	queue     chan *queuedJob
	done      chan struct{}
	mu        sync.RWMutex
	jobs      []*JobStatus
	active    *queuedJob
	process   *processContainer
	cancelled map[string]bool
	onStart   func(RunRequest)
	onFinish  func(RunRequest)
}

func (m *JobManager) SetLifecycleCallbacks(onStart, onFinish func(RunRequest)) {
	m.mu.Lock()
	m.onStart = onStart
	m.onFinish = onFinish
	m.mu.Unlock()
}

func NewJobManager(paths PortablePaths, storage *Storage, emit func(string, any)) *JobManager {
	manager := &JobManager{
		paths: paths, storage: storage, emit: emit, queue: make(chan *queuedJob, 32), done: make(chan struct{}), jobs: []*JobStatus{}, cancelled: map[string]bool{},
	}
	go manager.loop()
	return manager
}

func (m *JobManager) Enqueue(request RunRequest) (JobStatus, error) {
	if strings.TrimSpace(request.Command) == "" {
		return JobStatus{}, errors.New("command is required")
	}
	if requestNeedsConfirmation(request) && !request.Confirmed {
		return JobStatus{}, errors.New("this request changes an external system and requires confirmation")
	}
	if requestHasExternalEffect(request) {
		request.Apply = true
	}
	id := strings.ToLower(uuid.NewString())
	runName := time.Now().Format("20060102-150405") + "-" + sanitizeFilename(request.Command) + "-" + id[:8]
	runDir := filepath.Join(m.paths.RunsDir, runName)
	if err := os.MkdirAll(runDir, 0700); err != nil {
		return JobStatus{}, err
	}
	status := &JobStatus{ID: id, Command: request.Command, State: "queued", RunDir: runDir, Targets: append([]string(nil), request.PCEs...), ExitCode: -1}
	job := &queuedJob{request: request, status: status}
	select {
	case m.queue <- job:
		m.mu.Lock()
		m.jobs = append([]*JobStatus{status}, m.jobs...)
		m.mu.Unlock()
		m.emit("amber:job-status", cloneStatus(status))
		return *cloneStatus(status), nil
	default:
		_ = os.RemoveAll(runDir)
		return JobStatus{}, errors.New("job queue is full")
	}
}

func (m *JobManager) Active() *JobStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.active == nil {
		return nil
	}
	return cloneStatus(m.active.status)
}

func (m *JobManager) List() []JobStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]JobStatus, 0, len(m.jobs))
	for _, status := range m.jobs {
		result = append(result, *cloneStatus(status))
	}
	return result
}

func (m *JobManager) Cancel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil || m.active.status.ID != id {
		return errors.New("job is not currently running")
	}
	m.cancelled[id] = true
	if m.process != nil {
		return m.process.Kill()
	}
	return nil
}

func (m *JobManager) Shutdown() {
	select {
	case <-m.done:
		return
	default:
		close(m.done)
	}
	m.mu.Lock()
	if m.process != nil {
		_ = m.process.Kill()
	}
	m.mu.Unlock()
}

func (m *JobManager) loop() {
	for {
		select {
		case <-m.done:
			return
		case job := <-m.queue:
			m.execute(job)
		}
	}
}

func (m *JobManager) execute(job *queuedJob) {
	m.mu.RLock()
	onStart := m.onStart
	onFinish := m.onFinish
	m.mu.RUnlock()
	if onStart != nil {
		onStart(job.request)
	}
	if onFinish != nil {
		defer onFinish(job.request)
	}
	now := time.Now()
	m.mu.Lock()
	m.active = job
	job.status.State = "running"
	job.status.StartedAt = &now
	m.mu.Unlock()
	m.emit("amber:job-status", cloneStatus(job.status))

	transcriptPath := filepath.Join(job.status.RunDir, "transcript.txt")
	transcript, err := os.OpenFile(transcriptPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		m.finish(job, 1, err)
		return
	}
	defer transcript.Close()
	writer := &safeWriter{writer: transcript}

	configFile := m.paths.ConfigFile
	isolatedConfig := job.request.Command == "pce-add" || job.request.Command == "tenant-add"
	if isolatedConfig {
		configFile = filepath.Join(job.status.RunDir, ".working-pce.yaml")
		content, readErr := os.ReadFile(m.paths.ConfigFile)
		if readErr != nil {
			m.finish(job, 1, readErr)
			return
		}
		if writeErr := os.WriteFile(configFile, content, 0600); writeErr != nil {
			m.finish(job, 1, writeErr)
			return
		}
		defer os.Remove(configFile)
	}

	targets := job.request.PCEs
	if isolatedConfig || job.request.Command == "pce-remove" {
		targets = nil
	}
	if len(targets) == 0 {
		targets = []string{""}
	}
	exitCode := 0
	for _, target := range targets {
		if target != "" {
			m.output(job.status.ID, writer, "system", fmt.Sprintf("\n=== TARGET PCE: %s ===\n", target))
		}
		code, runErr := m.executeTarget(job, target, configFile, writer)
		if runErr != nil {
			exitCode = code
			m.output(job.status.ID, writer, "stderr", runErr.Error()+"\n")
		}
	}
	if exitCode == 0 && isolatedConfig {
		if importErr := m.storage.ImportConfig(configFile); importErr != nil {
			exitCode = 1
			m.output(job.status.ID, writer, "stderr", "could not commit encrypted profile: "+importErr.Error()+"\n")
		}
	}
	if exitCode == 0 && job.request.Command == "pce-remove" && len(job.request.Arguments) == 1 {
		if removeErr := m.storage.RemoveProfile(job.request.Arguments[0]); removeErr != nil {
			exitCode = 1
			m.output(job.status.ID, writer, "stderr", "could not remove profile from encrypted vault: "+removeErr.Error()+"\n")
		}
	}
	m.finish(job, exitCode, nil)
}

func (m *JobManager) executeTarget(job *queuedJob, target, configFile string, transcript *safeWriter) (int, error) {
	arguments, err := buildArgumentsForConfig(job.request, target, m.paths, job.status.RunDir, configFile)
	if err != nil {
		return 1, err
	}
	executable, err := os.Executable()
	if err != nil {
		return 1, err
	}
	command := exec.Command(executable, append([]string{"--amber-worker"}, arguments...)...)
	command.Dir = job.status.RunDir
	prepareHiddenCommand(command)

	vault, err := LoadVault(m.paths.VaultFile)
	if err != nil {
		return 1, err
	}
	secretPayload, _ := json.Marshal(vault)
	secretFlags, _ := json.Marshal(job.request.SecretFlags)
	command.Env = append(os.Environ(),
		utils.AmberSecretsEnv+"="+base64.StdEncoding.EncodeToString(secretPayload),
		secretFlagsEnv+"="+base64.StdEncoding.EncodeToString(secretFlags),
	)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return 1, err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return 1, err
	}
	container, err := startContainedProcess(command)
	if err != nil {
		return 1, err
	}
	m.mu.Lock()
	m.process = container
	m.mu.Unlock()

	var streams sync.WaitGroup
	streams.Add(2)
	go func() { defer streams.Done(); m.stream(job.status.ID, "stdout", stdout, transcript) }()
	go func() { defer streams.Done(); m.stream(job.status.ID, "stderr", stderr, transcript) }()
	waitErr := command.Wait()
	streams.Wait()
	container.Close()
	m.mu.Lock()
	m.process = nil
	m.mu.Unlock()
	if waitErr != nil {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			return exitErr.ExitCode(), fmt.Errorf("command exited with code %d", exitErr.ExitCode())
		}
		return 1, waitErr
	}
	return 0, nil
}

func (m *JobManager) stream(jobID, stream string, reader io.Reader, transcript *safeWriter) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		m.output(jobID, transcript, stream, scanner.Text()+"\n")
	}
	if err := scanner.Err(); err != nil {
		m.output(jobID, transcript, "stderr", "stream error: "+err.Error()+"\n")
	}
}

func (m *JobManager) output(jobID string, transcript *safeWriter, stream, message string) {
	_, _ = transcript.Write([]byte(message))
	m.emit("amber:job-output", JobEvent{JobID: jobID, Stream: stream, Message: message})
}

func (m *JobManager) finish(job *queuedJob, exitCode int, jobErr error) {
	completed := time.Now()
	artifacts, _ := collectArtifacts(job.status.RunDir)
	m.mu.Lock()
	job.status.CompletedAt = &completed
	job.status.ExitCode = exitCode
	job.status.Artifacts = artifacts
	if m.cancelled[job.status.ID] {
		job.status.State = "cancelled"
		job.status.Error = "cancelled by user"
		delete(m.cancelled, job.status.ID)
	} else if jobErr != nil {
		job.status.State = "failed"
		job.status.Error = jobErr.Error()
	} else if exitCode != 0 {
		job.status.State = "failed"
	} else {
		job.status.State = "completed"
	}
	m.active = nil
	m.process = nil
	status := cloneStatus(job.status)
	m.mu.Unlock()
	m.emit("amber:job-status", status)
}

func buildArguments(request RunRequest, target string, paths PortablePaths, runDir string) ([]string, error) {
	return buildArgumentsForConfig(request, target, paths, runDir, paths.ConfigFile)
}

func buildArgumentsForConfig(request RunRequest, target string, paths PortablePaths, runDir, configFile string) ([]string, error) {
	arguments := []string{request.Command}
	for _, value := range request.Arguments {
		if strings.TrimSpace(value) != "" {
			arguments = append(arguments, value)
		}
	}
	reserved := stringSet("pce", "config-file", "log-file", "update-pce", "no-prompt")
	for _, name := range sortedKeys(request.Flags) {
		if reserved[name] || isSensitiveRequestFlag(request.Command, name) {
			continue
		}
		value := request.Flags[name]
		switch typed := value.(type) {
		case bool:
			if typed {
				arguments = append(arguments, "--"+name)
			}
		case float64:
			arguments = append(arguments, "--"+name, strconv.FormatFloat(typed, 'f', -1, 64))
		case []any:
			items := make([]string, 0, len(typed))
			for _, item := range typed {
				items = append(items, fmt.Sprint(item))
			}
			if len(items) > 0 {
				arguments = append(arguments, "--"+name, strings.Join(items, ","))
			}
		case []string:
			if len(typed) > 0 {
				arguments = append(arguments, "--"+name, strings.Join(typed, ","))
			}
		default:
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				arguments = append(arguments, "--"+name, text)
			}
		}
	}
	if target != "" && request.Command != "all-pces" && request.Command != "target-pces" {
		arguments = append(arguments, "--pce", target)
	}
	if request.Command == "pce-add" && !containsArgument(arguments, "--port") {
		// The legacy command prompts when --port is absent. A GUI worker has no
		// stdin, so a failed prompt used to leave the port at its zero value.
		arguments = append(arguments, "--port", "8443")
	}
	if request.Command == "pce-add" && !containsArgument(arguments, "--disable-tls-verification") {
		arguments = append(arguments, "--disable-tls-verification", "false")
	}
	if request.Apply {
		arguments = append(arguments, "--update-pce", "--no-prompt")
		if request.Command == "dag-sync" && !containsArgument(arguments, "--update-panos") {
			arguments = append(arguments, "--update-panos")
		}
	}
	arguments = append(arguments,
		"--config-file", configFile,
		"--log-file", filepath.Join(runDir, "workloader.log"),
	)
	return arguments, nil
}

func isSensitiveRequestFlag(command, name string) bool {
	// This is the pce-add authentication-mode switch, not an API key value.
	// The actual credential is --api-secret and travels through SecretFlags.
	if command == "pce-add" && name == "api-key" {
		return false
	}
	return isSensitiveName(name)
}

func requestNeedsConfirmation(request RunRequest) bool {
	return request.Apply || requestHasExternalEffect(request)
}

func requestHasExternalEffect(request RunRequest) bool {
	for _, name := range []string{"update-panos", "clean", "clear-keys", "provision"} {
		if value, ok := request.Flags[name]; ok && fmt.Sprint(value) != "false" && fmt.Sprint(value) != "" && fmt.Sprint(value) != "0" {
			return true
		}
	}
	if request.Command == "pce-add" && !truthyFlag(request.Flags, "api-key") && !truthyFlag(request.Flags, "no-auth") && !truthyFlag(request.Flags, "session") {
		// Password authentication creates a Workloader API key on the PCE.
		return true
	}
	return false
}

func truthyFlag(flags map[string]any, name string) bool {
	value, ok := flags[name]
	if !ok {
		return false
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(fmt.Sprint(value)))
	return err == nil && parsed
}

func collectArtifacts(runDir string) ([]Artifact, error) {
	artifacts := []Artifact{}
	err := filepath.Walk(runDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		artifacts = append(artifacts, Artifact{Name: info.Name(), Path: path, Size: info.Size()})
		return nil
	})
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].Name < artifacts[j].Name })
	return artifacts, err
}

func sanitizeFilename(value string) string {
	value = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, value)
	return strings.Trim(value, "-")
}

func containsArgument(arguments []string, expected string) bool {
	for _, argument := range arguments {
		if argument == expected {
			return true
		}
	}
	return false
}

func cloneStatus(status *JobStatus) *JobStatus {
	if status == nil {
		return nil
	}
	copy := *status
	copy.Targets = append([]string(nil), status.Targets...)
	copy.Artifacts = append([]Artifact(nil), status.Artifacts...)
	return &copy
}

type safeWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *safeWriter) Write(content []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(content)
}
