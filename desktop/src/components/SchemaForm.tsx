import { useState } from "react";
import { Field } from "./ui";
import { Switch } from "./ui";
import type { AdapterSchema, SchemaField } from "@/types/catnipvan";

type Cfg = Record<string, unknown>;

// validate mirrors the daemon-side check so problems show before the round trip.
export function validateCfg(schema: AdapterSchema, cfg: Cfg): string[] {
  const out: string[] = [];
  for (const f of schema.fields ?? []) {
    const v = cfg[f.key];
    const empty = v === undefined || v === null || v === "";
    if (f.required && empty) {
      out.push(`${f.label} 不能为空`);
      continue;
    }
    if (empty) continue;
    if (f.type === "number") {
      const n = Number(v);
      if (Number.isNaN(n)) out.push(`${f.label} 必须是数字`);
      else {
        if (f.min !== undefined && n < f.min) out.push(`${f.label} 不能小于 ${f.min}`);
        if (f.max !== undefined && n > f.max) out.push(`${f.label} 不能大于 ${f.max}`);
      }
    }
    if ((f.type === "text" || f.type === "secret") && f.pattern) {
      try {
        if (!new RegExp(f.pattern).test(String(v))) out.push(`${f.label} 格式不正确`);
      } catch {
        /* invalid pattern in schema: let the server decide */
      }
    }
  }
  return out;
}

function Input({ f, value, onChange }: { f: SchemaField; value: unknown; onChange: (v: unknown) => void }) {
  const [show, setShow] = useState(false);
  switch (f.type) {
    case "boolean":
      return <Switch checked={Boolean(value)} onChange={onChange} label={f.label} />;
    case "select":
      return (
        <select value={String(value ?? "")} onChange={(e) => onChange(e.target.value)}>
          {!f.required ? <option value="">（未设置）</option> : null}
          {(f.options ?? []).map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      );
    case "number":
      return (
        <input
          type="number"
          value={value === undefined || value === null ? "" : String(value)}
          min={f.min}
          max={f.max}
          placeholder={f.placeholder}
          onChange={(e) => onChange(e.target.value === "" ? undefined : Number(e.target.value))}
        />
      );
    case "secret":
      return (
        <div className="row" style={{ flexWrap: "nowrap" }}>
          <input
            className="grow"
            type={show ? "text" : "password"}
            autoComplete="off"
            value={String(value ?? "")}
            placeholder={f.placeholder}
            onChange={(e) => onChange(e.target.value)}
          />
          <button type="button" className="btn-ghost" onClick={() => setShow(!show)}>
            {show ? "隐藏" : "显示"}
          </button>
        </div>
      );
    default:
      return f.multiline ? (
        <textarea
          rows={3}
          value={String(value ?? "")}
          placeholder={f.placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      ) : (
        <input
          type="text"
          value={String(value ?? "")}
          placeholder={f.placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      );
  }
}

export function SchemaForm({
  schema,
  cfg,
  onChange,
  showAdvanced,
  lockKeys = [],
}: {
  schema: AdapterSchema;
  cfg: Cfg;
  onChange: (next: Cfg) => void;
  showAdvanced: boolean;
  lockKeys?: string[];
}) {
  const fields = (schema.fields ?? []).filter((f) => showAdvanced || !f.advanced);
  const groups = schema.groups ?? [];
  const order = [...groups.map((g) => g.key), ""];
  const known = new Set(groups.map((g) => g.key));
  const bucket = (g: string) => fields.filter((f) => (known.has(f.group ?? "") ? f.group === g : g === ""));
  const set = (k: string, v: unknown) => {
    const next = { ...cfg };
    if (v === undefined || v === "") delete next[k];
    else next[k] = v;
    onChange(next);
  };
  return (
    <div className="form-grid">
      {order.map((g) => {
        const fs = bucket(g);
        if (!fs.length) return null;
        const title = groups.find((x) => x.key === g)?.label;
        return (
          <FragmentGroup key={g} title={title}>
            {fs.map((f) => (
              <div key={f.key} style={f.multiline || f.type === "boolean" ? undefined : undefined}>
                <Field label={f.label} help={f.help} required={f.required}>
                  {lockKeys.includes(f.key) ? (
                    <input type="text" value={String(cfg[f.key] ?? "")} disabled />
                  ) : (
                    <Input f={f} value={cfg[f.key]} onChange={(v) => set(f.key, v)} />
                  )}
                </Field>
              </div>
            ))}
          </FragmentGroup>
        );
      })}
    </div>
  );
}

function FragmentGroup({ title, children }: { title?: string; children: React.ReactNode }) {
  return (
    <>
      {title ? <div className="form-group-title">{title}</div> : null}
      {children}
    </>
  );
}
