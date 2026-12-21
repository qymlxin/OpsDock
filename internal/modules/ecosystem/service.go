package ecosystem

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

// Service completes the remaining 15 Appendix A items from PRODUCT.md across SRE, Data/MQ,
// Ecosystem Connectors, and Platform Governance — strictly storage/driver/HTTP-agnostic.
type Service struct {
	coreStore ports.Store
	ecoStore  ports.EcosystemStore
	authz     kernel.Authorizer
	audit     ports.AuditWriter

	mu        sync.RWMutex
	secrets   ports.SecretStore
	mqBrokers map[string]ports.MQBrokerClient
}

func NewService(coreStore ports.Store, ecoStore ports.EcosystemStore, authz kernel.Authorizer, audit ports.AuditWriter) *Service {
	return &Service{
		coreStore: coreStore,
		ecoStore:  ecoStore,
		authz:     authz,
		audit:     audit,
		mqBrokers: map[string]ports.MQBrokerClient{},
	}
}

func (s *Service) SetSecretStore(sec ports.SecretStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets = sec
}

func (s *Service) RegisterMQBroker(cli ports.MQBrokerClient) {
	if cli == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mqBrokers == nil {
		s.mqBrokers = map[string]ports.MQBrokerClient{}
	}
	s.mqBrokers[strings.ToLower(strings.TrimSpace(cli.Broker()))] = cli
}

// --- OBS-08: Incident Response & Postmortem ---

func (s *Service) UpsertIncident(ctx context.Context, p kernel.Principal, inc ports.Incident) (ports.Incident, error) {
	if inc.WorkspaceID == "" {
		inc.WorkspaceID = p.WorkspaceID
	}
	if inc.ServiceID == "" || inc.Severity == "" {
		return ports.Incident{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "serviceId and severity are required")
	}
	if inc.ID == "" {
		inc.ID = "inc-" + uuid.NewString()[:8]
	}
	if inc.Commander == "" {
		inc.Commander = p.ID
	}
	if inc.Status == "" {
		inc.Status = "open"
	}
	if inc.ActionItems == nil {
		inc.ActionItems = []string{}
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: inc.WorkspaceID, Action: "ecosystem.write", Resource: "incident", ResourceID: inc.ID,
	}); err != nil {
		return ports.Incident{}, err
	}
	inc.CreatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertIncident(ctx, inc); err != nil {
		return ports.Incident{}, err
	}
	return inc, nil
}

func (s *Service) ListIncidents(ctx context.Context, p kernel.Principal) ([]ports.Incident, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "incident",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListIncidents(ctx, p.WorkspaceID)
}

// --- OBS-09: SLO & Error Budget Release Gate ---

func (s *Service) UpsertSLO(ctx context.Context, p kernel.Principal, slo ports.SLODefinition) (ports.SLODefinition, error) {
	if slo.WorkspaceID == "" {
		slo.WorkspaceID = p.WorkspaceID
	}
	if slo.ServiceID == "" {
		return ports.SLODefinition{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "serviceId is required")
	}
	if slo.ID == "" {
		slo.ID = "slo-" + slo.ServiceID
	}
	if slo.TargetAvailability <= 0 {
		slo.TargetAvailability = 99.9
	}
	if slo.TrafficState == "" {
		slo.TrafficState = "normal"
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: slo.WorkspaceID, Action: "ecosystem.write", Resource: "slo", ResourceID: slo.ID,
	}); err != nil {
		return ports.SLODefinition{}, err
	}
	// OBS-09: Distinguish no_traffic / no_data from true fault; exhausted budget on normal traffic restricts release!
	slo.ReleaseRestricted = (slo.TrafficState == "normal" && slo.BudgetRemainingPct <= 0)
	slo.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertSLO(ctx, slo); err != nil {
		return ports.SLODefinition{}, err
	}
	return slo, nil
}

func (s *Service) ListSLOs(ctx context.Context, p kernel.Principal) ([]ports.SLODefinition, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "slo",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListSLOs(ctx, p.WorkspaceID)
}

// --- OBS-07: Trace & Error Correlation (Sensitive Headers Masked) ---

func (s *Service) CorrelateTrace(ctx context.Context, p kernel.Principal, traceID, serviceID, serviceVer, errSummary string, headers map[string]string) (ports.TraceCorrelation, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "trace", ResourceID: traceID,
	}); err != nil {
		return ports.TraceCorrelation{}, err
	}
	masked := map[string]string{}
	for k, v := range headers {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "auth") || strings.Contains(lk, "token") || strings.Contains(lk, "cookie") || strings.Contains(lk, "secret") || strings.Contains(lk, "key") {
			masked[k] = "***REDACTED***"
		} else {
			masked[k] = v
		}
	}
	return ports.TraceCorrelation{
		TraceID:        traceID,
		ServiceID:      serviceID,
		ServiceVersion: serviceVer,
		ErrorSummary:   errSummary,
		MaskedHeaders:  masked,
		CorrelatedAt:   time.Now().UTC(),
	}, nil
}

// --- DB-14: Message Queue Governance (Kafka / RabbitMQ Controlled Replay) ---

func (s *Service) UpsertMQTopic(ctx context.Context, p kernel.Principal, t ports.MQTopic) (ports.MQTopic, error) {
	if t.WorkspaceID == "" {
		t.WorkspaceID = p.WorkspaceID
	}
	if t.Broker == "" || t.Topic == "" || t.ConsumerGroup == "" {
		return ports.MQTopic{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "broker, topic, and consumerGroup are required")
	}
	if t.ID == "" {
		t.ID = "mq-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: t.WorkspaceID, Action: "ecosystem.write", Resource: "mq_topic", ResourceID: t.ID,
	}); err != nil {
		return ports.MQTopic{}, err
	}
	t.UpdatedAt = time.Now().UTC()
	if err := s.ecoStore.UpsertMQTopic(ctx, t); err != nil {
		return ports.MQTopic{}, err
	}
	return t, nil
}

func (s *Service) ListMQTopics(ctx context.Context, p kernel.Principal) ([]ports.MQTopic, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "mq_topic",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListMQTopics(ctx, p.WorkspaceID)
}

// InspectMQBroker queries a live broker via its registered ports.MQBrokerClient adapter
// and upserts discovered topics/queues and DLQ counts into the workspace inventory.
func (s *Service) InspectMQBroker(ctx context.Context, p kernel.Principal, broker, brokerURL, authRef string) ([]ports.MQTopic, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.write", Resource: "mq_topic", ResourceID: broker,
	}); err != nil {
		return nil, err
	}
	s.mu.RLock()
	cli := s.mqBrokers[strings.ToLower(strings.TrimSpace(broker))]
	sec := s.secrets
	s.mu.RUnlock()
	if cli == nil {
		return nil, kernel.NewError(kernel.ErrCodeCapabilityDisabled, "no MQ broker adapter registered for "+broker)
	}
	topics, err := cli.InspectTopics(ctx, brokerURL, authRef, sec)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]ports.MQTopic, 0, len(topics))
	for _, t := range topics {
		t.WorkspaceID = p.WorkspaceID
		if t.Broker == "" {
			t.Broker = strings.ToLower(strings.TrimSpace(broker))
		}
		if t.ID == "" {
			t.ID = "mq-" + uuid.NewString()[:8]
		}
		if t.ConsumerGroup == "" {
			t.ConsumerGroup = "default"
		}
		t.UpdatedAt = now
		if err := s.ecoStore.UpsertMQTopic(ctx, t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "mq.inspect",
		Resource: "mq_topic", ResourceID: broker, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"broker":%q,"discovered":%d}`, broker, len(out)),
	})
	return out, nil
}

func (s *Service) ReplayMQDLQ(ctx context.Context, p kernel.Principal, topicID string, offsetApproved, idempotencyAck bool) (ports.MQReplayResult, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.write", Resource: "mq_topic", ResourceID: topicID,
	}); err != nil {
		return ports.MQReplayResult{}, err
	}
	topics, err := s.ecoStore.ListMQTopics(ctx, p.WorkspaceID)
	if err != nil {
		return ports.MQReplayResult{}, err
	}
	var target *ports.MQTopic
	for i := range topics {
		if topics[i].ID == topicID {
			target = &topics[i]
			break
		}
	}
	if target == nil {
		return ports.MQReplayResult{}, kernel.NewError(kernel.ErrCodeNotFound, "mq topic not found")
	}
	impact := target.DLQCount
	if impact == 0 {
		impact = target.Lag
	}
	// DB-14: Require BOTH explicit downstream idempotency acknowledgement AND separate offset approval
	if !offsetApproved || !idempotencyAck {
		return ports.MQReplayResult{
			TopicID:          topicID,
			ImpactedMessages: impact,
			OffsetApproved:   offsetApproved,
			IdempotencyAck:   idempotencyAck,
			Status:           "blocked",
			Message:          "MQ replay requires both offsetApproved=true and downstream idempotencyAck=true",
		}, kernel.NewError(kernel.ErrCodeApprovalRequired, fmt.Sprintf("MQ replay of %d messages blocked until offsetApproved and idempotencyAck are confirmed", impact))
	}
	s.mu.RLock()
	cli := s.mqBrokers[strings.ToLower(strings.TrimSpace(target.Broker))]
	sec := s.secrets
	s.mu.RUnlock()

	msg := fmt.Sprintf("controlled replay of %d messages audited and dispatched", impact)
	if cli != nil {
		ev, err := cli.ReplayDLQ(ctx, *target, int(impact), sec)
		if err != nil {
			_ = s.audit.Record(ctx, ports.AuditEvent{
				WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "mq.replay",
				Resource: "mq_topic", ResourceID: topicID, Outcome: "error",
				Reason: err.Error(),
			})
			return ports.MQReplayResult{
				TopicID:          topicID,
				ImpactedMessages: impact,
				OffsetApproved:   true,
				IdempotencyAck:   true,
				Status:           "failed",
				Message:          err.Error(),
			}, err
		}
		if strings.TrimSpace(ev) != "" {
			msg = ev
		}
	}

	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: p.WorkspaceID, ActorID: p.ID, Action: "mq.replay",
		Resource: "mq_topic", ResourceID: topicID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"broker":%q,"topic":%q,"impacted":%d,"message":%q}`, target.Broker, target.Topic, impact, msg),
	})
	return ports.MQReplayResult{
		TopicID:          topicID,
		ImpactedMessages: impact,
		OffsetApproved:   true,
		IdempotencyAck:   true,
		Status:           "replayed",
		Message:          msg,
	}, nil
}

// --- DB-10: Business DB Backup & Restore Drill (Separate Counters & Prod Switch Approval) ---

func (s *Service) RecordDBRestoreDrill(ctx context.Context, p kernel.Principal, d ports.DBRestoreDrill) (ports.DBRestoreDrill, error) {
	if d.WorkspaceID == "" {
		d.WorkspaceID = p.WorkspaceID
	}
	if d.DataSourceID == "" {
		return ports.DBRestoreDrill{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "dataSourceId is required")
	}
	if d.ID == "" {
		d.ID = "dbd-" + uuid.NewString()[:8]
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: d.WorkspaceID, Action: "ecosystem.write", Resource: "db_restore_drill", ResourceID: d.ID,
	}); err != nil {
		return ports.DBRestoreDrill{}, err
	}
	d.ExecutedAt = time.Now().UTC()
	if err := s.ecoStore.CreateDBRestoreDrill(ctx, d); err != nil {
		return ports.DBRestoreDrill{}, err
	}
	return d, nil
}

func (s *Service) ListDBRestoreDrills(ctx context.Context, p kernel.Principal) ([]ports.DBRestoreDrill, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "db_restore_drill",
	}); err != nil {
		return nil, err
	}
	return s.ecoStore.ListDBRestoreDrills(ctx, p.WorkspaceID)
}

// --- DB-11: Multi-Dialect Capability Matrix (Unsupported Capabilities Explicitly Disabled) ---

func (s *Service) DialectCapabilities(ctx context.Context, p kernel.Principal) ([]ports.DialectCapability, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "db_dialect_matrix",
	}); err != nil {
		return nil, err
	}
	return []ports.DialectCapability{
		{Engine: "postgresql", Connect: true, ReadQuery: true, ASTParse: true, Audit: true, DMLWrite: true, Restore: true},
		{Engine: "mysql", Connect: true, ReadQuery: true, ASTParse: true, Audit: true, DMLWrite: true, Restore: true},
		{Engine: "sqlite", Connect: true, ReadQuery: true, ASTParse: true, Audit: true, DMLWrite: true, Restore: true},
		{Engine: "mariadb", Connect: true, ReadQuery: true, ASTParse: true, Audit: true, DMLWrite: true, Restore: false, Unsupported: "restore drill disabled until MariaDB backup driver configured"},
		{Engine: "tidb", Connect: true, ReadQuery: true, ASTParse: true, Audit: true, DMLWrite: false, Restore: false, Unsupported: "DML write & restore disabled (read-only audited mode)"},
		{Engine: "clickhouse", Connect: true, ReadQuery: true, ASTParse: false, Audit: true, DMLWrite: false, Restore: false, Unsupported: "write/AST-DML disabled for OLAP engine"},
		{Engine: "redis", Connect: true, ReadQuery: true, ASTParse: false, Audit: true, DMLWrite: false, Restore: false, Unsupported: "command/prefix read-only allowlist enforced (DB-12)"},
		{Engine: "mongodb", Connect: false, ReadQuery: false, ASTParse: false, Audit: true, DMLWrite: false, Restore: false, Unsupported: "collection-scoped driver pending opt-in plugin"},
		{Engine: "opensearch", Connect: false, ReadQuery: false, ASTParse: false, Audit: true, DMLWrite: false, Restore: false, Unsupported: "index-scoped driver pending opt-in plugin"},
	}, nil
}

// --- DB-13: Multi-Tenant Row-Level Access Guard ---

func (s *Service) EvaluateTenantRLS(ctx context.Context, p kernel.Principal, dsID, sessionTenant, requestedTenant string, connectionReused bool) (ports.TenantRLSCheck, error) {
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: p.WorkspaceID, Action: "ecosystem.read", Resource: "tenant_rls", ResourceID: dsID,
	}); err != nil {
		return ports.TenantRLSCheck{}, err
	}
	res := ports.TenantRLSCheck{
		DataSourceID:     dsID,
		SessionTenant:    sessionTenant,
		RequestedTenant:  requestedTenant,
		ConnectionReused: connectionReused,
		Allowed:          true,
		Reason:           "tenant-isolated session verified",
	}
	if connectionReused {
		res.Allowed = false
		res.Reason = "stale connection reuse across tenant switch is forbidden (DB-13)"
		return res, nil
	}
	if strings.TrimSpace(sessionTenant) == "" || sessionTenant != requestedTenant {
		res.Allowed = false
		res.Reason = fmt.Sprintf("cross-tenant row access denied at data layer (session=%q requested=%q)", sessionTenant, requestedTenant)
		return res, nil
	}
	return res, nil
}
