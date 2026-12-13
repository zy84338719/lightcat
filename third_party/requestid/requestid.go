// Copyright 2022 CloudWeGo Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//

// Package requestid 是 hertz-contrib/requestid v1.1.0 的本地补丁副本
// （module path 不变，经 go.mod replace 接管）。
//
// 补丁内容（唯一行为改动）：v1.1.0 在每个请求里写包级变量
//
//	headerXRequestID = string(cfg.headerKey)
//
// 两个并发请求即 DATA RACE（-race 报警；值虽然恒等，但属无同步写）。
// 上游自 2023-01 发版后停更，补丁把这行挪到 New() 构造期写一次，
// 请求路径改为读构造期捕获的局部 key —— 行为逐字不变，竞争面消失。
// 上游若出修复版可撤掉 replace。
package requestid

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"
)

var headerXRequestID string

// Option for request id generator
type Option func(*config)

type (
	Generator func(ctx context.Context, c *app.RequestContext) string
	Handler   func(ctx context.Context, c *app.RequestContext, requestID string)
)

// New initializes the RequestID middleware.
func New(opts ...Option) app.HandlerFunc {
	cfg := &config{
		generator: func(ctx context.Context, c *app.RequestContext) string {
			return uuid.New().String()
		},
		headerKey: "X-Request-ID",
	}

	for _, opt := range opts {
		opt(cfg)
	}

	// 补丁：构造期一次性写包级变量（Get() 靠它定位响应头），
	// 请求路径只读局部 key —— 原实现在每个请求里写 headerXRequestID，
	// 并发请求即 DATA RACE。
	key := string(cfg.headerKey)
	headerXRequestID = key

	return func(ctx context.Context, c *app.RequestContext) {
		// Get id from request
		rid := c.Request.Header.Get(key)
		if rid == "" {
			rid = cfg.generator(ctx, c)
		}
		if cfg.handler != nil {
			cfg.handler(ctx, c, rid)
		}
		// Set the id to ensure that the request id is in the response
		c.Header(key, rid)
		ctx = context.WithValue(ctx, key, rid)
		c.Next(ctx)
	}
}

type HeaderStrKey string

// WithGenerator set generator function
func WithGenerator(g Generator) Option {
	return func(cfg *config) {
		cfg.generator = g
	}
}

// WithCustomHeaderStrKey set custom header key for request id
func WithCustomHeaderStrKey(s HeaderStrKey) Option {
	return func(cfg *config) {
		cfg.headerKey = s
	}
}

// WithHandler set handler function for request id with context
func WithHandler(handler Handler) Option {
	return func(cfg *config) {
		cfg.handler = handler
	}
}

// Config defines the config for RequestID middleware
type config struct {
	// Generator defines a function to generate an ID.
	// Optional. Default: func(ctx context.Context, c *app.RequestContext) string {
	//   return uuid.New().String()
	// }
	generator Generator
	headerKey HeaderStrKey
	handler   Handler
}

// Get returns the request identifier
func Get(c *app.RequestContext) string {
	return c.Response.Header.Get(headerXRequestID)
}
