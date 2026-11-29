package north

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

// HTTPLink 把消息 POST 到北向回调地址。
//
// 没有长连接的概念，"在线/离线"由发送结果推断。
type HTTPLink struct {
	url string
	cli *resty.Client

	mu    sync.RWMutex
	state State
}

// NewHTTPLink 创建 HTTP 传输。
func NewHTTPLink(url string) *HTTPLink {
	return &HTTPLink{
		url: url,
		cli: resty.New().SetTimeout(5 * time.Second),
		// 重试由 Gateway 统一做，这里不叠加
		state: StateConnecting,
	}
}

func (l *HTTPLink) Name() string { return "http" }

func (l *HTTPLink) State() State {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.state
}

func (l *HTTPLink) setState(s State) {
	l.mu.Lock()
	l.state = s
	l.mu.Unlock()
}

func (l *HTTPLink) Start(ctx context.Context) error {
	if l.url == "" {
		l.setState(StateClosed)
		return nil
	}
	l.setState(StateOnline)
	return nil
}

func (l *HTTPLink) Send(ctx context.Context, topic string, payload []byte) error {
	if l.url == "" {
		return errNoCallback
	}

	resp, err := l.cli.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetBody(payload).
		Post(l.url)
	if err != nil {
		l.setState(StateBackoff)
		return err
	}
	if resp.StatusCode() >= http.StatusBadRequest {
		l.setState(StateBackoff)
		return errBadStatus(resp.StatusCode())
	}

	l.setState(StateOnline)
	return nil
}

func (l *HTTPLink) Close(ctx context.Context) error {
	l.setState(StateClosed)
	return nil
}
