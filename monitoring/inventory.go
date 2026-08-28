package monitoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const inventoryPageSize = 500

// InventoryState is safe to expose through Wails. It deliberately contains no
// connection details or credentials.
type InventoryState struct {
	Profile       string              `json:"profile"`
	PolicyVersion string              `json:"policyVersion"`
	Status        string              `json:"status"`
	Message       string              `json:"message,omitempty"`
	LastUpdated   *time.Time          `json:"lastUpdated,omitempty"`
	Workloads     []InventoryWorkload `json:"workloads"`
	Categories    []InventoryCategory `json:"categories"`
}

type InventoryLabel struct {
	Href  string `json:"href"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

type InventoryWorkload struct {
	Href            string           `json:"href"`
	Name            string           `json:"name"`
	Hostname        string           `json:"hostname"`
	Labels          []InventoryLabel `json:"labels"`
	IPAddresses     []string         `json:"ipAddresses"`
	OS              string           `json:"os"`
	Managed         bool             `json:"managed"`
	LifecycleAt     string           `json:"lifecycleAt,omitempty"`
	LifecycleKind   string           `json:"lifecycleKind"`
	RulesetCount    int              `json:"rulesetCount"`
	RulesetNames    []string         `json:"rulesetNames,omitempty"`
	EnforcementMode string           `json:"enforcementMode,omitempty"`
}

type InventoryCategory struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Count  int               `json:"count"`
	Status FetchStatus       `json:"status"`
	Items  []InventoryObject `json:"items"`
}

type InventoryObject struct {
	Href        string            `json:"href"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Type        string            `json:"type"`
	CreatedAt   string            `json:"createdAt,omitempty"`
	UpdatedAt   string            `json:"updatedAt,omitempty"`
	Details     map[string]string `json:"details,omitempty"`
}

type inventoryDescriptor struct {
	Key        string
	Name       string
	Path       string
	Versioned  bool
	SingleItem bool
}

var inventoryDescriptors = []inventoryDescriptor{
	{Key: "labels", Name: "Labels", Path: "/labels"},
	{Key: "label_groups", Name: "Label Groups", Path: "/label_groups", Versioned: true},
	{Key: "services", Name: "Services", Path: "/services", Versioned: true},
	{Key: "ip_lists", Name: "IP Lists", Path: "/ip_lists", Versioned: true},
	{Key: "rule_sets", Name: "Rule Sets", Path: "/rule_sets", Versioned: true},
	{Key: "virtual_services", Name: "Virtual Services", Path: "/virtual_services", Versioned: true},
	{Key: "virtual_servers", Name: "Virtual Servers", Path: "/virtual_servers", Versioned: true},
	{Key: "secure_connect_gateways", Name: "SecureConnect Gateways", Path: "/secure_connect_gateways", Versioned: true},
	{Key: "enforcement_boundaries", Name: "Enforcement Boundaries", Path: "/enforcement_boundaries", Versioned: true},
	{Key: "firewall_settings", Name: "Firewall Settings", Path: "/firewall_settings", Versioned: true, SingleItem: true},
	{Key: "security_principals", Name: "Security Principals", Path: "/security_principals"},
	{Key: "pairing_profiles", Name: "Pairing Profiles", Path: "/pairing_profiles"},
}

func (s *Service) Inventory() InventoryState {
	s.inventoryMu.RLock()
	state := s.inventory
	s.inventoryMu.RUnlock()
	return state
}

func (s *Service) RefreshInventory(policyVersion string) (InventoryState, error) {
	policyVersion = strings.ToLower(strings.TrimSpace(policyVersion))
	if policyVersion == "" {
		policyVersion = "active"
	}
	if policyVersion != "active" && policyVersion != "draft" {
		return s.Inventory(), errors.New("policy version must be active or draft")
	}

	s.collectMu.Lock()
	defer s.collectMu.Unlock()

	s.mu.RLock()
	profile := s.state.ActiveProfile
	paused := s.paused
	dirty := s.engineDirty || s.engineProfile != profile
	baseContext := s.ctx
	s.mu.RUnlock()
	if profile == "" {
		return s.setInventoryError(profile, policyVersion, "Select a vaulted PCE profile before loading inventory")
	}
	if paused {
		return s.setInventoryError(profile, policyVersion, "Inventory is paused while a Workloader job has API priority")
	}
	credentials, err := s.resolver.ResolvePCECredentials(profile)
	if err != nil {
		return s.setInventoryError(profile, policyVersion, err.Error())
	}
	if dirty {
		if err := s.ensureEngine(profile, credentials); err != nil {
			return s.setInventoryError(profile, policyVersion, err.Error())
		}
	}
	if baseContext == nil {
		baseContext = currentAPIRequestContext()
	}
	cycleContext, cancel := contextWithCancel(baseContext)
	s.mu.Lock()
	s.cycleCancel = cancel
	s.mu.Unlock()
	setAPIRequestContext(cycleContext)
	s.setInventory(InventoryState{
		Profile: profile, PolicyVersion: policyVersion, Status: "collecting",
		Message:   "Retrieving workloads and policy objects from the PCE",
		Workloads: []InventoryWorkload{}, Categories: []InventoryCategory{},
	})

	state := collectInventory(profile, policyVersion)
	wasCancelled := cycleContext.Err() != nil
	cancel()
	setAPIRequestContext(baseContext)
	s.mu.Lock()
	if s.state.ActiveProfile == profile {
		s.cycleCancel = nil
	}
	activeProfile := s.state.ActiveProfile
	paused = s.paused
	s.mu.Unlock()
	if activeProfile != profile {
		return s.Inventory(), errors.New("inventory collection was cancelled")
	}
	if wasCancelled {
		state = s.Inventory()
		state.Status = "idle"
		state.Message = "Inventory collection was cancelled"
		if paused {
			state.Status = "paused"
			state.Message = "Inventory is paused while a Workloader job has API priority"
		}
		s.setInventory(state)
		return state, errors.New("inventory collection was cancelled")
	}
	s.setInventory(state)
	if state.Status == "error" {
		return state, errors.New(state.Message)
	}
	return state, nil
}

// contextWithCancel is kept as a small seam for lifecycle tests.
var contextWithCancel = func(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(parent)
}

func (s *Service) setInventory(state InventoryState) {
	if state.Workloads == nil {
		state.Workloads = []InventoryWorkload{}
	}
	if state.Categories == nil {
		state.Categories = []InventoryCategory{}
	}
	s.inventoryMu.Lock()
	s.inventory = state
	s.inventoryMu.Unlock()
	if s.emit != nil {
		s.emit("monitoring:inventory", state)
	}
}

func (s *Service) setInventoryError(profile, policyVersion, message string) (InventoryState, error) {
	state := InventoryState{
		Profile: profile, PolicyVersion: policyVersion, Status: "error", Message: message,
		Workloads: []InventoryWorkload{}, Categories: []InventoryCategory{},
	}
	s.setInventory(state)
	return state, errors.New(message)
}

func (s *Service) clearInventory(profile string) {
	s.setInventory(InventoryState{
		Profile: strings.TrimSpace(profile), PolicyVersion: "active", Status: "idle",
		Message:   "Open Inventory to retrieve workloads and policy objects",
		Workloads: []InventoryWorkload{}, Categories: []InventoryCategory{},
	})
}

func collectInventory(profile, policyVersion string) InventoryState {
	now := time.Now().UTC()
	state := InventoryState{
		Profile: profile, PolicyVersion: policyVersion, Status: "ready", LastUpdated: &now,
		Workloads: []InventoryWorkload{}, Categories: make([]InventoryCategory, 0, len(inventoryDescriptors)),
	}
	configMutex.RLock()
	base := strings.TrimSuffix(config.PCEURL, "/") + "/api/v2/orgs/" + config.OrgID
	configMutex.RUnlock()

	raw := make(map[string][]map[string]interface{}, len(inventoryDescriptors))
	successes := 0
	failures := 0
	workloadRows, workloadErr := fetchCompleteCollection(base + "/workloads")
	if workloadErr != nil {
		failures++
	} else {
		successes++
	}

	for _, descriptor := range inventoryDescriptors {
		path := base
		if descriptor.Versioned {
			path += "/sec_policy/" + policyVersion
		}
		path += descriptor.Path
		var rows []map[string]interface{}
		var err error
		if descriptor.SingleItem {
			var item map[string]interface{}
			err = apiCall(path, http.MethodGet, nil, &item)
			if err == nil && len(item) > 0 {
				rows = []map[string]interface{}{item}
			}
		} else {
			rows, err = fetchCompleteCollection(path)
		}
		raw[descriptor.Key] = rows
		category := InventoryCategory{Key: descriptor.Key, Name: descriptor.Name, Items: []InventoryObject{}}
		if err != nil {
			category.Status = FetchStatus{Success: false, Error: err.Error()}
			failures++
		} else {
			category.Status = FetchStatus{Success: true}
			category.Items = inventoryObjects(descriptor, rows)
			category.Count = len(category.Items)
			successes++
		}
		state.Categories = append(state.Categories, category)
	}

	groups := buildLabelGroupIndex(raw["label_groups"])
	if workloadErr == nil {
		state.Workloads = inventoryWorkloads(workloadRows, raw["rule_sets"], groups)
	}
	switch {
	case successes == 0:
		state.Status = "error"
		state.Message = "Unable to retrieve inventory from the PCE"
	case failures > 0:
		state.Status = "partial"
		state.Message = fmt.Sprintf("Inventory loaded with %d unavailable object collection(s)", failures)
	default:
		state.Message = fmt.Sprintf("Loaded %d workloads and %d policy/admin object collections", len(state.Workloads), len(state.Categories))
	}
	if workloadErr != nil {
		state.Message += "; workloads: " + workloadErr.Error()
	}
	return state
}

func inventoryObjects(descriptor inventoryDescriptor, rows []map[string]interface{}) []InventoryObject {
	items := make([]InventoryObject, 0, len(rows))
	for index, row := range rows {
		name := firstString(row, "name", "value", "hostname", "display_name")
		if name == "" && descriptor.SingleItem {
			name = descriptor.Name
		}
		if name == "" {
			name = fmt.Sprintf("%s %d", descriptor.Name, index+1)
		}
		details := map[string]string{}
		for _, key := range []string{"key", "value", "enabled", "managed", "enforcement_mode"} {
			if value, ok := row[key]; ok {
				details[key] = fmt.Sprint(value)
			}
		}
		if len(details) == 0 {
			details = nil
		}
		items = append(items, InventoryObject{
			Href: mapString(row, "href"), Name: name, Description: firstString(row, "description", "desc"),
			Type: descriptor.Name, CreatedAt: firstString(row, "created_at", "created_on"),
			UpdatedAt: firstString(row, "updated_at", "updated_on"), Details: details,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name) })
	return items
}

func inventoryWorkloads(rows, ruleSets []map[string]interface{}, groups map[string]map[string]struct{}) []InventoryWorkload {
	workloads := make([]InventoryWorkload, 0, len(rows))
	for _, row := range rows {
		labels := workloadLabels(row)
		labelSet := make(map[string]struct{}, len(labels))
		for _, label := range labels {
			if label.Href != "" {
				labelSet[strings.ToLower(label.Href)] = struct{}{}
			}
		}
		managed := boolFromAny(row["managed"])
		if !managed {
			managed = hasManagedAgent(row)
		}
		lifecycleKind := "created"
		lifecycleAt := firstString(row, "created_at", "created_on")
		if managed {
			lifecycleKind = "paired"
			if paired := nestedFirstString(row, []string{"ven", "status", "managed_since"}, []string{"agent", "status", "managed_since"}, []string{"status", "managed_since"}); paired != "" {
				lifecycleAt = paired
			}
		}
		ruleNames := make([]string, 0)
		for _, ruleSet := range ruleSets {
			if rulesetScopeMatches(ruleSet, labelSet, groups) {
				name := firstString(ruleSet, "name", "href")
				if name != "" {
					ruleNames = append(ruleNames, name)
				}
			}
		}
		sort.Strings(ruleNames)
		workloads = append(workloads, InventoryWorkload{
			Href: mapString(row, "href"), Name: firstString(row, "name", "hostname"), Hostname: mapString(row, "hostname"),
			Labels: labels, IPAddresses: workloadAddresses(row), OS: firstString(row, "os_detail", "os_id"),
			Managed: managed, LifecycleAt: lifecycleAt, LifecycleKind: lifecycleKind,
			RulesetCount: len(ruleNames), RulesetNames: ruleNames, EnforcementMode: workloadEnforcementMode(row),
		})
	}
	sort.SliceStable(workloads, func(i, j int) bool {
		left := strings.ToLower(workloads[i].Name + workloads[i].Hostname)
		right := strings.ToLower(workloads[j].Name + workloads[j].Hostname)
		return left < right
	})
	return workloads
}

func workloadLabels(row map[string]interface{}) []InventoryLabel {
	values, _ := row["labels"].([]interface{})
	labels := make([]InventoryLabel, 0, len(values))
	for _, value := range values {
		label, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		if nested, ok := label["label"].(map[string]interface{}); ok {
			label = nested
		}
		labels = append(labels, InventoryLabel{Href: mapString(label, "href"), Key: mapString(label, "key"), Value: mapString(label, "value")})
	}
	sort.SliceStable(labels, func(i, j int) bool {
		return strings.ToLower(labels[i].Key+labels[i].Value) < strings.ToLower(labels[j].Key+labels[j].Value)
	})
	return labels
}

func workloadAddresses(row map[string]interface{}) []string {
	seen := map[string]struct{}{}
	for _, key := range []string{"public_ip", "ip_address"} {
		if value := strings.TrimSpace(mapString(row, key)); value != "" {
			seen[value] = struct{}{}
		}
	}
	if interfaces, ok := row["interfaces"].([]interface{}); ok {
		for _, value := range interfaces {
			if iface, ok := value.(map[string]interface{}); ok {
				if address := firstString(iface, "address", "ip_address"); address != "" {
					seen[address] = struct{}{}
				}
			}
		}
	}
	addresses := make([]string, 0, len(seen))
	for address := range seen {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	return addresses
}

func workloadEnforcementMode(row map[string]interface{}) string {
	if value := firstString(row, "enforcement_mode", "mode"); value != "" {
		return value
	}
	return nestedFirstString(row, []string{"ven", "config", "mode"}, []string{"agent", "config", "mode"})
}

func hasManagedAgent(row map[string]interface{}) bool {
	for _, key := range []string{"ven", "agent"} {
		if value, ok := row[key].(map[string]interface{}); ok && len(value) > 0 {
			return true
		}
	}
	return nestedFirstString(row, []string{"status", "managed_since"}) != ""
}

func buildLabelGroupIndex(rows []map[string]interface{}) map[string]map[string]struct{} {
	direct := make(map[string]map[string]struct{}, len(rows))
	children := make(map[string][]string, len(rows))
	for _, row := range rows {
		href := strings.ToLower(strings.TrimSpace(mapString(row, "href")))
		if href == "" {
			continue
		}
		labels := map[string]struct{}{}
		groups := map[string]struct{}{}
		collectObjectHrefs(row, labels, groups)
		direct[href] = labels
		for group := range groups {
			if group != href {
				children[href] = append(children[href], group)
			}
		}
	}
	result := make(map[string]map[string]struct{}, len(direct))
	var expand func(string, map[string]bool) map[string]struct{}
	expand = func(group string, visiting map[string]bool) map[string]struct{} {
		if cached, ok := result[group]; ok {
			return cached
		}
		if visiting[group] {
			return map[string]struct{}{}
		}
		visiting[group] = true
		labels := map[string]struct{}{}
		for label := range direct[group] {
			labels[label] = struct{}{}
		}
		for _, child := range children[group] {
			for label := range expand(child, visiting) {
				labels[label] = struct{}{}
			}
		}
		delete(visiting, group)
		result[group] = labels
		return labels
	}
	for group := range direct {
		expand(group, map[string]bool{})
	}
	return result
}

func rulesetScopeMatches(ruleSet map[string]interface{}, workloadLabels map[string]struct{}, groups map[string]map[string]struct{}) bool {
	scopes, ok := ruleSet["scopes"].([]interface{})
	if !ok || len(scopes) == 0 {
		return false
	}
	for _, rawScope := range scopes {
		scope, ok := rawScope.([]interface{})
		if !ok {
			continue
		}
		matchedSelectors := 0
		matched := true
		for _, rawSelector := range scope {
			selector, ok := rawSelector.(map[string]interface{})
			if !ok {
				continue
			}
			labels := map[string]struct{}{}
			groupRefs := map[string]struct{}{}
			collectObjectHrefs(selector, labels, groupRefs)
			for label := range labels {
				matchedSelectors++
				if _, exists := workloadLabels[label]; !exists {
					matched = false
				}
			}
			for group := range groupRefs {
				matchedSelectors++
				if !setsIntersect(workloadLabels, groups[group]) {
					matched = false
				}
			}
		}
		if matched && matchedSelectors > 0 {
			return true
		}
	}
	return false
}

func collectObjectHrefs(value interface{}, labels, groups map[string]struct{}) {
	switch typed := value.(type) {
	case map[string]interface{}:
		if href := strings.ToLower(strings.TrimSpace(mapString(typed, "href"))); href != "" {
			switch {
			case strings.Contains(href, "/label_groups/"):
				groups[href] = struct{}{}
			case strings.Contains(href, "/labels/"):
				labels[href] = struct{}{}
			}
		}
		for _, nested := range typed {
			collectObjectHrefs(nested, labels, groups)
		}
	case []interface{}:
		for _, nested := range typed {
			collectObjectHrefs(nested, labels, groups)
		}
	}
}

func setsIntersect(left, right map[string]struct{}) bool {
	for value := range left {
		if _, ok := right[value]; ok {
			return true
		}
	}
	return false
}

func boolFromAny(value interface{}) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}

func firstString(value map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if text := strings.TrimSpace(mapString(value, key)); text != "" {
			return text
		}
	}
	return ""
}

func nestedFirstString(value map[string]interface{}, paths ...[]string) string {
	for _, path := range paths {
		var current interface{} = value
		for _, key := range path {
			object, ok := current.(map[string]interface{})
			if !ok {
				current = nil
				break
			}
			current = object[key]
		}
		if text, ok := current.(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

// fetchCompleteCollection follows Illumio's documented collection limit: a
// normal GET is sufficient below 500 records; a full asynchronous GET is used
// when the response reaches that ceiling. No unsupported offset parameter is
// sent to the PCE.
func fetchCompleteCollection(endpoint string) ([]map[string]interface{}, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	query := u.Query()
	query.Set("max_results", fmt.Sprint(inventoryPageSize))
	u.RawQuery = query.Encode()
	body, _, _, err := inventoryAPIRequest(u.String(), nil)
	if err != nil {
		return nil, err
	}
	rows, err := decodeCollection(body)
	if err != nil {
		return nil, err
	}
	if len(rows) < inventoryPageSize {
		return rows, nil
	}

	query.Del("max_results")
	u.RawQuery = query.Encode()
	body, headers, status, err := inventoryAPIRequest(u.String(), map[string]string{"Prefer": "respond-async"})
	if err != nil {
		return nil, err
	}
	if status != http.StatusAccepted {
		return decodeCollection(body)
	}
	location := strings.TrimSpace(headers.Get("Location"))
	if location == "" {
		var job map[string]interface{}
		if json.Unmarshal(body, &job) == nil {
			location = mapString(job, "href")
		}
	}
	if location == "" {
		return nil, errors.New("asynchronous collection response did not include a job location")
	}
	return pollInventoryJob(resolveHrefToURL(location), headers.Get("Retry-After"))
}

func pollInventoryJob(jobURL, initialRetryAfter string) ([]map[string]interface{}, error) {
	wait := parseRetryAfter(initialRetryAfter)
	if wait <= 0 {
		wait = time.Second
	}
	for attempts := 0; attempts < 600; attempts++ {
		if err := waitForAPIContext(wait); err != nil {
			return nil, err
		}
		body, headers, _, err := inventoryAPIRequest(jobURL, nil)
		if err != nil {
			return nil, err
		}
		var job map[string]interface{}
		if err := json.Unmarshal(body, &job); err != nil {
			return nil, fmt.Errorf("decode asynchronous collection job: %w", err)
		}
		status := strings.ToLower(firstString(job, "status", "state"))
		switch status {
		case "done", "completed", "complete", "success", "succeeded":
			resultHref := asyncResultHref(job)
			if resultHref == "" {
				return nil, errors.New("completed asynchronous collection did not include a result location")
			}
			body, _, _, err := inventoryAPIRequest(resolveHrefToURL(resultHref), nil)
			if err != nil {
				return nil, err
			}
			return decodeCollection(body)
		case "failed", "error", "cancelled", "canceled":
			message := firstString(job, "description", "message", "error")
			if message == "" {
				message = "asynchronous collection failed"
			}
			return nil, errors.New(message)
		}
		wait = parseRetryAfter(headers.Get("Retry-After"))
		if wait <= 0 {
			wait = time.Second
		}
	}
	return nil, errors.New("asynchronous collection did not complete within 10 minutes")
}

func asyncResultHref(job map[string]interface{}) string {
	for _, key := range []string{"result_href", "data_href", "datafile_href"} {
		if value := strings.TrimSpace(mapString(job, key)); value != "" {
			return value
		}
	}
	for _, key := range []string{"result", "datafile", "data_file"} {
		if value, ok := job[key].(map[string]interface{}); ok {
			if href := firstString(value, "href", "result_href", "data_href"); href != "" {
				return href
			}
		}
	}
	return ""
}

func decodeCollection(body []byte) ([]map[string]interface{}, error) {
	var rows []map[string]interface{}
	if err := json.Unmarshal(body, &rows); err == nil {
		return rows, nil
	}
	var object map[string]interface{}
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, fmt.Errorf("decode collection response: %w", err)
	}
	for _, key := range []string{"items", "results", "workloads", "labels", "rule_sets", "data"} {
		values, ok := object[key].([]interface{})
		if !ok {
			continue
		}
		rows = make([]map[string]interface{}, 0, len(values))
		for _, value := range values {
			if row, ok := value.(map[string]interface{}); ok {
				rows = append(rows, row)
			}
		}
		return rows, nil
	}
	return nil, errors.New("unexpected collection payload format")
}

func inventoryAPIRequest(endpoint string, requestHeaders map[string]string) ([]byte, http.Header, int, error) {
	configMutex.RLock()
	apiKey := config.APIKey
	apiSecret := config.APISecret
	configMutex.RUnlock()
	client := httpClient
	if client == nil {
		client = http.DefaultClient
	}
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		apiRateLimiter.waitTurn()
		request, err := http.NewRequestWithContext(currentAPIRequestContext(), http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, nil, 0, fmt.Errorf("build request: %w", err)
		}
		request.SetBasicAuth(apiKey, apiSecret)
		request.Header.Set("Accept", "application/json")
		for key, value := range requestHeaders {
			request.Header.Set(key, value)
		}
		response, err := client.Do(request)
		if err != nil {
			lastErr = err
			break
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			return nil, response.Header, response.StatusCode, fmt.Errorf("read response body: %w", readErr)
		}
		if response.StatusCode == http.StatusTooManyRequests {
			wait := parseRetryAfter(response.Header.Get("Retry-After"))
			if wait <= 0 {
				wait = time.Duration(attempt*2) * time.Second
			}
			apiRateLimiter.noteRateLimit(wait)
			lastErr = fmt.Errorf("HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
			continue
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, response.Header, response.StatusCode, fmt.Errorf("HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
		}
		return body, response.Header, response.StatusCode, nil
	}
	if lastErr == nil {
		lastErr = errors.New("request failed after retries")
	}
	return nil, nil, 0, lastErr
}

func waitForAPIContext(duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-currentAPIRequestContext().Done():
		return currentAPIRequestContext().Err()
	case <-timer.C:
		return nil
	}
}
