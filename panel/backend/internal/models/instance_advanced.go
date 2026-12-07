package models

import (
	"encoding/json"
	"time"
)

// Instance advanced feature models: per-instance automation jobs and their
// run history, snapshots, the instance audit log, and the cached live-state
// blob. These back internal/repository/instance_advanced_repo.go,
// automation_repo.go, and the handlers/scheduler/cron that consume them.
//
// They are intentionally plain data-carrier structs; JSON tags mirror the
// field the (un)marshalling code in the repos relies on, and time fields use
// the same SQLite TEXT "2006-01-02 15:04:05" convention the rest of the
// panel uses (parsed in the repos).

// Secrets are stored encrypted at the panel layer with AES-256-GCM; the
// master key is read from KSPANEL_MASTER_KEY (or minted in-memory for a
// throwaway install). The ValueBlob is the sealed nonce||ciphertext||tag —
// it never serialises over JSON; the list endpoint returns MaskedValue or
// the cleartext (for non-secret env) instead.
type Secret struct {
	ID          int64     `json:"id"`
	InstanceID  int64     `json:"instance_id"`
	Key         string    `json:"key"`
	ValueBlob   []byte    `json:"-"`               // sealed; never serialised
	Value       string    `json:"value,omitempty"` // populated for non-secret env / reveal
	MaskedValue string    `json:"masked_value,omitempty"`
	IsSecret    bool      `json:"is_secret"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Automation is one scheduled (or on-demand) task attached to an
// instance. The scheduler (internal/scheduler) selects enabled jobs whose
// next_run_at has passed and fires them on the owning edge; runs are
// recorded as AutomationRun rows for the audit strip.
//
// Kind selects what a fire does:
//   - KindShell  runs Command inside the instance via /bin/sh -c (the
//     original behaviour; Payload stays empty).
//   - KindPower  issues a lifecycle op on the instance itself; Payload is
//     one of start|stop|restart|kill and Command stays empty.
//   - KindAction invokes a template action by ID; Payload is the action ID
//     and Command stays empty.
//
// destroy/reinstall are deliberately NOT power ops: an unattended scheduler
// firing either would be a data-loss footgun.
type Automation struct {
	ID         int64            `json:"id"`
	InstanceID int64            `json:"instance_id"`
	Name       string           `json:"name"`
	Command    string           `json:"command"`
	Kind       string           `json:"kind"`
	Payload    string           `json:"payload,omitempty"`
	Schedule   string           `json:"schedule"`
	Enabled    bool             `json:"enabled"`
	SecretRefs []string         `json:"secret_refs"`
	TimeoutSec int              `json:"timeout_sec"`
	Steps      []AutomationStep `json:"steps,omitempty"`
	// Timezone is an IANA location name (e.g. Europe/Berlin) used to evaluate
	// Schedule. Empty preserves the historical panel-local behaviour.
	Timezone string `json:"timezone"`
	// Paused stops the cron arming without clearing Enabled, so an operator
	// can suspend a schedule temporarily and resume it with one click.
	Paused bool `json:"paused"`
	// MaxRetries / RetryDelaySec retry a failed whole-job execution
	// (0 retries = the historical single attempt).
	MaxRetries    int `json:"max_retries"`
	RetryDelaySec int `json:"retry_delay_sec"`
	// OverlapPolicy is skip (default: never run the same job twice at the
	// same time) or allow.
	OverlapPolicy string     `json:"overlap_policy"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	NextRunAt     *time.Time `json:"next_run_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	// Distributed-runner lock state. Never serialised: it is internal
	// coordination state that changes on every tick.
	LockToken   string     `json:"-"`
	LockOwner   string     `json:"-"`
	LockedUntil *time.Time `json:"-"`
}

// AutomationStep is one ordered unit inside a multi-step automation job.
// Kind reuses the job kinds (shell runs Command via /bin/sh -c; power
// issues start|stop|restart|kill from Payload; action invokes a template
// action ID from Payload). If gates execution GitHub-Actions style:
// "success" (default: run only when every previous step succeeded),
// "failure" (run only when a previous step failed), "always" (run
// regardless). Empty Steps on a job means legacy single-shot mode (the
// top-level kind/payload/command fire once).
type AutomationStep struct {
	Name       string `json:"name"`
	Kind       string `json:"kind,omitempty"`
	Command    string `json:"command,omitempty"`
	Payload    string `json:"payload,omitempty"`
	If         string `json:"if,omitempty"`
	TimeoutSec int    `json:"timeout_sec,omitempty"`
	// DelaySec waits before the step runs (0 = run immediately).
	DelaySec int `json:"delay_sec,omitempty"`
	// Retries / RetryDelaySec apply to this step only (0 = one attempt).
	Retries       int `json:"retries,omitempty"`
	RetryDelaySec int `json:"retry_delay_sec,omitempty"`
	// AbortOnFailure stops the whole plan after this step fails. Default
	// false preserves the historical GitHub-style "continue with if-gating"
	// behaviour for existing rows.
	AbortOnFailure bool `json:"abort_on_failure,omitempty"`
}

// Automation job kinds (instance_automation.kind).
const (
	// AutomationKindShell runs the job's command via /bin/sh -c.
	AutomationKindShell = "shell"
	// AutomationKindPower issues a lifecycle op (payload start|stop|restart|kill).
	AutomationKindPower = "power"
	// AutomationKindAction invokes a template action (payload = action ID).
	AutomationKindAction = "action"
	// AutomationKindBackup creates an instance snapshot through the owning
	// edge (payload is an optional label prefix). This is a real backup
	// action, not a shell alias.
	AutomationKindBackup = "backup"
)

// AutomationPowerOps is the allow-list for power-job payloads. destroy and
// reinstall are excluded on purpose (see Automation).
var AutomationPowerOps = []string{"start", "stop", "restart", "kill"}

// NormalizeAutomationKind folds any unknown/empty kind to shell so old rows
// and old clients keep working.
func NormalizeAutomationKind(k string) string {
	switch k {
	case AutomationKindPower, AutomationKindAction, AutomationKindBackup:
		return k
	default:
		return AutomationKindShell
	}
}

// IsAutomationPowerOp reports whether op is a valid power-job payload.
func IsAutomationPowerOp(op string) bool {
	for _, o := range AutomationPowerOps {
		if o == op {
			return true
		}
	}
	return false
}

// Automation step conditions (job.steps[].if), GitHub-Actions style.
const (
	// AutomationIfSuccess runs the step only when every previous step
	// succeeded (also the default when if is empty/unknown).
	AutomationIfSuccess = "success"
	// AutomationIfFailure runs the step only when a previous step failed.
	AutomationIfFailure = "failure"
	// AutomationIfAlways runs the step regardless of previous outcome.
	AutomationIfAlways = "always"
)

// NormalizeAutomationIf folds aliases/typos to the canonical condition.
// Accepts success/succeed/succeeded, failure/failed/fail, always/alway;
// anything else (including empty) becomes success.
func NormalizeAutomationIf(v string) string {
	switch v {
	case AutomationIfFailure, "failed", "fail", "on-failure", "on_failure":
		return AutomationIfFailure
	case AutomationIfAlways, "alway", "alwys", "always()":
		return AutomationIfAlways
	default:
		return AutomationIfSuccess
	}
}

// AutomationTrigger is the categorical reason a run was launched. The
// scheduler sets "schedule"; the manual TriggerRunHandler sets "manual". Kept
// as a typed string (not an int) so the audit log / run rows read cleanly in
// SQLite without a lookup table.
type AutomationTrigger string

const (
	// AutomationTriggerManual marks an on-demand run fired by TriggerRunHandler.
	AutomationTriggerManual AutomationTrigger = "manual"
	// AutomationTriggerSchedule marks a run fired by the cron scheduler.
	AutomationTriggerSchedule AutomationTrigger = "schedule"
)

// Automation overlaps: skip prevents a second concurrent execution of the
// same job; allow lets scheduled occurrences overlap when the previous run
// is still in flight. skip is the safe default.
const (
	AutomationOverlapSkip  = "skip"
	AutomationOverlapAllow = "allow"
)

// NormalizeAutomationOverlap folds unknown values to the safe skip default.
func NormalizeAutomationOverlap(v string) string {
	if v == AutomationOverlapAllow {
		return AutomationOverlapAllow
	}
	return AutomationOverlapSkip
}

// Automation run statuses persisted in automation_runs.status.
const (
	AutomationRunPending   = "pending"
	AutomationRunRunning   = "running"
	AutomationRunRetrying  = "retrying"
	AutomationRunSuccess   = "success"
	AutomationRunFailed    = "failed"
	AutomationRunCancelled = "cancelled"
	AutomationRunSkipped   = "skipped"
)

// AutomationTaskResult is the persisted per-task outcome of a run. It lets
// the UI point at the exact failing task instead of making the operator
// parse the aggregated stderr blob.
type AutomationTaskResult struct {
	Index         int    `json:"index"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Status        string `json:"status"` // success|failed|skipped|cancelled
	Attempts      int    `json:"attempts"`
	ExitCode      int    `json:"exit_code"`
	DurationMS    int64  `json:"duration_ms"`
	Stdout        string `json:"stdout,omitempty"`
	Stderr        string `json:"stderr,omitempty"`
	Error         string `json:"error,omitempty"`
	SkippedReason string `json:"skipped_reason,omitempty"`
}

// AutomationRun is the captured outcome of one automation job execution. The
// stdout/stderr/exit_code are captured by the edge and echoed back; the panel
// stores them verbatim (with secret values redacted) so the run history can
// replay and diagnose every execution.
type AutomationRun struct {
	ID int64 `json:"id"`
	// ExecutionID is a unique, retry-stable idempotency key generated before
	// the run starts. It survives worker restarts so two workers cannot
	// accidentally adopt the same execution.
	ExecutionID string `json:"execution_id"`
	JobID       int64  `json:"job_id"`
	InstanceID  int64  `json:"instance_id"`
	Trigger     string `json:"trigger"`
	Command     string `json:"command"`
	Status      string `json:"status"`
	// Attempt is the 1-based current/final whole-job attempt; MaxAttempts is
	// 1 + the job's configured retry count at execution time.
	Attempt     int `json:"attempt"`
	MaxAttempts int `json:"max_attempts"`
	// ScheduledFor is the cron instant this run was due for (nil for
	// manual runs).
	ScheduledFor    *time.Time             `json:"scheduled_for,omitempty"`
	Stdout          string                 `json:"stdout,omitempty"`
	Stderr          string                 `json:"stderr,omitempty"`
	ExitCode        int                    `json:"exit_code"`
	DurationMS      int64                  `json:"duration_ms,omitempty"`
	Error           string                 `json:"error,omitempty"`
	Steps           []AutomationTaskResult `json:"steps,omitempty"`
	WorkerID        string                 `json:"-"`
	LeaseUntil      *time.Time             `json:"-"`
	CancelRequested bool                   `json:"cancel_requested,omitempty"`
	StartedAt       time.Time              `json:"started_at"`
	FinishedAt      *time.Time             `json:"finished_at,omitempty"`
}

// InstanceSnapshot is a restore point the edge captured for an instance.
// ExternalRef is the opaque ksedge-side handle; the panel only records the
// metadata so the UI can offer a rollback. Deletion removes the row; the
// edge garbage-collects the actual snapshot by external ref on its own.
type InstanceSnapshot struct {
	ID          int64     `json:"id"`
	InstanceID  int64     `json:"instance_id"`
	Name        string    `json:"name"`
	ExternalRef string    `json:"external_ref,omitempty"`
	SizeBytes   int64     `json:"size_bytes,omitempty"`
	Note        string    `json:"note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// InstanceAuditRow is one entry in the per-instance audit feed. Rows are
// read from canonical activity_logs; Source/Metadata/IP/UserAgent are omitted
// (or redacted) unless the caller holds AUDIT_VIEW_METADATA.
type InstanceAuditRow struct {
	ID         int64           `json:"id"`
	InstanceID int64           `json:"instance_id"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	Detail     string          `json:"detail,omitempty"`
	Source     string          `json:"source,omitempty"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
	IPAddress  string          `json:"ip_address,omitempty"`
	UserAgent  string          `json:"user_agent,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

// InstanceLiveState is the cached, most-recently-reported runtime state of an
// instance. The edge streams this on a heartbeat; the panel caches the last
// blob so the detail page paints instantly instead of waiting on an edge RPC.
// Metrics/Processes/Ports/Info are opaque JSON kept verbatim from the edge.
type InstanceLiveState struct {
	InstanceID int64     `json:"instance_id"`
	UpdatedAt  time.Time `json:"updated_at"`
	Metrics    string    `json:"metrics"`
	Processes  string    `json:"processes"`
	Ports      string    `json:"ports"`
	Info       string    `json:"info"`
}
