import type { CapabilitiesResponse, ReleasePlan, TargetPlan } from "@opsdock/sdk";

// --- Capability intersection & action gating (A2/A3/A6) ---

export function hasAction(caps: CapabilitiesResponse | null | undefined, action: string): boolean {
  if (!caps) return false;
  return caps.actions.includes(action);
}

export function hasFeature(caps: CapabilitiesResponse | null | undefined, feature: string): boolean {
  if (!caps) return false;
  return caps.features.includes(feature);
}

export function hasMaterialType(caps: CapabilitiesResponse | null | undefined, typeId: string): boolean {
  if (!caps) return false;
  return caps.materialTypes.includes(typeId);
}

export function intersectCapabilities(
  caps: CapabilitiesResponse | null | undefined,
  supportedByClient: string[]
): string[] {
  if (!caps) return [];
  const clientSet = new Set(supportedByClient);
  return caps.actions.filter((a) => clientSet.has(a));
}

// --- JSON Schema 2020-12 generic form parser (ARC-34 / ARC-36) ---

export interface SchemaFieldDescriptor {
  name: string;
  label: string;
  kind: "string" | "number" | "boolean" | "enum" | "unsupported";
  required: boolean;
  enumValues?: string[];
  description?: string;
}

export interface ParsedSchemaForm {
  fields: SchemaFieldDescriptor[];
  unknownRequiredFields: string[];
  canSave: boolean;
  reason?: string;
}

export function parseSchemaForm(
  schemaJson: string,
  uiHintsJson?: string,
  supportedKinds: Array<"string" | "number" | "boolean" | "enum"> = ["string", "number", "boolean", "enum"]
): ParsedSchemaForm {
  let schema: Record<string, unknown>;
  try {
    schema = JSON.parse(schemaJson);
  } catch {
    return { fields: [], unknownRequiredFields: [], canSave: false, reason: "JSON Schema 解析失败" };
  }
  let hints: Record<string, { label?: string }> = {};
  if (uiHintsJson) {
    try {
      const h = JSON.parse(uiHintsJson);
      hints = (h?.fields ?? {}) as Record<string, { label?: string }>;
    } catch {
      // ignore invalid hints
    }
  }

  const requiredSet = new Set<string>(Array.isArray(schema.required) ? (schema.required as string[]) : []);
  const props = (schema.properties ?? {}) as Record<string, Record<string, unknown>>;
  const supported = new Set(supportedKinds);
  const fields: SchemaFieldDescriptor[] = [];
  const unknownRequiredFields: string[] = [];

  for (const [name, prop] of Object.entries(props)) {
    const req = requiredSet.has(name);
    const label = hints[name]?.label || name;
    let kind: SchemaFieldDescriptor["kind"] = "unsupported";
    let enumValues: string[] | undefined;

    if (Array.isArray(prop.enum)) {
      kind = supported.has("enum") ? "enum" : "unsupported";
      enumValues = prop.enum.map(String);
    } else if (prop.type === "string" && supported.has("string")) {
      kind = "string";
    } else if ((prop.type === "integer" || prop.type === "number") && supported.has("number")) {
      kind = "number";
    } else if (prop.type === "boolean" && supported.has("boolean")) {
      kind = "boolean";
    }

    if (kind === "unsupported" && req) {
      unknownRequiredFields.push(name);
    }
    fields.push({
      name,
      label,
      kind,
      required: req,
      enumValues,
      description: typeof prop.description === "string" ? prop.description : undefined,
    });
  }

  // Also flag required keys missing from properties entirely
  for (const reqName of requiredSet) {
    if (!(reqName in props)) {
      unknownRequiredFields.push(reqName);
    }
  }

  if (unknownRequiredFields.length > 0) {
    return {
      fields,
      unknownRequiredFields,
      canSave: false,
      reason: `存在当前端无法编辑的必填字段：${unknownRequiredFields.join(", ")}，已禁用保存并保留未知字段`,
    };
  }
  return { fields, unknownRequiredFields: [], canSave: true };
}

// Merge edited form values back onto original metadata, ALWAYS preserving untouched/unknown fields (ARC-34).
export function mergePreservingUnknown(
  original: Record<string, unknown>,
  edits: Record<string, unknown>,
  editableFields: string[]
): Record<string, unknown> {
  const result: Record<string, unknown> = { ...original };
  for (const key of editableFields) {
    if (key in edits) {
      result[key] = edits[key];
    }
  }
  return result;
}

// --- Release diff table rows (3.3 交互与样式) ---

export interface DiffRow {
  roleName: string;
  type: string;
  currentVersion: string;
  candidateVersion: string;
  targetId: string;
  changed: boolean;
  source: string;
  reversible: boolean;
  digest: string;
}

export function computePlanDiffRows(plan: ReleasePlan, targetId?: string): DiffRow[] {
  const rows: DiffRow[] = [];
  const entries: Array<[string, TargetPlan]> = targetId
    ? plan.targetPlans[targetId]
      ? [[targetId, plan.targetPlans[targetId]]]
      : []
    : Object.entries(plan.targetPlans);

  for (const [tid, tp] of entries) {
    for (const [role, eb] of Object.entries(tp.bindings)) {
      const current = tp.baselineBindings?.[role] || "(无)";
      rows.push({
        roleName: role,
        type: eb.type,
        currentVersion: current,
        candidateVersion: eb.versionId,
        targetId: tid,
        changed: current !== eb.versionId,
        source: eb.source,
        reversible: eb.reversible,
        digest: eb.digest,
      });
    }
  }
  return rows.sort((a, b) => a.targetId.localeCompare(b.targetId) || a.roleName.localeCompare(b.roleName));
}

// --- Standardized error labels in Simplified Chinese ---

const ERROR_LABELS: Record<string, string> = {
  UNAUTHORIZED: "登录已失效，请重新认证",
  FORBIDDEN: "无权执行此操作",
  CAPABILITY_DISABLED: "当前实例未启用该能力或插件已停用",
  TYPE_UNAVAILABLE: "物料类型不可用或提供者已禁用",
  SCHEMA_INVALID: "参数不符合物料模式校验规则",
  VERSION_CONFLICT: "版本冲突或已被锁定/撤销",
  DEPENDENCY_CYCLE: "检测到依赖环，请检查 dependsOn",
  INCOMPATIBLE_TARGET: "目标环境与物料兼容性不匹配",
  PLAN_STALE: "计划已过期或目标修订已变化，请重新生成计划",
  APPROVAL_REQUIRED: "需要授权审批后方可继续",
  APPROVAL_STALE: "审批已失效或与当前计划摘要不匹配",
  RESULT_UNKNOWN: "外部执行结果未知，请先对账核查（禁止盲目重放）",
  CONFLICT: "资源状态冲突，请刷新后重试",
};

export function formatErrorMessage(code: string, fallback?: string): string {
  return ERROR_LABELS[code] || fallback || "请求失败";
}

// --- Instance switch epoch guard (ARC-15 / ARC-35) ---

export class ConnectionEpochGuard {
  private epoch = 1;
  private instanceKey = "default";
  private abortController = new AbortController();

  getEpoch(): number {
    return this.epoch;
  }

  getInstanceKey(): string {
    return this.instanceKey;
  }

  getSignal(): AbortSignal {
    return this.abortController.signal;
  }

  switchTo(nextInstanceKey: string): number {
    this.abortController.abort();
    this.abortController = new AbortController();
    this.instanceKey = nextInstanceKey;
    this.epoch += 1;
    return this.epoch;
  }

  isCurrent(capturedEpoch: number): boolean {
    return this.epoch === capturedEpoch;
  }
}

export function validateMobileRemoteUrl(rawUrl: string, allowEmulatorLoopback = false): { ok: boolean; reason?: string } {
  const trimmed = rawUrl.trim();
  if (!trimmed) return { ok: false, reason: "请输入远端服务端地址" };
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return { ok: false, reason: "地址格式无效" };
  }
  const host = parsed.hostname.toLowerCase();
  if ((host === "127.0.0.1" || host === "localhost" || host === "::1") && !allowEmulatorLoopback) {
    return {
      ok: false,
      reason: "移动端不能使用手机自身的回环地址（127.0.0.1/localhost）访问电脑本机服务，请填写团队 HTTPS 地址或局域网测试地址",
    };
  }
  return { ok: true };
}
