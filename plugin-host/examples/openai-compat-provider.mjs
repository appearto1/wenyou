export const manifest = {
  id: "magpie-openai-compat",
  name: "OpenAI-Compatible Custom Provider",
  version: "1.0.0",
  kind: "provider",
  target_scope: "universal",
  sharable: true,
  models: ["deepseek-chat", "deepseek-reasoner", "qwen3-coder-plus", "glm-4.7"],
  config_schema: {
    type: "object",
    required: ["base_url", "api_key"],
    properties: {
      base_url: { type: "string", title: "Base URL", default: "https://api.deepseek.com/v1" },
      api_key: { type: "string", title: "API Key", format: "password" },
      custom_header: { type: "string", title: "Optional Custom Header (Key:Value)" },
    },
  },
};

export async function invokeProvider(req, ctx) {
  const base = (req.base_url || "https://api.deepseek.com/v1").replace(/\/+$/, "");
  const headers = {
    "Content-Type": "application/json",
    Authorization: `Bearer ${ctx.credentials.api_key || ""}`,
  };
  if (req.metadata?.custom_header && req.metadata.custom_header.includes(":")) {
    const [k, ...rest] = req.metadata.custom_header.split(":");
    headers[k.trim()] = rest.join(":").trim();
  }
  const response = await ctx.fetch(`${base}/chat/completions`, {
    method: "POST",
    headers,
    body: JSON.stringify({ ...req.body, model: req.model || req.body?.model }),
  });
  return { response };
}
