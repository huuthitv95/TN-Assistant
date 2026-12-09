import { useCallback, useEffect, useState } from "react";
import { api, message, type RecordValue } from "./api";
import { Busy, Notice } from "./ui";

export type AuthSettingsConfig = {
  registration: RecordValue;
  login: RecordValue;
  email: RecordValue;
};
export type AuthSettingsResponse = {
  revision: number;
  config: RecordValue;
  email_delivery: RecordValue;
};

const METHOD_LABELS: Record<string, string> = {
  tn_account: "Tài khoản TN",
  google: "claude-opus-5",
  zalo: "Zalo",
  guest: "Khách (guest)",
};
const IDENTIFIER_LABELS: Record<string, string> = {
  username: "Chỉ tên đăng nhập",
  email: "Chỉ email",
  username_or_email: "Tên đăng nhập hoặc email",
};

function toggle(config: AuthSettingsConfig, group: "registration" | "login", method: string, key = "enabled"): boolean {
  const entry = config[group]?.[method];
  return Boolean(entry && (entry as RecordValue)[key]);
}

export function AuthSettings({
  notify,
  onDirty,
}: {
  notify: (text: string) => void;
  onDirty: (dirty: boolean) => void;
}) {
  const [data, setData] = useState<AuthSettingsResponse>();
  const [draft, setDraft] = useState<AuthSettingsConfig>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");

  const load = useCallback(
    (signal?: AbortSignal) => {
      setError("");
      api<AuthSettingsResponse>("/v1/admin/settings/auth", "GET", undefined, signal)
        .then((res) => {
          setData(res);
          setDraft(res.config as unknown as AuthSettingsConfig);
          onDirty(false);
        })
        .catch((e) => {
          if (!signal?.aborted) setLoadError(message(e));
        });
    },
    [onDirty],
  );

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load]);

  if (loadError) {
    return <Notice error={loadError} onRetry={() => load()} />;
  }
  if (!data || !draft) {
    return <Busy />;
  }

  const delivery = data.email_delivery ?? {};
  const deliveryConfigured = delivery["configured"] === true;
  const dirtyState = JSON.stringify(draft) !== JSON.stringify(data.config);

  function setToggle(group: "registration" | "login", method: string, value: boolean) {
    setDraft((current) => {
      const next = structuredClone(current!);
      next[group][method] = { ...(next[group][method] as RecordValue), enabled: value };
      return next;
    });
  }
  function setIdentifier(value: string) {
    setDraft((current) => {
      const next = structuredClone(current!);
      next.login.tn_account = { ...(next.login.tn_account as RecordValue), identifier: value };
      return next;
    });
  }
  function setEmail(key: "email_required" | "email_verification_required", value: boolean) {
    setDraft((current) => {
      const next = structuredClone(current!);
      next.registration.tn_account = { ...(next.registration.tn_account as RecordValue), [key]: value };
      return next;
    });
  }

  async function save() {
    if (!data || !draft) return;
    setBusy(true);
    setError("");
    try {
      const res = await api<AuthSettingsResponse>("/v1/admin/settings/auth", "PUT", {
        revision: data.revision,
        config: draft,
      });
      setData(res);
      setDraft(res.config as unknown as AuthSettingsConfig);
      onDirty(false);
      notify("Đã lưu cấu hình xác thực.");
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }

  const registrationMethods = ["tn_account", "google", "zalo", "guest"];
  const loginMethods = ["tn_account", "google", "zalo"];
  return (
    <div className="stack" data-testid="auth-settings">
      {error ? <Notice error={error} /> : null}
      <section className="card">
        <h2>Đăng ký</h2>
        {registrationMethods.map((method) => (
          <label key={method} className="row">
            <input
              type="checkbox"
              checked={toggle(draft, "registration", method)}
              onChange={(e) => setToggle("registration", method, e.target.checked)}
              data-testid={`register-${method}`}
            />
            {METHOD_LABELS[method] ?? method}
          </label>
        ))}
        <label className="row">
          <input
            type="checkbox"
            checked={toggle(draft, "registration", "tn_account", "email_required")}
            onChange={(e) => setEmail("email_required", e.target.checked)}
            data-testid="email-required"
          />
          Bắt buộc email khi đăng ký
        </label>
        <label className="row">
          <input
            type="checkbox"
            checked={toggle(draft, "registration", "tn_account", "email_verification_required")}
            onChange={(e) => setEmail("email_verification_required", e.target.checked)}
            data-testid="email-verification-required"
          />
          Bắt buộc xác thực email
        </label>
      </section>
      <section className="card">
        <h2>Đăng nhập</h2>
        {loginMethods.map((method) => (
          <label key={method} className="row">
            <input
              type="checkbox"
              checked={toggle(draft, "login", method)}
              onChange={(e) => setToggle("login", method, e.target.checked)}
              data-testid={`login-${method}`}
            />
            {METHOD_LABELS[method] ?? method}
          </label>
        ))}
        <label className="row">
          Định danh đăng nhập TN
          <select
            value={String((draft.login.tn_account as RecordValue)?.identifier ?? "username_or_email")}
            onChange={(e) => setIdentifier(e.target.value)}
            data-testid="login-identifier"
          >
            {Object.entries(IDENTIFIER_LABELS).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
      </section>
      <section className="card">
        <h2>Gửi email xác thực</h2>
        {deliveryConfigured ? (
          <p>Đã cấu hình nhà cung cấp email.</p>
        ) : (
          <p className="notice">
            Chưa cấu hình nhà cung cấp email ({String(delivery["state"] ?? "not_configured")}). Máy chủ sẽ không gửi
            thư xác thực và không báo đã gửi khi chưa có nhà cung cấp.
          </p>
        )}
      </section>
      <div className="row">
        <button type="button" onClick={save} disabled={busy || !dirtyState} data-testid="auth-save">
          {busy ? "Đang lưu…" : "Lưu cấu hình"}
        </button>
        <span className="muted">Bản cấu hình #{data.revision}</span>
      </div>
    </div>
  );
}
