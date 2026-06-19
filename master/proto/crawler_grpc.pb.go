package crawler

import (
	context "context"
	codes "google.golang.org/grpc/codes"
	grpc "google.golang.org/grpc"
	status "google.golang.org/grpc/status"
)

const (
	CrawlerService_Heartbeat_FullMethodName   = "/crawler.CrawlerService/Heartbeat"
	CrawlerService_FetchTask_FullMethodName   = "/crawler.CrawlerService/FetchTask"
	CrawlerService_SubmitResult_FullMethodName    = "/crawler.CrawlerService/SubmitResult"
	CrawlerService_UpdateTaskPhase_FullMethodName  = "/crawler.CrawlerService/UpdateTaskPhase"
)

type CrawlerServiceClient interface {
	Heartbeat(ctx context.Context, opts ...grpc.CallOption) (CrawlerService_HeartbeatClient, error)
	FetchTask(ctx context.Context, in *FetchTaskRequest, opts ...grpc.CallOption) (*FetchTaskResponse, error)
	SubmitResult(ctx context.Context, in *SubmitResultRequest, opts ...grpc.CallOption) (*SubmitResultResponse, error)
	UpdateTaskPhase(ctx context.Context, in *UpdateTaskPhaseRequest, opts ...grpc.CallOption) (*UpdateTaskPhaseResponse, error)
}

type crawlerServiceClient struct {
	cc grpc.ClientConnInterface
}

func NewCrawlerServiceClient(cc grpc.ClientConnInterface) CrawlerServiceClient {
	return &crawlerServiceClient{cc}
}

func (c *crawlerServiceClient) Heartbeat(ctx context.Context, opts ...grpc.CallOption) (CrawlerService_HeartbeatClient, error) {
	stream, err := c.cc.NewStream(ctx, &CrawlerService_ServiceDesc.Streams[0], CrawlerService_Heartbeat_FullMethodName, opts...)
	if err != nil {
		return nil, err
	}
	x := &crawlerServiceHeartbeatClient{stream}
	return x, nil
}

type CrawlerService_HeartbeatClient interface {
	Send(*HeartbeatRequest) error
	Recv() (*HeartbeatResponse, error)
	grpc.ClientStream
}

type crawlerServiceHeartbeatClient struct {
	grpc.ClientStream
}

func (x *crawlerServiceHeartbeatClient) Send(m *HeartbeatRequest) error {
	return x.ClientStream.SendMsg(m)
}

func (x *crawlerServiceHeartbeatClient) Recv() (*HeartbeatResponse, error) {
	m := new(HeartbeatResponse)
	if err := x.ClientStream.RecvMsg(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (c *crawlerServiceClient) FetchTask(ctx context.Context, in *FetchTaskRequest, opts ...grpc.CallOption) (*FetchTaskResponse, error) {
	out := new(FetchTaskResponse)
	err := c.cc.Invoke(ctx, CrawlerService_FetchTask_FullMethodName, in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *crawlerServiceClient) SubmitResult(ctx context.Context, in *SubmitResultRequest, opts ...grpc.CallOption) (*SubmitResultResponse, error) {
	out := new(SubmitResultResponse)
	err := c.cc.Invoke(ctx, CrawlerService_SubmitResult_FullMethodName, in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *crawlerServiceClient) UpdateTaskPhase(ctx context.Context, in *UpdateTaskPhaseRequest, opts ...grpc.CallOption) (*UpdateTaskPhaseResponse, error) {
	out := new(UpdateTaskPhaseResponse)
	err := c.cc.Invoke(ctx, CrawlerService_UpdateTaskPhase_FullMethodName, in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type CrawlerServiceServer interface {
	Heartbeat(CrawlerService_HeartbeatServer) error
	FetchTask(context.Context, *FetchTaskRequest) (*FetchTaskResponse, error)
	SubmitResult(context.Context, *SubmitResultRequest) (*SubmitResultResponse, error)
	UpdateTaskPhase(context.Context, *UpdateTaskPhaseRequest) (*UpdateTaskPhaseResponse, error)
}

type UnimplementedCrawlerServiceServer struct{}

func (UnimplementedCrawlerServiceServer) Heartbeat(CrawlerService_HeartbeatServer) error {
	return nil
}

func (UnimplementedCrawlerServiceServer) FetchTask(context.Context, *FetchTaskRequest) (*FetchTaskResponse, error) {
	return nil, nil
}

func (UnimplementedCrawlerServiceServer) SubmitResult(context.Context, *SubmitResultRequest) (*SubmitResultResponse, error) {
	return nil, nil
}

func (UnimplementedCrawlerServiceServer) UpdateTaskPhase(context.Context, *UpdateTaskPhaseRequest) (*UpdateTaskPhaseResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method UpdateTaskPhase not implemented")
}

type CrawlerService_HeartbeatServer interface {
	Send(*HeartbeatResponse) error
	Recv() (*HeartbeatRequest, error)
	grpc.ServerStream
}

type crawlerServiceHeartbeatServer struct {
	grpc.ServerStream
}

func (x *crawlerServiceHeartbeatServer) Send(m *HeartbeatResponse) error {
	return x.ServerStream.SendMsg(m)
}

func (x *crawlerServiceHeartbeatServer) Recv() (*HeartbeatRequest, error) {
	m := new(HeartbeatRequest)
	if err := x.ServerStream.RecvMsg(m); err != nil {
		return nil, err
	}
	return m, nil
}

var CrawlerService_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "crawler.CrawlerService",
	HandlerType: (*CrawlerServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "FetchTask",
			Handler:    _CrawlerService_FetchTask_Handler,
		},
		{
			MethodName: "SubmitResult",
			Handler:    _CrawlerService_SubmitResult_Handler,
		},
		{
			MethodName: "UpdateTaskPhase",
			Handler:    _CrawlerService_UpdateTaskPhase_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "Heartbeat",
			Handler:       _CrawlerService_Heartbeat_Handler,
			ServerStreams: true,
			ClientStreams: true,
		},
	},
	Metadata: "proto/crawler.proto",
}

func _CrawlerService_Heartbeat_Handler(srv interface{}, stream grpc.ServerStream) error {
	return srv.(CrawlerServiceServer).Heartbeat(&crawlerServiceHeartbeatServer{stream})
}

func _CrawlerService_FetchTask_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(FetchTaskRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(CrawlerServiceServer).FetchTask(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: CrawlerService_FetchTask_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(CrawlerServiceServer).FetchTask(ctx, req.(*FetchTaskRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _CrawlerService_SubmitResult_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(SubmitResultRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(CrawlerServiceServer).SubmitResult(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: CrawlerService_SubmitResult_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(CrawlerServiceServer).SubmitResult(ctx, req.(*SubmitResultRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _CrawlerService_UpdateTaskPhase_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(UpdateTaskPhaseRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(CrawlerServiceServer).UpdateTaskPhase(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: CrawlerService_UpdateTaskPhase_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(CrawlerServiceServer).UpdateTaskPhase(ctx, req.(*UpdateTaskPhaseRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func RegisterCrawlerServiceServer(s grpc.ServiceRegistrar, srv CrawlerServiceServer) {
	s.RegisterService(&CrawlerService_ServiceDesc, srv)
}
