package redis_ds

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "datasource.redis"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindDataSource,
		Requires:     []string{"insights"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"db.redis.read"},
		Permissions:  []string{"db.query"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type RedisRegistrar interface {
	RegisterRedisExecutor(ex ports.RedisExecutor)
}

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("insights.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(RedisRegistrar); ok {
		reg.RegisterRedisExecutor(NewExecutor())
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor implements a pure-Go RESP2 TCP client for controlled read-only Redis inspection (DB-12).
type Executor struct{}

func NewExecutor() *Executor { return &Executor{} }
func (e *Executor) ID() string { return PluginID }

func (e *Executor) ExecCommand(ctx context.Context, addr, cmd string, args ...string) (string, error) {
	dialAddr := strings.TrimPrefix(strings.TrimSpace(addr), "redis://")
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", dialAddr)
	if err != nil {
		return "", fmt.Errorf("redis dial %s: %w", dialAddr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	parts := append([]string{cmd}, args...)
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(parts))
	for _, p := range parts {
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(p), p)
	}
	if _, err := conn.Write([]byte(sb.String())); err != nil {
		return "", err
	}

	r := bufio.NewReader(conn)
	return readRESPValue(r)
}

func readRESPValue(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", fmt.Errorf("empty redis reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", fmt.Errorf("redis error: %s", line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "(nil)", nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "(nil)", nil
		}
		items := make([]string, 0, n)
		for i := 0; i < n; i++ {
			v, err := readRESPValue(r)
			if err != nil {
				return "", err
			}
			items = append(items, v)
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	default:
		return line, nil
	}
}
