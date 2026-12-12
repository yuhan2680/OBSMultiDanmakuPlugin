package youtube

import (
	"context"
	"errors"
	"net/http"

	"golang.org/x/oauth2"
	"google.golang.org/grpc/metadata"
)

// Source.Refresh compares the rejected token while holding the account
// mutex. Concurrent metadata and chat requests can reuse one refresh.
type refreshSource interface {
	oauth2.TokenSource
	Refresh(rejected string) (*oauth2.Token, error)
}

type streamAuth struct {
	source    oauth2.TokenSource
	publicKey string
}

func bearer(s oauth2.TokenSource) streamAuth { return streamAuth{source: s} }

func (a streamAuth) attach(ctx context.Context) (context.Context, string, error) {
	if a.publicKey != "" {
		return metadata.AppendToOutgoingContext(ctx, "x-goog-api-key", a.publicKey), "", nil
	}
	t, err := a.source.Token()
	if err != nil {
		return nil, "", err
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+t.AccessToken), t.AccessToken, nil
}

// A read may fail before the advertised expiry. Retry only a bodyless
// GET after a 401. In particular, never replay an outgoing chat message.
type youtubeTransport struct {
	base   http.RoundTripper
	source refreshSource
}

func (t youtubeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || (r.URL.Host != "youtube.googleapis.com" && r.URL.Host != "www.googleapis.com") || r.URL.User != nil {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errors.New("YouTube 接口地址无效")
	}
	if r.Method != http.MethodGet || r.Body != nil && r.Body != http.NoBody {
		return (&oauth2.Transport{Source: t.source, Base: t.base}).RoundTrip(r)
	}
	token, err := t.source.Token()
	if err != nil {
		return nil, err
	}
	send := func(tok *oauth2.Token) (*http.Response, error) {
		req := r.Clone(r.Context())
		tok.SetAuthHeader(req)
		return t.base.RoundTrip(req)
	}
	resp, err := send(token)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	resp.Body.Close()
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	token, err = t.source.Refresh(token.AccessToken)
	if err != nil {
		return nil, err
	}
	return send(token)
}
