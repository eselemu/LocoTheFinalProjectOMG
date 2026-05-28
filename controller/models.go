package controller

import "time"

type WorkloadStatus string

const (
	WorkloadScheduling WorkloadStatus = "scheduling"
	WorkloadRunning    WorkloadStatus = "running"
	WorkloadCompleted  WorkloadStatus = "completed"
	WorkloadFailed     WorkloadStatus = "failed"
)

type ImageType string

const (
	ImageOriginal ImageType = "original"
	ImageFiltered ImageType = "filtered"
)

type Workload struct {
	ID             string         `json:"workload_id"`
	Filter         string         `json:"filter"`
	Name           string         `json:"workload_name"`
	Status         WorkloadStatus `json:"status"`
	RunningJobs    int            `json:"running_jobs"`
	FilteredImages []string       `json:"filtered_images"`
	OriginalImages []string       `json:"original_images,omitempty"`
	Error          string         `json:"error,omitempty"`
}

type ImageRecord struct {
	ID          string    `json:"image_id"`
	WorkloadID  string    `json:"workload_id"`
	Type        ImageType `json:"type"`
	Path        string    `json:"-"`
	ContentType string    `json:"content_type,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type WorkerInfo struct {
	ID          string    `json:"worker_id"`
	Name        string    `json:"worker_name"`
	Address     string    `json:"address"`
	Tags        []string  `json:"tags"`
	HasGPU      bool      `json:"gpu_available"`
	CPUPercent  float64   `json:"cpu_percent"`
	MemoryMB    float64   `json:"memory_mb"`
	RunningJobs int       `json:"running_jobs"`
	LastSeen    time.Time `json:"last_seen"`
	Status      string    `json:"status"`
	Token       string    `json:"-"`
}

type PublicWorkerInfo struct {
	ID          string    `json:"worker_id"`
	Name        string    `json:"worker_name"`
	Address     string    `json:"address"`
	Tags        []string  `json:"tags"`
	HasGPU      bool      `json:"gpu_available"`
	CPUPercent  float64   `json:"cpu_percent"`
	MemoryMB    float64   `json:"memory_mb"`
	RunningJobs int       `json:"running_jobs"`
	LastSeen    time.Time `json:"last_seen"`
	Status      string    `json:"status"`
}

func (w WorkerInfo) Public() PublicWorkerInfo {
	return PublicWorkerInfo{
		ID:          w.ID,
		Name:        w.Name,
		Address:     w.Address,
		Tags:        append([]string(nil), w.Tags...),
		HasGPU:      w.HasGPU,
		CPUPercent:  w.CPUPercent,
		MemoryMB:    w.MemoryMB,
		RunningJobs: w.RunningJobs,
		LastSeen:    w.LastSeen,
		Status:      w.Status,
	}
}
