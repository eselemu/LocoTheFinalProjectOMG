package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"dpip/scheduler"

	"google.golang.org/grpc"
)

type registrationResponse struct {
	Message     string `json:"message"`
	WorkerID    string `json:"worker_id"`
	WorkerToken string `json:"worker_token"`
	APIEndpoint string `json:"api_endpoint"`
	APIToken    string `json:"api_token"`
}

type workerNode struct {
	scheduler.UnimplementedWorkerJobServer

	mu          sync.RWMutex
	name        string
	controller  string
	workerID    string
	workerToken string
	runningJobs int
	httpClient  *http.Client
}

func main() {
	controllerAddr := flag.String("controller", "localhost:8080", "controller host:port")
	workerName := flag.String("worker-name", "worker-1", "worker name")
	tagsRaw := flag.String("tags", "image,grayscale,blur", "comma-separated worker tags")
	grpcAddr := flag.String("grpc-address", "127.0.0.1:0", "worker gRPC listen address")
	hasGPU := flag.Bool("gpu", false, "advertise GPU availability")
	flag.Parse()

	controllerBase := normalizeControllerURL(*controllerAddr)
	tags := splitTags(*tagsRaw)

	listener, err := net.Listen("tcp", *grpcAddr)
	if err != nil {
		log.Fatalf("gRPC listen failed: %v", err)
	}
	publishedAddress := publicAddress(listener.Addr().String())

	node := &workerNode{
		name:       *workerName,
		controller: controllerBase,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}

	grpcServer := grpc.NewServer()
	scheduler.RegisterWorkerJobServer(grpcServer, node)
	go func() {
		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("gRPC server stopped: %v", err)
		}
	}()

	reg, err := node.register(publishedAddress, tags, *hasGPU)
	if err != nil {
		log.Fatalf("worker registration failed: %v", err)
	}
	log.Printf("worker %s registered as %s: %s", *workerName, reg.WorkerID, reg.Message)

	go node.heartbeatLoop()
	select {}
}

func (n *workerNode) ProcessImage(ctx context.Context, req *scheduler.ImageJobRequest) (*scheduler.ImageJobResponse, error) {
	n.incJobs(1)
	defer n.incJobs(-1)

	original, err := n.downloadImage(ctx, req.APIBaseURL, req.APIToken, req.ImageID)
	if err != nil {
		return &scheduler.ImageJobResponse{Status: "failed", Error: err.Error()}, nil
	}
	filtered, err := applyFilter(original, req.Filter)
	if err != nil {
		return &scheduler.ImageJobResponse{Status: "failed", Error: err.Error()}, nil
	}
	imageID, err := n.uploadFilteredImage(ctx, req.APIBaseURL, req.APIToken, req.WorkloadID, filtered)
	if err != nil {
		return &scheduler.ImageJobResponse{Status: "failed", Error: err.Error()}, nil
	}
	return &scheduler.ImageJobResponse{Status: "completed", FilteredImageID: imageID}, nil
}

func (n *workerNode) register(address string, tags []string, hasGPU bool) (registrationResponse, error) {
	reqBody := map[string]any{
		"worker_name":   n.name,
		"address":       address,
		"tags":          tags,
		"gpu_available": hasGPU,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return registrationResponse{}, err
	}
	resp, err := n.httpClient.Post(n.controller+"/internal/workers/register", "application/json", bytes.NewReader(payload))
	if err != nil {
		return registrationResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return registrationResponse{}, fmt.Errorf("controller returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var reg registrationResponse
	if err := json.NewDecoder(resp.Body).Decode(&reg); err != nil {
		return registrationResponse{}, err
	}
	if reg.WorkerID == "" || reg.WorkerToken == "" {
		return registrationResponse{}, errors.New("controller registration response did not include worker credentials")
	}
	n.mu.Lock()
	n.workerID = reg.WorkerID
	n.workerToken = reg.WorkerToken
	n.mu.Unlock()
	return reg, nil
}

func (n *workerNode) heartbeatLoop() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if err := n.sendHeartbeat(); err != nil {
			log.Printf("heartbeat failed: %v", err)
		}
		<-ticker.C
	}
}

func (n *workerNode) sendHeartbeat() error {
	n.mu.RLock()
	workerID := n.workerID
	token := n.workerToken
	runningJobs := n.runningJobs
	n.mu.RUnlock()
	if workerID == "" || token == "" {
		return nil
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	cpuEstimate := float64(runningJobs*25) + float64(runtime.NumGoroutine())*0.2
	if cpuEstimate > 100 {
		cpuEstimate = 100
	}
	payload, err := json.Marshal(map[string]any{
		"cpu_percent":  cpuEstimate,
		"memory_mb":    float64(mem.Alloc) / 1024.0 / 1024.0,
		"running_jobs": runningJobs,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, n.controller+"/internal/workers/"+workerID+"/heartbeat", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", token)
	resp, err := n.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("controller returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (n *workerNode) downloadImage(ctx context.Context, apiBaseURL, token, imageID string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiBaseURL, "/")+"/images/"+url.PathEscape(imageID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := n.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("download returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}

func (n *workerNode) uploadFilteredImage(ctx context.Context, apiBaseURL, token, workloadID string, img image.Image) (string, error) {
	var pngBody bytes.Buffer
	if err := png.Encode(&pngBody, img); err != nil {
		return "", err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("workload_id", workloadID); err != nil {
		return "", err
	}
	if err := writer.WriteField("type", "filtered"); err != nil {
		return "", err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="data"; filename="filtered.png"`)
	header.Set("Content-Type", "image/png")
	part, err := writer.CreatePart(header)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, &pngBody); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(apiBaseURL, "/")+"/images", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := n.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("upload returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var uploadResp struct {
		ImageID string `json:"image_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&uploadResp); err != nil {
		return "", err
	}
	if uploadResp.ImageID == "" {
		return "", errors.New("upload response did not include image_id")
	}
	return uploadResp.ImageID, nil
}

func (n *workerNode) incJobs(delta int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.runningJobs += delta
	if n.runningJobs < 0 {
		n.runningJobs = 0
	}
}

func applyFilter(src image.Image, filter string) (image.Image, error) {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "grayscale":
		return grayscale(src), nil
	case "blur":
		return blur(src, 2), nil
	default:
		return nil, fmt.Errorf("unsupported filter %q", filter)
	}
}

func grayscale(src image.Image) image.Image {
	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			gray := color.GrayModel.Convert(src.At(x, y))
			_, _, _, a := src.At(x, y).RGBA()
			g := gray.(color.Gray).Y
			dst.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: uint8(a >> 8)})
		}
	}
	return dst
}

func blur(src image.Image, radius int) image.Image {
	bounds := src.Bounds()
	base := image.NewNRGBA(bounds)
	draw.Draw(base, bounds, src, bounds.Min, draw.Src)
	dst := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			var r, g, b, a, count uint32
			for yy := max(bounds.Min.Y, y-radius); yy <= min(bounds.Max.Y-1, y+radius); yy++ {
				for xx := max(bounds.Min.X, x-radius); xx <= min(bounds.Max.X-1, x+radius); xx++ {
					c := base.NRGBAAt(xx, yy)
					r += uint32(c.R)
					g += uint32(c.G)
					b += uint32(c.B)
					a += uint32(c.A)
					count++
				}
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r / count),
				G: uint8(g / count),
				B: uint8(b / count),
				A: uint8(a / count),
			})
		}
	}
	return dst
}

func normalizeControllerURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "http://localhost:8080"
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return strings.TrimRight(raw, "/")
	}
	return "http://" + strings.TrimRight(raw, "/")
}

func publicAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "::" || host == "[::]" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return net.JoinHostPort(host, port)
}

func splitTags(raw string) []string {
	parts := strings.Split(raw, ",")
	tags := make([]string, 0, len(parts))
	for _, part := range parts {
		tag := strings.ToLower(strings.TrimSpace(part))
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
