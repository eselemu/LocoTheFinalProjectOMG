package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"

	"dpip/controller"
)

type Scheduler interface {
	Submit(workloadID, imageID string) error
}

type Server struct {
	controller *controller.Controller
	scheduler  Scheduler
}

func NewServer(ctrl *controller.Controller, sched Scheduler) *Server {
	return &Server{controller: ctrl, scheduler: sched}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/addUser", s.handleAddUser)
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/logout", s.requireAuth(s.handleLogout))
	mux.HandleFunc("/status", s.requireAuth(s.handleStatus))
	mux.HandleFunc("/workloads", s.requireAuth(s.handleWorkloads))
	mux.HandleFunc("/workloads/", s.requireAuth(s.handleWorkloadByID))
	mux.HandleFunc("/images", s.requireAuth(s.handleImages))
	mux.HandleFunc("/images/", s.requireAuth(s.handleImageByID))
	mux.HandleFunc("/internal/workers/register", s.handleWorkerRegister)
	mux.HandleFunc("/internal/workers/", s.handleWorkerInternal)
	return mux
}

func (s *Server) handleAddUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid Json reuqest")
		return
	}
	if err := s.controller.AddUser(req.Username, req.Password); err != nil {
		writeControllerError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"message": "User created succesfully",
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, password, ok := r.BasicAuth()
	if !ok {
		writeError(w, http.StatusUnauthorized, "basic authentication is required")
		return
	}
	token, err := s.controller.Login(user, password)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := bearerToken(r)
	if !s.controller.Logout(token) {
		writeError(w, http.StatusUnauthorized, "token is not active")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"logout_message": "logged out"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.controller.SystemStatus())
}

func (s *Server) handleWorkloads(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/workloads" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Filter       string `json:"filter"`
		WorkloadName string `json:"workload_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	wl, err := s.controller.CreateWorkload(req.Filter, req.WorkloadName)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wl)
}

func (s *Server) handleWorkloadByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/workloads/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	wl, err := s.controller.GetWorkload(id)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wl)
}

func (s *Server) handleImages(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/images" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart form data is required")
		return
	}
	file, header, err := r.FormFile("data")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image file field 'data' is required")
		return
	}
	defer file.Close()

	workloadID := r.FormValue("workload_id")
	imageType := controller.ImageType(r.FormValue("type"))
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	rec, err := s.controller.SaveImage(workloadID, imageType, header.Filename, contentType, file)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	if imageType == controller.ImageOriginal {
		if err := s.scheduler.Submit(workloadID, rec.ID); err != nil {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"workload_id": rec.WorkloadID,
		"image_id":    rec.ID,
		"type":        rec.Type,
	})
}

func (s *Server) handleImageByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/images/")
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	rec, err := s.controller.GetImage(id)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	contentType := rec.ContentType
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s%s"`, rec.ID, path.Ext(rec.Path)))
	http.ServeFile(w, r, rec.Path)
}

func (s *Server) handleWorkerRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		WorkerName string   `json:"worker_name"`
		Address    string   `json:"address"`
		Tags       []string `json:"tags"`
		HasGPU     bool     `json:"gpu_available"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	worker, err := s.controller.RegisterWorker(req.WorkerName, req.Address, req.Tags, req.HasGPU)
	if err != nil {
		writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":         "connected",
		"worker_id":       worker.ID,
		"worker_token":    worker.Token,
		"api_endpoint":    s.controller.APIBaseURL(),
		"api_token":       s.controller.WorkerAPIToken(),
		"controller_time": worker.LastSeen,
	})
}

func (s *Server) handleWorkerInternal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/heartbeat") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/internal/workers/")
	workerID := strings.TrimSuffix(trimmed, "/heartbeat")
	workerID = strings.Trim(workerID, "/")
	if workerID == "" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		CPUPercent  float64 `json:"cpu_percent"`
		MemoryMB    float64 `json:"memory_mb"`
		RunningJobs int     `json:"running_jobs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := s.controller.UpdateWorkerMetrics(workerID, r.Header.Get("X-Worker-Token"), req.CPUPercent, req.MemoryMB, req.RunningJobs); err != nil {
		writeControllerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "heartbeat accepted"})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.controller.ValidateToken(bearerToken(r)) {
			writeError(w, http.StatusUnauthorized, "missing or invalid bearer token")
			return
		}
		next(w, r)
	}
}

func bearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
}

func writeControllerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, controller.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, controller.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, controller.ErrInvalidArgument):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
