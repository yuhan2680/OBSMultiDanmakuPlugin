//go:build windows && obscheck

package obscheck

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// The serial OBS test runs the actual adapters. Redirect every external
// HTTP(S) request to one local server and reject unexpected requests there.
// No environment proxy, system CA change, external DNS or real credentials.
type platformPeers struct {
	pb.UnimplementedV3DataLiveChatMessageServiceServer
	t           *testing.T
	browser     chan string
	mu          sync.Mutex
	grants      map[string]url.Values
	subs        map[string]bool
	subscribed  chan struct{}
	streams     atomic.Int32
	sockets     atomic.Int32
	projectEnds atomic.Int32
}

type localTransport struct {
	local http.Transport
	peer  *http.Transport
	addr  string
}

func (p *localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == "127.0.0.1" && r.URL.Scheme == "http" {
		return p.local.RoundTrip(r)
	}
	if r.URL.Scheme != "https" {
		return nil, errors.New("unexpected nonlocal HTTP request in fixture")
	}
	req := r.Clone(r.Context())
	req.Host, req.URL.Host = r.URL.Host, p.addr
	return p.peer.RoundTrip(req)
}

func newPlatformPeers(t *testing.T) *platformPeers {
	t.Helper()
	p := &platformPeers{t: t, browser: make(chan string, 2), grants: map[string]url.Values{}, subs: map[string]bool{}, subscribed: make(chan struct{})}
	service := httptest.NewTLSServer(p)
	t.Cleanup(service.Close)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	chat := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{Certificates: service.TLS.Certificates, MinVersion: tls.VersionTLS12})))
	pb.RegisterV3DataLiveChatMessageServiceServer(chat, p)
	go chat.Serve(l)
	t.Cleanup(chat.Stop)
	roots := x509.NewCertPool()
	roots.AddCert(service.Certificate())
	t.Cleanup(youtube.RouteStreamFixture(uint16(l.Addr().(*net.TCPAddr).Port), roots))
	transport := &localTransport{peer: service.Client().Transport.(*http.Transport).Clone(), addr: service.Listener.Addr().String()}
	transport.peer.Proxy = nil
	original := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() {
		http.DefaultTransport = original
		transport.local.CloseIdleConnections()
		transport.peer.CloseIdleConnections()
	})
	return p
}

func (p *platformPeers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Host {
	case "oauth2.googleapis.com":
		if r.URL.Path == "/revoke" && r.Method == "POST" && r.PostFormValue("token") == "mock-refresh-youtube" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/token" && p.exchange(w, r, "youtube") {
			return
		}
	case "id.twitch.tv":
		if r.URL.Path == "/oauth2/revoke" && r.Method == "POST" && r.PostFormValue("token") == "mock-twitch" && r.PostFormValue("client_id") == "fixture-twitch" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/oauth2/token" && p.exchange(w, r, "twitch") {
			return
		}
		if r.URL.Path == "/oauth2/validate" && p.twitchAPI(w, r) {
			return
		}
	case "api.twitch.tv":
		if p.twitchAPI(w, r) {
			return
		}
	case "ingest.twitch.tv":
		if r.URL.Path == "/ingests" && r.Header.Get("Authorization") == "" {
			io.WriteString(w, `{"ingests":[{"availability":1,"url_template_secure":"rtmps://fixture.live-video.net/app/{stream_key}"}]}`)
			return
		}
	case "eventsub.wss.twitch.tv":
		if r.URL.Path == "/ws" {
			p.twitchChat(w, r)
			return
		}
	case "youtube.googleapis.com", "www.googleapis.com":
		if r.Header.Get("Authorization") == "Bearer mock-youtube" && r.Method == "GET" && p.youTube(w, r) {
			return
		}
	case "live-open.biliapi.com":
		if p.biliAPI(w, r) {
			return
		}
	case "fixture.biliapi.com":
		if r.URL.Path == "/sub" {
			p.biliChat(w, r)
			return
		}
	}
	p.t.Errorf("unexpected fixture request or missing authorization on %s %s", r.Method, r.URL.Path)
	http.Error(w, "invalid test request", http.StatusBadRequest)
}

func (p *platformPeers) exchange(w http.ResponseWriter, r *http.Request, id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	q := p.grants[id]
	if r.Method != "POST" || q == nil || r.ParseForm() != nil {
		return false
	}
	v := r.PostForm
	sum := sha256.Sum256([]byte(v.Get("code_verifier")))
	if v.Get("code") != "code-"+id || v.Get("client_id") != q.Get("client_id") || v.Get("redirect_uri") != q.Get("redirect_uri") ||
		v.Get("grant_type") != "authorization_code" || base64.RawURLEncoding.EncodeToString(sum[:]) != q.Get("code_challenge") ||
		(id == "twitch" && v.Get("client_secret") != "") {
		return false
	}
	delete(p.grants, id)
	fmt.Fprintf(w, `{"access_token":"mock-%s","refresh_token":"mock-refresh-%s","expires_in":7200,"token_type":"Bearer"}`, id, id)
	return true
}

func (p *platformPeers) youTube(w http.ResponseWriter, r *http.Request) bool {
	q := r.URL.Query()
	switch r.URL.Path {
	case "/youtube/v3/channels":
		io.WriteString(w, `{"items":[{"id":"mine"}]}`)
	case "/youtube/v3/liveBroadcasts":
		if q.Get("id") != "aaaaaaaaaaa" {
			return false
		}
		io.WriteString(w, `{"items":[{"id":"aaaaaaaaaaa","snippet":{"channelId":"mine"},"contentDetails":{"boundStreamId":"bucket"}}]}`)
	case "/youtube/v3/liveStreams":
		if q.Get("id") != "bucket" {
			return false
		}
		io.WriteString(w, `{"items":[{"id":"bucket","snippet":{"channelId":"mine"},"cdn":{"ingestionType":"rtmp","ingestionInfo":{"rtmpsIngestionAddress":"rtmps://fixture.rtmps.youtube.com/live2","streamName":"local-fixture-youtube"}}}]}`)
	case "/youtube/v3/videos":
		if q.Get("id") != "aaaaaaaaaaa" {
			return false
		}
		io.WriteString(w, `{"items":[{"id":"aaaaaaaaaaa","snippet":{"channelId":"mine","liveBroadcastContent":"live"},"liveStreamingDetails":{"activeLiveChatId":"fixture-room"}}]}`)
	default:
		return false
	}
	return true
}

func (p *platformPeers) StreamList(r *pb.LiveChatMessageListRequest, out pb.V3DataLiveChatMessageService_StreamListServer) error {
	token := metadata.ValueFromIncomingContext(out.Context(), "authorization")
	if r.GetLiveChatId() != "fixture-room" || len(token) != 1 || token[0] != "Bearer mock-youtube" {
		p.t.Error("gRPC chat did not use the expected room and authorization")
		return status.Error(codes.Unauthenticated, "invalid fixture route")
	}
	n := p.streams.Add(1)
	if n > 1 && r.GetPageToken() != fmt.Sprint(n-1) {
		p.t.Error("gRPC continuation lost")
	}
	m := &pb.LiveChatMessage{Id: proto.String(fmt.Sprintf("yt-%d", n)), Snippet: &pb.LiveChatMessageSnippet{
		Type:       pb.LiveChatMessageSnippet_TypeWrapper_TEXT_MESSAGE_EVENT.Enum(),
		LiveChatId: proto.String("fixture-room"), DisplayMessage: proto.String("fixture-comment"),
	}}
	if err := out.Send(&pb.LiveChatMessageListResponse{Items: []*pb.LiveChatMessage{m}, NextPageToken: proto.String(fmt.Sprint(n))}); err != nil {
		return err
	}
	select {
	case <-out.Context().Done():
		return out.Context().Err()
	case <-time.After(12 * time.Second):
		return nil
	}
}
