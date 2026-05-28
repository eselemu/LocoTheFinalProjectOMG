package scheduler

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"dpip/controller"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ControllerStore interface {
	APIBaseURL() string
	WorkerAPIToken() string
	GetWorkload(id string) (controller.Workload, error)
	Workers() []controller.WorkerInfo
	StartJob(workloadID string)
	CompleteJob(workloadID string)
	FailJob(workloadID string, err error)
}

type Scheduler struct {
	store      ControllerStore
	jobTimeout time.Duration
}

func New(store ControllerStore, jobTimeout time.Duration) *Scheduler {
	if jobTimeout <= 0 {
		jobTimeout = 30 * time.Second
	}
	return &Scheduler{store: store, jobTimeout: jobTimeout}
}

func (s *Scheduler) Submit(workloadID, imageID string) error {
	wl, err := s.store.GetWorkload(workloadID)
	if err != nil {
		return err
	}
	worker, err := s.chooseWorker(wl.Filter)
	if err != nil {
		s.store.FailJob(workloadID, err)
		return err
	}
	s.store.StartJob(workloadID)
	go s.runJob(worker, wl, imageID)
	return nil
}

func (s *Scheduler) runJob(worker controller.WorkerInfo, wl controller.Workload, imageID string) {
	ctx, cancel := context.WithTimeout(context.Background(), s.jobTimeout)
	defer cancel()

	conn, err := grpc.NewClient(worker.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(JSONCodec{})),
	)
	if err != nil {
		s.store.FailJob(wl.ID, fmt.Errorf("connect worker %s: %w", worker.Name, err))
		return
	}
	defer conn.Close()

	client := NewWorkerJobClient(conn)
	resp, err := client.ProcessImage(ctx, &ImageJobRequest{
		WorkloadID: wl.ID,
		ImageID:    imageID,
		Filter:     wl.Filter,
		APIBaseURL: s.store.APIBaseURL(),
		APIToken:   s.store.WorkerAPIToken(),
	})
	if err != nil {
		s.store.FailJob(wl.ID, fmt.Errorf("worker %s failed: %w", worker.Name, err))
		return
	}
	if resp.Status != "completed" || resp.FilteredImageID == "" {
		msg := resp.Error
		if msg == "" {
			msg = "worker returned an incomplete response"
		}
		s.store.FailJob(wl.ID, errors.New(msg))
		return
	}
	s.store.CompleteJob(wl.ID)
}

func (s *Scheduler) chooseWorker(filter string) (controller.WorkerInfo, error) {
	workers := s.store.Workers()
	now := time.Now().UTC()
	var chosen controller.WorkerInfo
	bestScore := math.MaxFloat64
	for _, worker := range workers {
		if worker.Status != "connected" {
			continue
		}
		if !worker.LastSeen.IsZero() && now.Sub(worker.LastSeen) > 45*time.Second {
			continue
		}
		score := (worker.CPUPercent / 100.0) + (worker.MemoryMB / 4096.0) + float64(worker.RunningJobs*2)
		if worker.HasGPU {
			score -= 0.35
		}
		if hasTag(worker.Tags, filter) || hasTag(worker.Tags, "image") {
			score -= 0.2
		}
		if score < bestScore {
			bestScore = score
			chosen = worker
		}
	}
	if chosen.ID == "" {
		return controller.WorkerInfo{}, errors.New("no connected workers available")
	}
	return chosen, nil
}

func hasTag(tags []string, wanted string) bool {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	for _, tag := range tags {
		if strings.ToLower(strings.TrimSpace(tag)) == wanted {
			return true
		}
	}
	return false
}
