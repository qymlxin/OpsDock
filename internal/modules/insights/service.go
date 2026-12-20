package insights

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Default read-only Redis commands allowed when none explicitly restricted (DB-12).
var safeReadOnlyRedisCommands = map[string]bool{
	"PING":   true,
	"GET":    true,
	"TTL":    true,
	"PTTL":   true,
	"EXISTS": true,
	"TYPE":   true,
	"LLEN":   true,
	"HLEN":   true,
	"SCARD":  true,
	"ZCARD":  true,
	"DBSIZE": true,
}

// Service implements P2-A Delivery Quality Insights (REL-12 DORA, REL-11 Release Trains, CI-08 Multi-Arch)
// and Non-Relational Redis Governance (DB-12).
type Service struct {
	mu        sync.RWMutex
	coreStore ports.Store
	p2Store   ports.P2Store
	secrets   ports.SecretStore
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	redisExec ports.RedisExecutor
}

func NewService(core ports.Store, p2 ports.P2Store, sec ports.SecretStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{
		coreStore: core,
		p2Store:   p2,
		secrets:   sec,
		authz:     authz,
		audit:     audit,
	}
}

func (s *Service) RegisterRedisExecutor(ex ports.RedisExecutor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redisExec = ex
}

// ComputeDORAMetrics computes DORA delivery metrics from unique releases so retry attempts never inflate counts (REL-12).
func (s *Service) ComputeDORAMetrics(ctx context.Context, p kernel.Principal, envFilter string) (ports.DORAReport, error) {
	rels, err := s.coreStore.ListReleases(ctx, p.WorkspaceID)
	if err != nil {
		return ports.DORAReport{}, err
	}
	aprs, _ := s.coreStore.ListApprovals(ctx, p.WorkspaceID)
	targets, _ := s.coreStore.ListTargets(ctx, p.WorkspaceID)
	targetEnv := map[string]string{}
	for _, t := range targets {
		targetEnv[t.ID] = t.Environment
	}

	byEnv := map[string]ports.DORAEnvStat{}
	seenRelease := map[string]bool{}
	total, succ, failed := 0, 0, 0
	var mttrSum float64
	mttrCnt := 0

	for _, r := range rels {
		if seenRelease[r.ID] {
			continue // strictly count each release once regardless of retries (REL-12)
		}
		seenRelease[r.ID] = true

		env := "unknown"
		for tid := range r.Targets {
			if e := targetEnv[tid]; e != "" {
				env = e
				break
			}
		}
		if envFilter != "" && envFilter != "*" && env != envFilter {
			continue
		}
		total++
		st := byEnv[env]
		st.Total++
		switch r.Status {
		case ports.ReleaseSucceeded:
			succ++
			st.Succeeded++
		case ports.ReleaseFailed, ports.ReleasePartialFailure, ports.ReleaseRolledBack:
			failed++
			st.Failed++
			if dur := r.UpdatedAt.Sub(r.CreatedAt).Seconds(); dur >= 0 {
				mttrSum += dur
				mttrCnt++
			}
		}
		if st.Total > 0 {
			st.CFR = float64(st.Failed) / float64(st.Total)
		}
		byEnv[env] = st
	}

	var aprSum float64
	aprCnt := 0
	for _, a := range aprs {
		if a.Status == ports.ApprovalApproved && !a.UpdatedAt.Before(a.CreatedAt) {
			aprSum += a.UpdatedAt.Sub(a.CreatedAt).Seconds()
			aprCnt++
		}
	}

	cfr := 0.0
	if total > 0 {
		cfr = float64(failed) / float64(total)
	}
	avgMTTR := 0.0
	if mttrCnt > 0 {
		avgMTTR = mttrSum / float64(mttrCnt)
	}
	avgApr := 0.0
	if aprCnt > 0 {
		avgApr = aprSum / float64(aprCnt)
	}

	return ports.DORAReport{
		WorkspaceID:        p.WorkspaceID,
		Environment:        envFilter,
		TotalReleases:      total,
		SucceededReleases:  succ,
		FailedOrRolledBack: failed,
		ChangeFailureRate:  cfr,
		AvgMTTRSeconds:     avgMTTR,
		AvgApprovalWaitSec: avgApr,
		ByEnvironment:      byEnv,
		GeneratedAt:        time.Now().UTC(),
	}, nil
}

// --- REL-11: Cross-Service Frozen Release Trains ---

func (s *Service) CreateReleaseTrain(ctx context.Context, p kernel.Principal, rt ports.ReleaseTrain) (ports.ReleaseTrain, error) {
	if rt.WorkspaceID == "" {
		rt.WorkspaceID = p.WorkspaceID
	}
	if rt.ID == "" {
		rt.ID = "train-" + uuid.NewString()[:8]
	}
	if rt.Name == "" || len(rt.Services) == 0 {
		return ports.ReleaseTrain{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "release train name and services are required")
	}
	if rt.Status == "" {
		rt.Status = "frozen"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: rt.WorkspaceID, Action: "release.submit", Resource: "release_train", ResourceID: rt.ID,
	}); err != nil {
		return ports.ReleaseTrain{}, err
	}
	rt.CreatedBy = p.ID
	rt.CreatedAt = time.Now().UTC()
	if err := s.p2Store.CreateReleaseTrain(ctx, rt); err != nil {
		return ports.ReleaseTrain{}, err
	}
	return rt, nil
}

func (s *Service) ListReleaseTrains(ctx context.Context, p kernel.Principal) ([]ports.ReleaseTrain, error) {
	return s.p2Store.ListReleaseTrains(ctx, p.WorkspaceID)
}

// --- CI-08: Multi-Arch Artifact Compatibility Guard ---

func (s *Service) CheckMultiArch(ctx context.Context, p kernel.Principal, targetID string, artifactArchs []string) (ports.MultiArchCheck, error) {
	tgt, err := s.coreStore.GetTarget(ctx, p.WorkspaceID, targetID)
	if err != nil {
		return ports.MultiArchCheck{}, err
	}
	tgtOS, _ := tgt.Facts["os"].(string)
	if tgtOS == "" {
		tgtOS = "linux"
	}
	tgtArch, _ := tgt.Facts["arch"].(string)
	if tgtArch == "" {
		tgtArch = "amd64"
	}
	want := strings.ToLower(tgtOS + "/" + tgtArch)
	matched := false
	for _, a := range artifactArchs {
		la := strings.ToLower(strings.TrimSpace(a))
		if la == want || la == strings.ToLower(tgtArch) {
			matched = true
			break
		}
	}
	if !matched {
		return ports.MultiArchCheck{
			TargetID:      tgt.ID,
			TargetOS:      tgtOS,
			TargetArch:    tgtArch,
			ArtifactArchs: artifactArchs,
			Compatible:    false,
			Reason:        fmt.Sprintf("INCOMPATIBLE_TARGET: target requires %s but artifact only provides %v", want, artifactArchs),
		}, kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s requires %s, artifact only provides %v", tgt.ID, want, artifactArchs))
	}
	return ports.MultiArchCheck{
		TargetID:      tgt.ID,
		TargetOS:      tgtOS,
		TargetArch:    tgtArch,
		ArtifactArchs: artifactArchs,
		Compatible:    true,
		Reason:        fmt.Sprintf("compatible with %s", want),
	}, nil
}

// --- DB-12: Non-Relational Redis Governance (Command & Key-Prefix Authorization) ---

func (s *Service) CreateRedisSource(ctx context.Context, p kernel.Principal, rs ports.RedisSource) (ports.RedisSource, error) {
	if rs.WorkspaceID == "" {
		rs.WorkspaceID = p.WorkspaceID
	}
	if rs.ProjectID == "" {
		rs.ProjectID = "default"
	}
	if rs.ID == "" {
		rs.ID = "rds-" + uuid.NewString()[:8]
	}
	if !strings.HasPrefix(rs.AddrRef, "env:") && !strings.HasPrefix(rs.AddrRef, "file:") {
		return ports.RedisSource{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "redis addrRef must use env: or file: reference")
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: rs.WorkspaceID, ProjectID: rs.ProjectID, Action: "db.datasource.write", Resource: "redis_source", ResourceID: rs.ID,
	}); err != nil {
		return ports.RedisSource{}, err
	}
	rs.CreatedAt = time.Now().UTC()
	if err := s.p2Store.CreateRedisSource(ctx, rs); err != nil {
		return ports.RedisSource{}, err
	}
	return rs, nil
}

func (s *Service) ListRedisSources(ctx context.Context, p kernel.Principal) ([]ports.RedisSource, error) {
	return s.p2Store.ListRedisSources(ctx, p.WorkspaceID)
}

func (s *Service) ExecRedisReadOnly(ctx context.Context, p kernel.Principal, sourceID, cmd string, args []string) (ports.RedisExecResult, error) {
	rs, err := s.p2Store.GetRedisSource(ctx, p.WorkspaceID, sourceID)
	if err != nil {
		return ports.RedisExecResult{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, ProjectID: rs.ProjectID, TargetID: rs.ID, Action: "db.query", Resource: "redis_source", ResourceID: rs.ID,
	}); err != nil {
		return ports.RedisExecResult{}, err
	}

	upperCmd := strings.ToUpper(strings.TrimSpace(cmd))
	// Reject destructive, write, or unknown commands by default (DB-12)
	if !safeReadOnlyRedisCommands[upperCmd] {
		_ = s.audit.Record(ctx, ports.AuditEvent{
			WorkspaceID: p.WorkspaceID, ProjectID: rs.ProjectID, TargetID: rs.ID, ActorID: p.ID,
			Action: "redis.exec", Resource: "redis_source", ResourceID: rs.ID, Outcome: "deny", Reason: "command not in read-only allowlist: " + upperCmd,
		})
		return ports.RedisExecResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("redis command %q blocked (only read-only commands permitted)", upperCmd))
	}
	if len(rs.AllowedCommands) > 0 {
		okCmd := false
		for _, ac := range rs.AllowedCommands {
			if strings.EqualFold(ac, upperCmd) {
				okCmd = true
				break
			}
		}
		if !okCmd {
			return ports.RedisExecResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("redis command %q not allowed for source %s", upperCmd, rs.ID))
		}
	}

	keyArg := ""
	if len(args) > 0 {
		keyArg = args[0]
		if len(rs.AllowedPrefixes) > 0 {
			okPrefix := false
			for _, pref := range rs.AllowedPrefixes {
				if strings.HasPrefix(keyArg, pref) {
					okPrefix = true
					break
				}
			}
			if !okPrefix {
				_ = s.audit.Record(ctx, ports.AuditEvent{
					WorkspaceID: p.WorkspaceID, ProjectID: rs.ProjectID, TargetID: rs.ID, ActorID: p.ID,
					Action: "redis.exec", Resource: "redis_source", ResourceID: rs.ID, Outcome: "deny", Reason: "key prefix denied: " + keyArg,
				})
				return ports.RedisExecResult{}, kernel.NewError(kernel.ErrCodeForbidden, fmt.Sprintf("redis key %q outside allowedPrefixes", keyArg))
			}
		}
	}

	s.mu.RLock()
	ex := s.redisExec
	s.mu.RUnlock()
	if ex == nil {
		return ports.RedisExecResult{}, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "datasource.redis plugin is disabled")
	}
	addr, err := s.secrets.Resolve(ctx, rs.AddrRef)
	if err != nil {
		return ports.RedisExecResult{}, err
	}
	resStr, err := ex.ExecCommand(ctx, addr, upperCmd, args...)
	if err != nil {
		return ports.RedisExecResult{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ProjectID: rs.ProjectID, TargetID: rs.ID, ActorID: p.ID,
		Action: "redis.exec", Resource: "redis_source", ResourceID: rs.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"command":%q,"key":%q}`, upperCmd, keyArg),
	})
	return ports.RedisExecResult{SourceID: rs.ID, Command: upperCmd, Key: keyArg, Result: resStr}, nil
}
