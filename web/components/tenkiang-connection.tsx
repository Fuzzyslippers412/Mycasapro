"use client";

import { useEffect, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { apiError, apiFetch } from "@/lib/api";

type Connection = {
  connected: boolean;
  read_only: boolean;
  connection?: { created_at: string; last_used_at?: string };
};

export function TenkiangConnection() {
  const { user } = useAuth();
  const [status, setStatus] = useState<Connection | null>(null);
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState("");

  async function load() {
    const response = await apiFetch(`/api/v1/homeowners/${user.id}/integrations/tenkiang`);
    if (!response.ok) throw new Error(await apiError(response, "Unable to load the Galidima connection"));
    setStatus((await response.json()) as Connection);
  }

  useEffect(() => { void load().catch((err) => setError(err instanceof Error ? err.message : "Unable to load connection")); }, [user.id]);

  async function connect() {
    setBusy(true); setError(""); setToken("");
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/integrations/tenkiang`, { method: "POST" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to create the connection"));
      const payload = (await response.json()) as Connection & { token: string };
      setToken(payload.token);
      setStatus(payload);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to create connection");
    } finally { setBusy(false); }
  }

  async function revoke() {
    setBusy(true); setError("");
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/integrations/tenkiang`, { method: "DELETE" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to revoke the connection"));
      setToken(""); setStatus((await response.json()) as Connection);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to revoke connection");
    } finally { setBusy(false); }
  }

  async function copy() {
    try { await navigator.clipboard.writeText(token); setCopied(true); } catch { setCopied(false); }
  }

  return (
    <section className="section-card tenkiang-connect-card">
      <div><p className="kicker">Private family AI</p><h2>Galidima connection</h2><p>Give Galidima read-only access to your home record. It cannot change projects, approve estimates, record payments, or download files.</p></div>
      {error ? <div className="form-error" role="alert">{error}</div> : null}
      {token ? <div className="tenkiang-token"><strong>Copy this token now</strong><code>{token}</code><p>Paste it into Galidima → Settings → MyCasaPro. MyCasaPro cannot reveal it again.</p><button className="primary-button" type="button" onClick={() => void copy()}>{copied ? "Copied" : "Copy token"}</button></div> : null}
      <div className="tenkiang-connect-actions">
        <span className={status?.connected ? "is-connected" : ""}>{status?.connected ? "Read-only connection active" : "Not connected"}</span>
        {status?.connected ? <button className="text-button danger-text" type="button" disabled={busy} onClick={() => void revoke()}>Revoke</button> : <button className="secondary-button" type="button" disabled={busy} onClick={() => void connect()}>{busy ? "Creating…" : "Create connection token"}</button>}
      </div>
    </section>
  );
}
