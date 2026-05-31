package controller

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Config struct {
	SystemName string
	DataDir    string
	APIBaseURL string
	User       string
	Password   string
}

type Controller struct {
	mu sync.RWMutex

	systemName string
	dataDir    string
	apiBaseURL string
	users      map[string]string

	sessions       map[string]time.Time
	workloads      map[string]*Workload
	images         map[string]*ImageRecord
	workers        map[string]*WorkerInfo
	workerByName   map[string]string
	workerAPIToken string
}

var (
	ErrUnauthorized    = errors.New("unauthorized")
	ErrNotFound        = errors.New("not found")
	ErrInvalidArgument = errors.New("invalid argument")
)

func New(cfg Config) (*Controller, error) {
	if cfg.SystemName == "" {
		cfg.SystemName = "DPIP"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data/images"
	}
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "http://localhost:8080"
	}
	if cfg.User == "" {
		cfg.User = "user"
	}
	if cfg.Password == "" {
		cfg.Password = "password"
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, err
	}
	workerToken, err := randomID("wrkapi")
	if err != nil {
		return nil, err
	}
	return &Controller{
		systemName: cfg.SystemName,
		dataDir:    cfg.DataDir,
		apiBaseURL: strings.TrimRight(cfg.APIBaseURL, "/"),
		users: map[string]string{
			cfg.User: cfg.Password,
		},
		sessions:       make(map[string]time.Time),
		workloads:      make(map[string]*Workload),
		images:         make(map[string]*ImageRecord),
		workers:        make(map[string]*WorkerInfo),
		workerByName:   make(map[string]string),
		workerAPIToken: workerToken,
	}, nil
}

func (c *Controller) AddUser(newUsername, newPassword string) error {
	newUsername = strings.TrimSpace(newUsername)
	if newUsername == "" || newPassword == "" {
		return fmt.Errorf("%w: username and password are required", ErrInvalidArgument)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.users[newUsername]; exists {
		return fmt.Errorf("%w: Username already taken, please use a new one", ErrInvalidArgument)
	}
	c.users[newUsername] = newPassword
	return nil
}

func (c *Controller) Login(user, password string) (string, error) {
	c.mu.RLock()
	expectedPassword, exists := c.users[user]
	c.mu.RUnlock()

	if !exists || expectedPassword != password {
		return "", ErrUnauthorized
	}

	token, err := randomID("tok")
	if err != nil {
		return "", err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions[token] = time.Now()
	return token, nil
	/*if user != c.user || password != c.password {
		return "", ErrUnauthorized
	}
	token, err := randomID("tok")
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions[token] = time.Now()
	return token, nil*/
}

func (c *Controller) Logout(token string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.sessions[token]; !ok {
		return false
	}
	delete(c.sessions, token)
	return true
}

func (c *Controller) ValidateToken(token string) bool {
	if token == "" {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.sessions[token]
	if ok {
		return true
	}
	return token == c.workerAPIToken
}

func (c *Controller) APIBaseURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.apiBaseURL
}

func (c *Controller) WorkerAPIToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.workerAPIToken
}

func (c *Controller) SystemStatus() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	workloads := make([]Workload, 0, len(c.workloads))
	for _, wl := range c.workloads {
		workloads = append(workloads, cloneWorkload(wl))
	}
	sort.Slice(workloads, func(i, j int) bool { return workloads[i].Name < workloads[j].Name })

	workers := make([]PublicWorkerInfo, 0, len(c.workers))
	for _, worker := range c.workers {
		workers = append(workers, worker.Public())
	}
	sort.Slice(workers, func(i, j int) bool { return workers[i].Name < workers[j].Name })

	return map[string]any{
		"system_name":      c.systemName,
		"server_time":      time.Now().UTC().Format(time.RFC3339),
		"active_workloads": workloads,
		"workers":          workers,
	}
}

func (c *Controller) CreateWorkload(filter, name string) (Workload, error) {
	filter = strings.ToLower(strings.TrimSpace(filter))
	name = strings.TrimSpace(name)
	if filter != "grayscale" && filter != "blur" {
		return Workload{}, fmt.Errorf("%w: filter must be grayscale or blur", ErrInvalidArgument)
	}
	if name == "" {
		return Workload{}, fmt.Errorf("%w: workload_name is required", ErrInvalidArgument)
	}
	id, err := randomID("wrk")
	if err != nil {
		return Workload{}, err
	}
	dir := filepath.Join(c.dataDir, safeName(name)+"_"+id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Workload{}, err
	}
	wl := &Workload{
		ID:             id,
		Filter:         filter,
		Name:           name,
		Status:         WorkloadScheduling,
		FilteredImages: []string{},
		OriginalImages: []string{},
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.workloads[id] = wl
	return cloneWorkload(wl), nil
}

func (c *Controller) GetWorkload(id string) (Workload, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	wl, ok := c.workloads[id]
	if !ok {
		return Workload{}, ErrNotFound
	}
	return cloneWorkload(wl), nil
}

func (c *Controller) SaveImage(workloadID string, imageType ImageType, filename string, contentType string, r io.Reader) (ImageRecord, error) {
	if imageType != ImageOriginal && imageType != ImageFiltered {
		return ImageRecord{}, fmt.Errorf("%w: type must be original or filtered", ErrInvalidArgument)
	}

	c.mu.RLock()
	wl, ok := c.workloads[workloadID]
	if !ok {
		c.mu.RUnlock()
		return ImageRecord{}, ErrNotFound
	}
	dir := filepath.Join(c.dataDir, safeName(wl.Name)+"_"+wl.ID)
	c.mu.RUnlock()

	id, err := randomID("img")
	if err != nil {
		return ImageRecord{}, err
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		exts, _ := mime.ExtensionsByType(contentType)
		if len(exts) > 0 {
			ext = exts[0]
		} else {
			ext = ".png"
		}
	}
	path := filepath.Join(dir, id+ext)
	dst, err := os.Create(path)
	if err != nil {
		return ImageRecord{}, err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, r); err != nil {
		return ImageRecord{}, err
	}

	rec := &ImageRecord{
		ID:          id,
		WorkloadID:  workloadID,
		Type:        imageType,
		Path:        path,
		ContentType: contentType,
		CreatedAt:   time.Now().UTC(),
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.images[id] = rec
	wl = c.workloads[workloadID]
	if imageType == ImageOriginal {
		wl.OriginalImages = append(wl.OriginalImages, id)
	} else {
		wl.FilteredImages = append(wl.FilteredImages, id)
	}
	return cloneImage(rec), nil
}

func (c *Controller) GetImage(id string) (ImageRecord, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	rec, ok := c.images[id]
	if !ok {
		return ImageRecord{}, ErrNotFound
	}
	return cloneImage(rec), nil
}

func (c *Controller) StartJob(workloadID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wl, ok := c.workloads[workloadID]; ok {
		wl.Status = WorkloadRunning
		wl.RunningJobs++
		wl.Error = ""
	}
}

func (c *Controller) CompleteJob(workloadID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wl, ok := c.workloads[workloadID]; ok {
		if wl.RunningJobs > 0 {
			wl.RunningJobs--
		}
		if wl.RunningJobs == 0 {
			wl.Status = WorkloadCompleted
		}
	}
}

func (c *Controller) FailJob(workloadID string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wl, ok := c.workloads[workloadID]; ok {
		if wl.RunningJobs > 0 {
			wl.RunningJobs--
		}
		wl.Status = WorkloadFailed
		wl.Error = err.Error()
	}
}

func (c *Controller) RegisterWorker(name, address string, tags []string, hasGPU bool) (WorkerInfo, error) {
	name = strings.TrimSpace(name)
	address = strings.TrimSpace(address)
	if name == "" || address == "" {
		return WorkerInfo{}, fmt.Errorf("%w: worker_name and address are required", ErrInvalidArgument)
	}
	token, err := randomID("wtoken")
	if err != nil {
		return WorkerInfo{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if existingID, ok := c.workerByName[name]; ok {
		worker := c.workers[existingID]
		worker.Address = address
		worker.Tags = normalizedTags(tags)
		worker.HasGPU = hasGPU
		worker.LastSeen = time.Now().UTC()
		worker.Status = "connected"
		if worker.Token == "" {
			worker.Token = token
		}
		return cloneWorker(worker), nil
	}
	id, err := randomID("node")
	if err != nil {
		return WorkerInfo{}, err
	}
	worker := &WorkerInfo{
		ID:       id,
		Name:     name,
		Address:  address,
		Tags:     normalizedTags(tags),
		HasGPU:   hasGPU,
		LastSeen: time.Now().UTC(),
		Status:   "connected",
		Token:    token,
	}
	c.workers[id] = worker
	c.workerByName[name] = id
	return cloneWorker(worker), nil
}

func (c *Controller) UpdateWorkerMetrics(id, token string, cpuPercent, memoryMB float64, runningJobs int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	worker, ok := c.workers[id]
	if !ok {
		return ErrNotFound
	}
	if worker.Token != token {
		return ErrUnauthorized
	}
	worker.CPUPercent = cpuPercent
	worker.MemoryMB = memoryMB
	worker.RunningJobs = runningJobs
	worker.LastSeen = time.Now().UTC()
	worker.Status = "connected"
	return nil
}

func (c *Controller) Workers() []WorkerInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	workers := make([]WorkerInfo, 0, len(c.workers))
	for _, worker := range c.workers {
		workers = append(workers, cloneWorker(worker))
	}
	return workers
}

func cloneWorkload(w *Workload) Workload {
	return Workload{
		ID:             w.ID,
		Filter:         w.Filter,
		Name:           w.Name,
		Status:         w.Status,
		RunningJobs:    w.RunningJobs,
		FilteredImages: cloneStringSlice(w.FilteredImages),
		OriginalImages: cloneStringSlice(w.OriginalImages),
		Error:          w.Error,
	}
}

func cloneImage(i *ImageRecord) ImageRecord {
	return ImageRecord{
		ID:          i.ID,
		WorkloadID:  i.WorkloadID,
		Type:        i.Type,
		Path:        i.Path,
		ContentType: i.ContentType,
		CreatedAt:   i.CreatedAt,
	}
}

func cloneWorker(w *WorkerInfo) WorkerInfo {
	return WorkerInfo{
		ID:          w.ID,
		Name:        w.Name,
		Address:     w.Address,
		Tags:        cloneStringSlice(w.Tags),
		HasGPU:      w.HasGPU,
		CPUPercent:  w.CPUPercent,
		MemoryMB:    w.MemoryMB,
		RunningJobs: w.RunningJobs,
		LastSeen:    w.LastSeen,
		Status:      w.Status,
		Token:       w.Token,
	}
}

func cloneStringSlice(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	return append([]string(nil), values...)
}

func randomID(prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(b[:]), nil
}

func safeName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "workload"
	}
	return out
}

func normalizedTags(tags []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}
