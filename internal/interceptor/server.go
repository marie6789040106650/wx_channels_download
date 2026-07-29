package interceptor

import (
	"errors"
	"fmt"
	"strconv"

	"wx_channel/internal/buildtags"
	"wx_channel/internal/manager"
	"wx_channel/pkg/certificate"
)

type InterceptorServer struct {
	*manager.HTTPServer
	Interceptor *Interceptor
}

func NewInterceptorServer(settings *InterceptorConfig, cert *certificate.CertFileAndKeyFile) *InterceptorServer {
	interceptor := NewInterceptor(settings, cert)
	addr := settings.ProxyServerHostname + ":" + strconv.Itoa(settings.ProxyServerPort)
	srv := manager.NewHTTPServer("代理服务", "interceptor", addr)
	if buildtags.UsingSunnyNet {
		srv.Disable()
	}
	srv.SetHandler(interceptor)

	return &InterceptorServer{
		HTTPServer:  srv,
		Interceptor: interceptor,
	}
}

func (s *InterceptorServer) Start() error {
	if err := s.Interceptor.Start(); err != nil {
		return fmt.Errorf("failed to start interceptor: %v", err)
	}
	if err := s.HTTPServer.Start(); err != nil {
		return errors.Join(fmt.Errorf("failed to start proxy listener: %v", err), s.Interceptor.Stop())
	}
	if err := s.Interceptor.EnableSystemProxy(); err != nil {
		return errors.Join(
			fmt.Errorf("failed to enable system proxy: %v", err),
			s.HTTPServer.Stop(),
			s.Interceptor.Stop(),
		)
	}
	return nil
}

func (s *InterceptorServer) Stop() error {
	// 先关闭代理设置，防止新流量进入
	if err := s.Interceptor.Stop(); err != nil {
		return fmt.Errorf("failed to stop interceptor: %v", err)
	}
	return s.HTTPServer.Stop()
}
