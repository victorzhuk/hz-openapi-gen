//go:build generate

package main

//go:generate go run github.com/victorzhuk/hz-openapi-gen -spec=testdata/minimal.yaml -out=. -module=example.com/service -handler-mode=delegate -delegate-import=example.com/service/internal/public -delegate-package=public -delegate-func=Serve
