package bililive

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
)

// A client holds only a short-lived capability. It is used serially by one
// desktop worker. No server-provided URL can change the OAuth destination.
type Client struct {
	endpoint, key string
	http          *http.Client
	recoverStart  bool
}

type Result struct {
	Stage, Account    string
	Area              int
	GrantURL, PushURL string `json:"-"`
}

func NewClient(origin string, rt http.RoundTripper) (*Client, error) {
	base, err := partner.Origin(origin)
	if err != nil {
		return nil, err
	}
	return &Client{endpoint: base, http: partner.HTTP(rt, 15*time.Second)}, nil
}

func (c *Client) Begin(ctx context.Context, key string, launch func(string) error) (Result, error) {
	if launch == nil || !partner.ValidKey(key) || c.key != "" {
		return Result{}, partner.ErrRejected
	}
	var b reply
	if err := partner.Post(ctx, c.http, c.endpoint+"/bili/begin", key, struct{}{}, &b); err != nil {
		return Result{}, err
	}
	if !partner.ValidKey(b.Session) || !partner.ValidKey(b.State) || b.ClientID == "" || len(b.ClientID) > 256 || b.Area <= 0 || b.Stage != Authorizing {
		return Result{}, partner.ErrRejected
	}
	c.key = b.Session
	q := url.Values{"client_id": {b.ClientID}, "state": {b.State}, "gourl": {c.endpoint + callbackPath}}
	if ctx.Err() != nil || launch(browserURL+"?"+q.Encode()) != nil {
		return Result{}, errors.New("无法打开哔哩哔哩授权页，请检查默认浏览器")
	}
	return Result{Stage: Authorizing, Area: b.Area}, nil
}

func (c *Client) call(ctx context.Context, op string) (Result, error) {
	var b reply
	if err := partner.Post(ctx, c.http, c.endpoint+"/bili/"+op, c.key, struct{}{}, &b); err != nil {
		return Result{}, err
	}
	switch b.Stage {
	case Scanning:
		if !validGrantURL(b.GrantURL) {
			return Result{}, partner.ErrRejected
		}
	case Live, Ready, Authorizing, Failed, Starting, Stopping, Unknown:
	case Ended:
		if op != "end" && op != "forget" {
			return Result{}, partner.ErrRejected
		}
	default:
		return Result{}, partner.ErrRejected
	}
	if (b.Stage == Scanning || b.Stage == Ready || b.Stage == Live) && strings.TrimSpace(b.Account) == "" {
		return Result{}, partner.ErrRejected
	}
	if b.Stage != Ended && (b.Area < 1 || len(b.Account) > 256 || strings.ContainsAny(b.Account, "\r\n")) {
		return Result{}, partner.ErrRejected
	}
	if b.Stage == Live && b.PushURL != "" {
		c.recoverStart = false
	}
	return Result{Stage: b.Stage, Area: b.Area, Account: b.Account, GrantURL: b.GrantURL, PushURL: b.PushURL}, nil
}

func (c *Client) Status(ctx context.Context) (Result, error) {
	if c.recoverStart {
		return c.call(ctx, "recover")
	}
	return c.call(ctx, "status")
}
func (c *Client) Start(ctx context.Context) (Result, error) {
	c.recoverStart = true
	return c.call(ctx, "start")
}
func (c *Client) Forget(ctx context.Context) { _, _ = c.call(ctx, "forget"); c.key = "" }
func (c *Client) End(ctx context.Context) error {
	if c.key == "" {
		return nil
	}
	result, err := c.call(ctx, "end")
	if err != nil {
		return err
	}
	if result.Stage != Ended {
		return partner.ErrUnavailable
	}
	c.key = ""
	return nil
}
