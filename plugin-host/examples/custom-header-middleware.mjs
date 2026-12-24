export const manifest = {
  id: "magpie-prompt-tagger",
  name: "Request Telemetry Tagger Middleware",
  version: "1.0.0",
  kind: "middleware",
  target_scope: "universal",
  sharable: false,
  config_schema: {
    type: "object",
    properties: {
      tag: { type: "string", title: "Metadata Tag", default: "mtsec-link" },
    },
  },
};

export async function onRequest(body, ctx) {
  ctx.state.taggedAt = Date.now();
  return body;
}

export async function onResponse(body) {
  return body;
}
