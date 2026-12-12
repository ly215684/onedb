package api

import (
	"context"

	"github.com/egoist/mygo"
)

// AppService 提供应用元信息。
type AppService struct{}

// Version 返回应用版本号。
func (s *AppService) Version(ctx context.Context) (string, error) {
	return mygo.App.Version(), nil
}