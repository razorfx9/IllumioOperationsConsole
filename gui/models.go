package gui

import "time"

type FieldDescriptor struct {
	Name        string   `json:"name"`
	Shorthand   string   `json:"shorthand,omitempty"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Default     any      `json:"default,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Advanced    bool     `json:"advanced,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
	Hidden      bool     `json:"hidden,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Position    int      `json:"position,omitempty"`
}

type CommandDescriptor struct {
	Name         string            `json:"name"`
	Use          string            `json:"use"`
	Title        string            `json:"title"`
	Short        string            `json:"short"`
	Long         string            `json:"long,omitempty"`
	Category     string            `json:"category"`
	Fields       []FieldDescriptor `json:"fields"`
	Mutating     bool              `json:"mutating"`
	Deprecated   bool              `json:"deprecated,omitempty"`
	Hidden       bool              `json:"hidden,omitempty"`
	Prerequisite string            `json:"prerequisite,omitempty"`
	TargetMode   string            `json:"targetMode,omitempty"`
}

type PCEProfile struct {
	Name       string `json:"name"`
	FQDN       string `json:"fqdn"`
	Port       int    `json:"port"`
	Org        int    `json:"org"`
	User       string `json:"user,omitempty"`
	Proxy      string `json:"proxy,omitempty"`
	DisableTLS bool   `json:"disableTLS"`
	IsDefault  bool   `json:"isDefault"`
	HasSecret  bool   `json:"hasSecret"`
}

type TenantProfile struct {
	Name      string `json:"name"`
	TenantID  string `json:"tenantId"`
	ClientID  string `json:"clientId,omitempty"`
	HasSecret bool   `json:"hasSecret"`
}

type AppSettings struct {
	ReducedEffects bool     `json:"reducedEffects"`
	Favorites      []string `json:"favorites"`
	RecentCommands []string `json:"recentCommands"`
	ActiveModule   string   `json:"activeModule,omitempty"`
}

type AppState struct {
	Version       string                  `json:"version"`
	Paths         PortablePaths           `json:"paths"`
	PCEs          []PCEProfile            `json:"pces"`
	Tenants       []TenantProfile         `json:"tenants"`
	Settings      AppSettings             `json:"settings"`
	Prerequisites map[string]Prerequisite `json:"prerequisites"`
	ActiveJob     *JobStatus              `json:"activeJob,omitempty"`
}

type RunRequest struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"arguments"`
	Flags       map[string]any    `json:"flags"`
	SecretFlags map[string]string `json:"secretFlags,omitempty"`
	PCEs        []string          `json:"pces,omitempty"`
	Apply       bool              `json:"apply"`
	Confirmed   bool              `json:"confirmed"`
}

type Artifact struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type JobStatus struct {
	ID          string     `json:"id"`
	Command     string     `json:"command"`
	State       string     `json:"state"`
	RunDir      string     `json:"runDir"`
	Targets     []string   `json:"targets,omitempty"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	ExitCode    int        `json:"exitCode"`
	Error       string     `json:"error,omitempty"`
	Artifacts   []Artifact `json:"artifacts,omitempty"`
}

type JobEvent struct {
	JobID   string `json:"jobId"`
	Stream  string `json:"stream"`
	Message string `json:"message"`
}

type Prerequisite struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Message   string `json:"message"`
}

type ProfileRequest struct {
	Profile PCEProfile `json:"profile"`
	APIUser string     `json:"apiUser"`
	APIKey  string     `json:"apiKey"`
}

type TenantRequest struct {
	Profile      TenantProfile `json:"profile"`
	ClientSecret string        `json:"clientSecret"`
}
