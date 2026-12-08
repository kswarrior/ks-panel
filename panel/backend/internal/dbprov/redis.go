package dbprov

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// redisEngine uses Redis ACL users (Redis 6+) to provision a dedicated login
// scoped to a key prefix. Redis has no per-database users: logical databases
// are numeric and cannot be ACL-scoped, so an allocation maps to a key
// prefix while the ACL user is restricted to that prefix plus a non-admin
// command set. This limitation is surfaced in the UI and docs.
type redisEngine struct{}

func (*redisEngine) Name() string             { return "redis" }
func (*redisEngine) Aliases() []string        { return nil }
func (*redisEngine) DefaultPort() int         { return 6379 }
func (*redisEngine) MaxDatabaseNameLen() int  { return 64 }
func (*redisEngine) MaxUsernameLen() int      { return 64 }
func (*redisEngine) BackupMode() string       { return "" }

func (*redisEngine) ValidateDatabaseName(name string) error {
	if !redisPrefixNameRe.MatchString(name) {
		return fmt.Errorf("%w: Redis key prefixes must be 1-64 letters, digits, dots, colons, underscores or hyphens", ErrInvalidName)
	}
	return nil
}

func (*redisEngine) ValidateUsername(name string) error {
	if !redisUsernameRe.MatchString(name) {
		return fmt.Errorf("%w: Redis usernames must be 1-64 letters, digits, dots, underscores or hyphens", ErrInvalidUsername)
	}
	return nil
}

func (*redisEngine) ValidatePassword(password string) error { return ValidatePassword(password) }

func (*redisEngine) GeneratePassword() (string, error) { return GeneratePassword() }

// redisClient is a minimal RESP2 client. Using a tiny purpose-built client
// keeps the provisioning path dependency-free while still speaking the
// documented ACL/AUTH protocol.
type redisClient struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialRedis(ctx context.Context, host Host, username, password string) (*redisClient, error) {
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	address := adminAddress(host)
	var conn net.Conn
	var err error
	if host.TLS {
		tlsCfg := &tls.Config{ServerName: host.Address, MinVersion: tls.VersionTLS12}
		if hostOption(host, "tls_mode", "") == "skip-verify" {
			tlsCfg.InsecureSkipVerify = true
		}
		conn, err = tls.DialWithDialer(dialer, "tcp", address, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	c := &redisClient{conn: conn, r: bufio.NewReaderSize(conn, 32<<10)}
	if password != "" {
		args := []string{"AUTH", password}
		if username != "" {
			args = []string{"AUTH", username, password}
		}
		if _, err := c.do(args...); err != nil {
			c.Close()
			return nil, fmt.Errorf("authenticate: %w", err)
		}
	}
	return c, nil
}

func (c *redisClient) Close() {
	if c != nil && c.conn != nil {
		_ = c.conn.Close()
	}
}

func (c *redisClient) do(args ...string) (any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("empty redis command")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	if _, err := io.WriteString(c.conn, b.String()); err != nil {
		return nil, err
	}
	return readRESP(c.r)
}

func readRESP(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if len(line) < 3 || line[len(line)-2] != '\r' || line[len(line)-1] != '\n' {
		return nil, fmt.Errorf("malformed redis reply")
	}
	payload := line[1 : len(line)-2]
	switch line[0] {
	case '+':
		return payload, nil
	case '-':
		return nil, fmt.Errorf("redis: %s", payload)
	case ':':
		return strconv.ParseInt(payload, 10, 64)
	case '$':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, fmt.Errorf("malformed bulk length")
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, fmt.Errorf("malformed array length")
		}
		if n < 0 {
			return nil, nil
		}
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := readRESP(r)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported redis reply type %q", line[0])
	}
}

func (c *redisClient) stringCmd(args ...string) (string, error) {
	v, err := c.do(args...)
	if err != nil {
		return "", err
	}
	s, _ := v.(string)
	return s, nil
}

func (e *redisEngine) Test(ctx context.Context, host Host) (string, error) {
	c, err := dialRedis(ctx, host, host.AdminUsername, host.AdminPassword)
	if err != nil {
		return "", err
	}
	defer c.Close()
	info, err := c.stringCmd("INFO", "server")
	if err != nil {
		return "", fmt.Errorf("read version: %w", err)
	}
	version := "unknown"
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "redis_version:") {
			version = strings.TrimPrefix(line, "redis_version:")
			break
		}
	}
	if _, err := c.stringCmd("PING"); err != nil {
		return "", fmt.Errorf("ping: %w", err)
	}
	return "Redis " + version, nil
}

func redisMajorMinor(info string) (int, int) {
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "redis_version:") {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(line, "redis_version:"), ".")
		if len(parts) >= 2 {
			major, _ := strconv.Atoi(parts[0])
			minor, _ := strconv.Atoi(parts[1])
			return major, minor
		}
	}
	return 0, 0
}

func (e *redisEngine) Provision(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	if err := e.ValidatePassword(res.Password); err != nil {
		return err
	}
	c, err := dialRedis(ctx, host, host.AdminUsername, host.AdminPassword)
	if err != nil {
		return err
	}
	defer c.Close()

	info, _ := c.stringCmd("INFO", "server")
	major, minor := redisMajorMinor(info)
	if major > 0 && major < 6 {
		return fmt.Errorf("%w: Redis ACL users require Redis 6 or newer (server reports %d.%d)", ErrUnsupported, major, minor)
	}
	args := []string{
		"ACL", "SETUSER", res.Username,
		"on", "resetpass", ">" + res.Password,
		"resetkeys", "~" + res.Name + ":*",
		"+@all", "-@admin", "-@dangerous",
	}
	if major > 6 || (major == 6 && minor >= 2) {
		args = append(args, "resetchannels")
	}
	if _, err := c.do(args...); err != nil {
		return fmt.Errorf("create ACL user: %w", err)
	}
	if err := e.verifyCredentials(ctx, host, res); err != nil {
		return fmt.Errorf("verify new ACL user: %w", err)
	}
	return nil
}

func (e *redisEngine) RotatePassword(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	if err := e.ValidatePassword(res.Password); err != nil {
		return err
	}
	c, err := dialRedis(ctx, host, host.AdminUsername, host.AdminPassword)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.do("ACL", "SETUSER", res.Username, "resetpass", ">"+res.Password); err != nil {
		return fmt.Errorf("rotate password: %w", err)
	}
	if err := e.verifyCredentials(ctx, host, res); err != nil {
		return fmt.Errorf("verify rotated password: %w", err)
	}
	return nil
}

func (e *redisEngine) Drop(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	c, err := dialRedis(ctx, host, host.AdminUsername, host.AdminPassword)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.do("ACL", "DELUSER", res.Username); err != nil {
		return fmt.Errorf("delete ACL user: %w", err)
	}
	return nil
}

func (e *redisEngine) verifyCredentials(ctx context.Context, host Host, res Resource) error {
	c, err := dialRedis(ctx, host, res.Username, res.Password)
	if err != nil {
		return err
	}
	defer c.Close()
	who, err := c.stringCmd("ACL", "WHOAMI")
	if err != nil {
		return err
	}
	if who != res.Username {
		return fmt.Errorf("authenticated as unexpected user %q", who)
	}
	probeKey := res.Name + ":__kspanel_probe"
	if _, err := c.do("SET", probeKey, "1", "PX", "2000"); err != nil {
		return fmt.Errorf("write probe failed: %w", err)
	}
	_, _ = c.do("DEL", probeKey)
	return nil
}

func (e *redisEngine) TestCredentials(ctx context.Context, host Host, res Resource) error {
	return e.verifyCredentials(ctx, host, res)
}

func (*redisEngine) ConnectionURI(host Host, res Resource) string {
	u := url.URL{
		Scheme: "redis",
		Host:   publicHostPort(host),
		Path:   "/0",
		User:   url.UserPassword(res.Username, res.Password),
	}
	return u.String()
}
