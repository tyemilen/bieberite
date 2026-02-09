package providers

import (
	"context"
	"io"
)

type ProviderResult struct {
	ContentType string
	Filename    string
	TempPath    string
	Reader      io.ReadCloser
}

type Provider interface {
	Process(url string, proxyUrl string) (ProviderResult, context.CancelFunc, error)
}
