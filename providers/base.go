package providers

import (
	"io"
)

type ProviderResult struct {
	TempPath string
	Reader   io.ReadCloser
}

type Provider interface {
	Process(url string, proxyUrl string, onProgress func()) (ProviderResult, error)
}
