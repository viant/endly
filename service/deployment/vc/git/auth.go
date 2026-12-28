package git

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/viant/endly"
	"github.com/viant/scy/cred"
	"github.com/viant/scy/cred/secret"
	"gopkg.in/src-d/go-git.v4/plumbing/transport"
	"gopkg.in/src-d/go-git.v4/plumbing/transport/client"
	githttp "gopkg.in/src-d/go-git.v4/plumbing/transport/http"
	"gopkg.in/src-d/go-git.v4/plumbing/transport/ssh"
)

func validateHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("git authentication requires an HTTPS repository URL without credentials, query or fragment")
	}

	return nil
}

func httpsAuth(ctx *endly.Context, credentials string) (transport.AuthMethod, error) {
	if credentials == "" {
		return nil, nil
	}
	if ctx == nil || ctx.Secrets == nil {
		return nil, fmt.Errorf("git token secret lookup unavailable")
	}
	value, err := ctx.Secrets.Lookup(ctx.Background(), secret.Resource(credentials))
	if err != nil || value == nil {
		return nil, fmt.Errorf("git token secret lookup failed")
	}
	// Scy decodes both key and basic targets into Generic for secret lookup.
	// Never use the serialized credential document as the Git password.
	var token string
	switch target := value.Target.(type) {
	case *cred.Generic:
		if target.Secret != "" && target.Password != "" {
			return nil, fmt.Errorf("ambiguous git credentials")
		}
		if target.Username != "" && target.Password != "" {
			return &githttp.BasicAuth{Username: target.Username, Password: target.Password}, nil
		}
		token = target.Secret
	case *cred.SecretKey:
		token = target.Secret
	case string:
		token = target
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return nil, fmt.Errorf("empty or invalid git token secret")
	}
	return &githttp.BasicAuth{Username: "x-access-token", Password: token}, nil
}

func getAuth(ctx *endly.Context, raw, credentials string) (transport.AuthMethod, error) {
	if credentials == "" {
		return nil, nil
	}
	ep, err := transport.NewEndpoint(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid git endpoint")
	}
	if ep.Protocol == "ssh" {
		cfg, err := ctx.Secrets.GetCredentials(ctx.Background(), credentials)
		if err != nil || cfg.PrivateKeyPath == "" {
			return nil, fmt.Errorf("git SSH requires private key credentials")
		}
		return ssh.NewPublicKeysFromFile("git", cfg.PrivateKeyPath, cfg.Password)
	}
	if err := validateHTTPS(raw); err != nil {
		return nil, err
	}
	auth, err := httpsAuth(ctx, credentials)
	if err != nil {
		return nil, err
	}
	return &scopedAuth{AuthMethod: auth, origin: ep.String()}, nil
}

// go-git v4 selects transports globally. Intercept only Endly's scoped
// credentials, delegating every other request to the original transport.
type scopedAuth struct {
	transport.AuthMethod
	origin string
}

var secureHTTP = githttp.NewClient(&http.Client{
	Timeout:       3 * time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
})

type scopedTransport struct{ transport.Transport }

func init() {
	client.InstallProtocol("https", scopedTransport{client.Protocols["https"]})
}

func (t scopedTransport) NewUploadPackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.UploadPackSession, error) {
	if scoped, ok := auth.(*scopedAuth); ok {
		if ep.String() != scoped.origin {
			return nil, fmt.Errorf("git checkout origin mismatch")
		}
		return secureHTTP.NewUploadPackSession(ep, scoped.AuthMethod)
	}
	return t.Transport.NewUploadPackSession(ep, auth)
}

func (t scopedTransport) NewReceivePackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.ReceivePackSession, error) {
	if scoped, ok := auth.(*scopedAuth); ok {
		if ep.String() != scoped.origin {
			return nil, fmt.Errorf("git push origin mismatch")
		}
		return secureHTTP.NewReceivePackSession(ep, scoped.AuthMethod)
	}
	return t.Transport.NewReceivePackSession(ep, auth)
}
