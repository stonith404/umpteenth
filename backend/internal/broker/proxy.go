package broker

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/stonith404/umpteenth/backend/internal/egress"
	"github.com/stonith404/umpteenth/backend/internal/events"
	"github.com/stonith404/umpteenth/backend/internal/runner"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// proxyDialTimeout bounds connecting to an allowed host
const proxyDialTimeout = 15 * time.Second

// maxForwardedHeader caps the response headers of plain HTTP requests, since small ones take many times their size in memory and a sandbox may hold hundreds of responses open
const maxForwardedHeader = 16 << 10

// hopHeaders apply to one connection only and are never forwarded
var hopHeaders = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

// dialFunc connects the egress proxy to a target
type dialFunc = func(ctx context.Context, network, addr string) (net.Conn, error)

// proxy is the egress proxy, the only way out of sandboxes with internet access or an allow-list
// It shares the broker listener with the API and the SOCKS5 proxy, and knows the sandbox by the token it sends as the proxy password
func (b *Broker) proxy(w http.ResponseWriter, r *http.Request) {
	grant, ok := b.proxyGrant(r)
	if !ok {
		w.Header().Set("Proxy-Authenticate", `Basic realm="umpteenth"`)
		http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
		return
	}

	// The grant's network policy decides by name whether the target may be reached at all
	target := r.Host
	if r.Method != http.MethodConnect {
		target = r.URL.Host
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		host, port = strings.Trim(target, "[]"), "80"
	}
	// Reject Unicode before lowercasing because Transport applies a different IDNA mapping to the original URL
	if !asciiHost(host) {
		http.Error(w, "use an ASCII or Punycode target hostname", http.StatusForbidden)
		return
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if err := checkTarget(grant, host); err != nil {
		b.recordProxy(r.Context(), grant, host, err)
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	// Every connection holds file descriptors on the host, so a sandbox can't open them without bound
	release, ok := grant.AcquireConn()
	if !ok {
		http.Error(w, "the sandbox has too many open proxy connections", http.StatusTooManyRequests)
		return
	}
	defer release()

	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(grant.Context(), cancel)
	defer stop()
	defer cancel()
	r = r.WithContext(ctx)
	dial := b.grantDialer(grant)
	if r.Method == http.MethodConnect {
		b.tunnel(w, r, grant, host, net.JoinHostPort(host, port), dial)
		return
	}
	b.forward(w, r, grant, host, dial)
}

// proxyGrant resolves the proxy grant from the proxy credentials
func (b *Broker) proxyGrant(r *http.Request) (*runner.ProxyGrant, bool) {
	encoded, ok := strings.CutPrefix(r.Header.Get("Proxy-Authorization"), "Basic ")
	if !ok {
		return nil, false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, false
	}
	_, token, ok := strings.Cut(string(raw), ":")
	if !ok || token == "" {
		return nil, false
	}
	return b.deps.Live.ProxyGrant(token)
}

// asciiHost keeps the hostname checked by the allowlist identical to the transport destination
func asciiHost(host string) bool {
	for _, c := range host {
		if c > 127 {
			return false
		}
	}
	return true
}

// grantDialer binds each upstream socket to the lifetime of its grant
func (b *Broker) grantDialer(grant *runner.ProxyGrant) dialFunc {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := b.dialer(grant.AllowPrivateNetwork)(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &grantConn{Conn: conn, untrack: grant.TrackConn(conn)}, nil
	}
}

type grantConn struct {
	net.Conn
	untrack func()
}

func (c *grantConn) Close() error {
	c.untrack()
	return c.Conn.Close()
}

// checkTarget decides by name whether a grant may reach a host, before any address is resolved
// Where the name leads is checked again for every address the dialer connects to
func checkTarget(g *runner.ProxyGrant, host string) error {
	switch g.Network {
	case sandbox.NetworkInternet:
		if host == "" {
			return errors.New("the request names no target host")
		}
		return nil
	case sandbox.NetworkAllowlist:
		if !DomainAllowed(host, g.AllowedDomains) {
			return fmt.Errorf("%s is not on this job's allow-list", host)
		}
		return nil
	default:
		return errors.New("the egress proxy only serves sandboxes with internet access or an allow-list")
	}
}

// tunnel connects a CONNECT request to the target and relays bytes both ways until either side closes
func (b *Broker) tunnel(w http.ResponseWriter, r *http.Request, grant *runner.ProxyGrant, host, target string, dial dialFunc) {
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "the proxy cannot tunnel on this connection", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), proxyDialTimeout)
	upstream, err := dial(ctx, "tcp", target)
	cancel()
	b.recordProxy(r.Context(), grant, host, err)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer func() { _ = upstream.Close() }()

	client, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = client.Close() }()
	untrack := grant.TrackConn(client)
	defer untrack()

	// The server may have left a deadline on the connection, which must not cut a long-lived tunnel short
	_ = client.SetDeadline(time.Time{})
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}
	relay(client, buffered, upstream)
}

// relay copies bytes both ways between a client and its upstream until either side is done
// Bytes the client sent before the tunnel was set up are already buffered in from and go first
func relay(client net.Conn, from io.Reader, upstream net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, from)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		done <- struct{}{}
	}()

	// Once one direction ends, both connections close, which also ends the other copy, since a peer that half-closes and goes silent or stops reading would otherwise hold it forever
	<-done
	_ = client.Close()
	_ = upstream.Close()
	<-done
}

// forward sends a plain HTTP request on to the target and copies the response back
func (b *Broker) forward(w http.ResponseWriter, r *http.Request, grant *runner.ProxyGrant, host string, dial dialFunc) {
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range hopHeaders {
		out.Header.Del(h)
	}
	transport := &http.Transport{DialContext: dial, ResponseHeaderTimeout: time.Minute, DisableKeepAlives: true, MaxResponseHeaderBytes: maxForwardedHeader}

	// A dial goes on after its request is gone, so without this a client that hangs up early gets past the limit of connections
	defer transport.CloseIdleConnections()
	resp, err := transport.RoundTrip(out)
	b.recordProxy(r.Context(), grant, host, err)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, h := range hopHeaders {
		resp.Header.Del(h)
	}
	for k, values := range resp.Header {
		for _, v := range values {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// recordProxy puts the first connection to each host and every refusal on the run's timeline, within the run's limit of broker calls
// Grants of image builds and MCP server tests belong to no run, so only the log shows their connections
func (b *Broker) recordProxy(ctx context.Context, grant *runner.ProxyGrant, host string, err error) {
	if err == nil {
		if !grant.FirstHost(host) {
			return
		}
		// Whoever wrote the job can delete its runs with their timelines, while the operator has to answer for what left this server
		attrs := []any{slog.String("host", clip(host)), slog.String("workspace", grant.WorkspaceID)}
		if grant.Live != nil {
			attrs = append(attrs, slog.String("run", grant.Live.Run.ID))
		}
		slog.InfoContext(ctx, "Sandbox connected to a host", attrs...)
	}
	if grant.Live == nil {
		return
	}
	payload := map[string]any{"endpoint": clip("proxy " + host), "ok": err == nil}
	if err != nil {
		payload["error"] = clip(err.Error())
	}
	emitCall(ctx, grant.Live, events.Event{Type: events.TypeBrokerCall, Payload: payload}, false)
}

// DomainAllowed reports whether a host is on an allow-list: an entry matches its exact name, and *.example.com matches every name below example.com
func DomainAllowed(host string, allowed []string) bool {
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	for _, entry := range allowed {
		entry = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(entry)), ".")
		if suffix, ok := strings.CutPrefix(entry, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
			continue
		}
		if host == entry {
			return true
		}
	}
	return false
}

// guardedDialer checks every address it connects to, so a name that resolves to a private address can't reach the private network
// Loopback and metadata addresses are refused even for jobs that may reach the private network, since they lead to Umpteenth itself and the host's credentials
// What offLimits reports and the blocked ports are refused for every job
func guardedDialer(offLimits func(netip.Addr) bool, blockedPorts []string) func(allowPrivate bool) dialFunc {
	return func(allowPrivate bool) dialFunc {
		dialer := &net.Dialer{Timeout: proxyDialTimeout, Control: func(_, address string, _ syscall.RawConn) error {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			addr, err := netip.ParseAddr(host)
			if err != nil {
				return err
			}
			if refused(addr, allowPrivate) || (offLimits != nil && offLimits(addr)) {
				return fmt.Errorf("%w: %s", errRefusedAddress, host)
			}
			if slices.Contains(blockedPorts, port) {
				return fmt.Errorf("%w: port %s is blocked", errRefusedAddress, port)
			}
			return nil
		}}
		return dialer.DialContext
	}
}

var errRefusedAddress = errors.New("the egress proxy does not connect to this address")

// refused classifies addresses like the control plane's own egress, so both guards agree on what is private
func refused(addr netip.Addr, allowPrivate bool) bool {
	if allowPrivate {
		return egress.HostLocal(addr)
	}
	return egress.Blocked(addr)
}
