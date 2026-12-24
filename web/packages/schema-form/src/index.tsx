import React from "react";
import { useI18n } from "@mtsec/i18n";

export interface JSONSchemaProperty {
  type?: "string" | "number" | "boolean";
  title?: string;
  description?: string;
  format?: string;
  default?: string | number | boolean;
  enum?: string[];
}

export interface JSONSchemaObject {
  type?: string;
  required?: string[];
  properties?: Record<string, JSONSchemaProperty>;
}

/**
 * SchemaForm：直接读取云端签名 Magpie 插件 Manifest 中的 config_schema 自动渲染配置表单，
 * 上架新插件无需修改前端代码或重新发版。
 */
export function SchemaForm({
  schema,
  values,
  onChange,
  onSubmit,
  submitLabel,
}: {
  schema?: JSONSchemaObject;
  values: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
  onSubmit?: () => void;
  submitLabel?: string;
}) {
  const { tx } = useI18n();
  const props = schema?.properties || {};
  const required = new Set(schema?.required || []);
  const entries = Object.entries(props);

  if (entries.length === 0) {
    return (
      <p className="rounded-xl border border-dashed border-slate-200 bg-slate-50 px-4 py-3 text-xs text-slate-500 dark:border-slate-800 dark:bg-slate-950/60 dark:text-slate-400">
        {tx("该插件开箱即用，无需额外配置参数。", "This plugin requires no additional configuration fields.")}
      </p>
    );
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit?.();
      }}
    >
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {entries.map(([key, def]) => {
          const val = values[key] ?? def.default ?? "";
          const label = `${def.title || key}${required.has(key) ? " *" : ""}`;

          if (def.type === "boolean") {
            return (
              <label key={key} className="flex items-center gap-2.5 rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-xs font-medium text-slate-700 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200">
                <input
                  type="checkbox"
                  checked={Boolean(val)}
                  onChange={(e) => onChange({ ...values, [key]: e.target.checked })}
                  className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                />
                <span>{label}</span>
              </label>
            );
          }

          if (def.enum && def.enum.length > 0) {
            return (
              <label key={key} className="block space-y-1.5">
                <span className="block text-xs font-medium text-slate-700 dark:text-slate-300">{label}</span>
                <select
                  value={String(val)}
                  onChange={(e) => onChange({ ...values, [key]: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm text-slate-900 outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
                >
                  {def.enum.map((opt) => (
                    <option key={opt} value={opt}>
                      {opt}
                    </option>
                  ))}
                </select>
              </label>
            );
          }

          return (
            <label key={key} className="block space-y-1.5">
              <span className="block text-xs font-medium text-slate-700 dark:text-slate-300">{label}</span>
              <input
                type={def.format === "password" ? "password" : def.type === "number" ? "number" : "text"}
                required={required.has(key)}
                value={String(val)}
                placeholder={def.default !== undefined ? String(def.default) : ""}
                onChange={(e) =>
                  onChange({
                    ...values,
                    [key]: def.type === "number" ? Number(e.target.value) : e.target.value,
                  })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm text-slate-900 outline-none focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/15 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
              />
              {def.description && <span className="block text-[11px] text-slate-500 dark:text-slate-400">{def.description}</span>}
            </label>
          );
        })}
      </div>
      {onSubmit && (
        <button
          type="submit"
          className="inline-flex cursor-pointer items-center justify-center rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-indigo-500"
        >
          {submitLabel || tx("保存插件配置", "Save Plugin Config")}
        </button>
      )}
    </form>
  );
}
