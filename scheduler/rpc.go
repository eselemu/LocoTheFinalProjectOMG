package scheduler

import (
	"context"
	"encoding/json"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/status"
)

const workerJobServiceName = "dpip.worker.WorkerJob"

type ImageJobRequest struct {
	WorkloadID string `json:"workload_id"`
	ImageID    string `json:"image_id"`
	Filter     string `json:"filter"`
	APIBaseURL string `json:"api_base_url"`
	APIToken   string `json:"api_token"`
}

type ImageJobResponse struct {
	Status          string `json:"status"`
	FilteredImageID string `json:"filtered_image_id,omitempty"`
	Error           string `json:"error,omitempty"`
}

type WorkerJobClient interface {
	ProcessImage(ctx context.Context, in *ImageJobRequest, opts ...grpc.CallOption) (*ImageJobResponse, error)
}

type workerJobClient struct {
	cc grpc.ClientConnInterface
}

func NewWorkerJobClient(cc grpc.ClientConnInterface) WorkerJobClient {
	return &workerJobClient{cc: cc}
}

func (c *workerJobClient) ProcessImage(ctx context.Context, in *ImageJobRequest, opts ...grpc.CallOption) (*ImageJobResponse, error) {
	out := new(ImageJobResponse)
	err := c.cc.Invoke(ctx, "/"+workerJobServiceName+"/ProcessImage", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type WorkerJobServer interface {
	ProcessImage(context.Context, *ImageJobRequest) (*ImageJobResponse, error)
}

type UnimplementedWorkerJobServer struct{}

func (UnimplementedWorkerJobServer) ProcessImage(context.Context, *ImageJobRequest) (*ImageJobResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method ProcessImage not implemented")
}

func RegisterWorkerJobServer(s grpc.ServiceRegistrar, srv WorkerJobServer) {
	s.RegisterService(&WorkerJob_ServiceDesc, srv)
}

var WorkerJob_ServiceDesc = grpc.ServiceDesc{
	ServiceName: workerJobServiceName,
	HandlerType: (*WorkerJobServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "ProcessImage",
			Handler:    _WorkerJob_ProcessImage_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "worker_job.json",
}

func _WorkerJob_ProcessImage_Handler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(ImageJobRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(WorkerJobServer).ProcessImage(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/" + workerJobServiceName + "/ProcessImage",
	}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(WorkerJobServer).ProcessImage(ctx, req.(*ImageJobRequest))
	}
	return interceptor(ctx, in, info, handler)
}

type JSONCodec struct{}

func (JSONCodec) Marshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

func (JSONCodec) Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

func (JSONCodec) Name() string {
	return "json"
}

func init() {
	encoding.RegisterCodec(JSONCodec{})
}
