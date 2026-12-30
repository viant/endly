package http

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/viant/endly"
	"github.com/viant/endly/model/location"
)

const (
	//ServiceID represents hTTPEndpoint service id.
	ServiceID = "http/endpoint"
)

// service represents http endpoint service, that has ability to replay HTTP trips
type service struct {
	*endly.AbstractService
	servers map[int]*Server
}

func (s *service) count(req *CountRequest) (*CountResponse, error) {
	if req.Method == "" || !strings.HasPrefix(req.URL, "/") {
		return nil, fmt.Errorf("count requires a method and request URI")
	}
	s.Mutex().Lock()
	defer s.Mutex().Unlock()
	server := s.servers[req.Port]
	if server == nil {
		return nil, fmt.Errorf("endpoint at %d not found", req.Port)
	}
	if !slices.Contains(server.indexKeys, MethodKey) || !slices.Contains(server.indexKeys, URLKey) {
		return nil, fmt.Errorf("count requires both Method and URL in indexKeys")
	}
	var result *CountResponse
	for _, group := range server.trips {
		if group.Request.Method == req.Method && stripProtoAndHost(group.Request.URL) == req.URL {
			if result == nil {
				result = &CountResponse{}
			}
			result.Count += group.attempts.Load()
		}
	}
	if result == nil {
		return nil, fmt.Errorf("no recording for this method and request URI")
	}
	return result, nil
}

func (s *service) shutdown(context *endly.Context, req *ShutdownRequest) (interface{}, error) {
	s.Mutex().Lock()
	defer s.Mutex().Unlock()
	server, ok := s.servers[req.Port]
	if !ok {
		return nil, fmt.Errorf("ednpoint at %v, not found", req.Port)
	}
	err := server.Shutdown(context.Background())
	if err == nil {
		server.files.close()
		delete(s.servers, req.Port)
		state := s.State()
		state.Put(ServiceID+":"+strconv.Itoa(req.Port), nil)
	}
	return &struct{}{}, err
}

func (s *service) listen(context *endly.Context, request *ListenRequest) (*ListenResponse, error) {
	state := context.State()
	if request.BaseDirectory != "" {
		request.BaseDirectory = location.NewResource(state.ExpandAsText(request.BaseDirectory)).Path()
	}
	if request.Files != nil {
		request.Files.Directory = state.ExpandAsText(request.Files.Directory)
	}
	key := ServiceID + ":" + strconv.Itoa(request.Port)
	s.Mutex().Lock()
	defer s.Mutex().Unlock()
	var response *ListenResponse
	var serviceState = s.State()
	value := serviceState.Get(key)
	if value != nil {
		if response = value.(*ListenResponse); response != nil {
			server := s.servers[request.Port]
			if server == nil || !server.files.matches(request.Host, request.Files) {
				return nil, fmt.Errorf("shut down the existing listener before changing its file route")
			}
			if request.Replace {
				if server.bindHost != request.Host {
					return nil, fmt.Errorf("replacement requires the existing listener bind host")
				}
				trips := request.AsHTTPServerTrips()
				if err := trips.Init(request.RequestTemplate, request.ResponseTemplate); err != nil {
					return nil, err
				}
				server.Replace(trips, request.RequestTemplate, request.ResponseTemplate)
				response = &ListenResponse{Trips: trips.Trips}
				serviceState.Put(key, response)
			}
			return response, nil
		}
	}
	trips := request.AsHTTPServerTrips()

	server, err := startServer(request.Host, request.Port, trips, request.RequestTemplate, request.ResponseTemplate, request.Files)
	if err != nil {
		return nil, err
	}

	s.servers[request.Port] = server
	response = &ListenResponse{
		Trips: trips.Trips,
	}
	serviceState.Put(key, response)
	context.Deffer(func() {
		s.Mutex().Lock()
		defer s.Mutex().Unlock()
		if s.servers[request.Port] == server {
			_ = server.Close()
			server.files.close()
			delete(s.servers, request.Port)
			state := s.State()
			state.Put(key, nil)
		}
	})
	return response, nil
}

func (s *service) registerRoutes() {
	s.Register(&endly.Route{
		Action: "listen",
		RequestInfo: &endly.ActionInfo{
			Description: "start HTTP endpoint",
		},
		RequestProvider: func() interface{} {
			return &ListenRequest{}
		},
		ResponseProvider: func() interface{} {
			return &ListenResponse{}
		},
		Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
			if req, ok := request.(*ListenRequest); ok {
				return s.listen(context, req)
			}
			return nil, fmt.Errorf("unsupported request type: %T", request)
		},
	},
		&endly.Route{
			Action: "count",
			RequestInfo: &endly.ActionInfo{
				Description: "read matched request attempts without advancing replay",
			},
			RequestProvider:  func() interface{} { return &CountRequest{} },
			ResponseProvider: func() interface{} { return &CountResponse{} },
			Handler: func(_ *endly.Context, request interface{}) (interface{}, error) {
				req, ok := request.(*CountRequest)
				if !ok {
					return nil, fmt.Errorf("unsupported request type: %T", request)
				}
				return s.count(req)
			},
		},
		&endly.Route{
			Action: "append",
			RequestInfo: &endly.ActionInfo{
				Description: "append http trips",
			},
			RequestProvider: func() interface{} {
				return &AppendRequest{}
			},
			ResponseProvider: func() interface{} {
				return &AppendResponse{}
			},
			Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
				if req, ok := request.(*AppendRequest); ok {
					return s.append(context, req)
				}
				return nil, fmt.Errorf("unsupported request type: %T", request)
			},
		},
		&endly.Route{
			Action: "shutdown",
			RequestInfo: &endly.ActionInfo{
				Description: "stop HTTP endpoint",
			},
			RequestProvider: func() interface{} {
				return &ShutdownRequest{}
			},
			ResponseProvider: func() interface{} {
				return &struct{}{}
			},
			Handler: func(context *endly.Context, request interface{}) (interface{}, error) {
				if req, ok := request.(*ShutdownRequest); ok {
					return s.shutdown(context, req)
				}
				return nil, fmt.Errorf("unsupported request type: %T", request)
			},
		})
}

// New creates
//
// a new HTTP endpoint service, to replay previously recorded HTTP trips.
func New() endly.Service {
	var result = &service{
		servers:         make(map[int]*Server),
		AbstractService: endly.NewAbstractService(ServiceID),
	}
	result.AbstractService.Service = result
	result.registerRoutes()
	return result
}
