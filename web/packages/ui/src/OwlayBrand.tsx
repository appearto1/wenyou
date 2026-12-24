import React, { useId } from "react";
import eagleOwlImg from "./assets/owlay-cute-owl.svg";

export type OwlayVariant = "portal" | "admin" | "link";

const PALETTES: Record<
  OwlayVariant,
  {
    ring: string;
    ringClass: string;
    eyeGlow: string;
    beak: string;
    accent: string;
    accentSoft: string;
    streamA: string;
    streamB: string;
  }
> = {
  portal: {
    ring: "#38bdf8",
    ringClass: "ring-cyan-400/50 shadow-indigo-500/25",
    eyeGlow: "#67e8f9",
    beak: "#fbbf24",
    accent: "#6366f1",
    accentSoft: "rgba(99, 102, 241, 0.28)",
    streamA: "#38bdf8",
    streamB: "#fbbf24",
  },
  admin: {
    ring: "#fbbf24",
    ringClass: "ring-amber-400/60 shadow-rose-500/25",
    eyeGlow: "#fde047",
    beak: "#fb923c",
    accent: "#f43f5e",
    accentSoft: "rgba(244, 63, 94, 0.26)",
    streamA: "#fbbf24",
    streamB: "#fb7185",
  },
  link: {
    ring: "#34d399",
    ringClass: "ring-emerald-400/55 shadow-teal-500/25",
    eyeGlow: "#6ee7b7",
    beak: "#fbbf24",
    accent: "#10b981",
    accentSoft: "rgba(16, 185, 129, 0.26)",
    streamA: "#34d399",
    streamB: "#fbbf24",
  },
};

/**
 * OwlayAI（猫头鹰）雕鸮品牌图标：
 * 采用高清雕鸮（Eurasian Eagle-Owl）主视觉，配以渐变光环与呼吸微动效。
 */
export function OwlayLogo({
  size = 38,
  variant = "portal",
  animated = true,
  className = "",
}: {
  size?: number;
  variant?: OwlayVariant;
  animated?: boolean;
  className?: string;
}) {
  const p = PALETTES[variant];
  return (
    <span
      className={`relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-xl bg-slate-950 shadow-md ring-2 ${p.ringClass} ${className}`}
      style={{ width: size, height: size }}
      aria-label="OwlayAI Eurasian Eagle-Owl Logo"
    >
      <img
        src={eagleOwlImg}
        alt="OwlayAI 萌系小雕鸮"
        className={`h-full w-full object-cover ${animated ? "transition-transform duration-500 hover:scale-110" : ""}`}
        draggable={false}
      />
      {animated && (
        <span
          className="pointer-events-none absolute inset-0 rounded-xl opacity-30"
          style={{ boxShadow: `inset 0 0 12px ${p.ring}` }}
        />
      )}
    </span>
  );
}

/**
 * OwlayAI 猫头鹰（雕鸮）动态算力路由示意图动画：
 * 左侧 Coding Agents -> 动态光轨数据包 -> 中央高清雕鸮微内核引擎（双层旋转雷达环+脉冲光晕）-> 右侧多模态官方池 / Magpie 274+ 插件池 / P2P 共享节点。
 */
export function OwlayTopologyAnimation({
  variant = "portal",
  locale = "zh",
  wiredCount,
  pluginCount,
  listenAddr = "127.0.0.1:3425",
  className = "",
}: {
  variant?: OwlayVariant;
  locale?: "zh" | "en";
  wiredCount?: number;
  pluginCount?: number;
  listenAddr?: string;
  className?: string;
}) {
  const uid = useId().replace(/:/g, "");
  const zh = locale === "zh";
  const p = PALETTES[variant];

  const leftNodes =
    variant === "link"
      ? [
          { y: 52, title: "Claude Code", sub: "Anthropic /v1/messages", dot: "#38bdf8" },
          { y: 122, title: "Codex CLI", sub: "OpenAI /v1/responses", dot: "#34d399" },
          { y: 192, title: "OpenCode / DSH", sub: zh ? `已托管 ${wiredCount ?? 0} 个 Agent` : `${wiredCount ?? 0} Agents Wired`, dot: "#a78bfa" },
        ]
      : [
          { y: 52, title: "Claude Code & Codex", sub: zh ? "原生透传 · 思考签名零污染" : "Native Pass-Through", dot: "#38bdf8" },
          { y: 122, title: zh ? "OwlayAI Link 客户端" : "OwlayAI Link Client", sub: zh ? "免手配密钥 · 云地混编" : "Zero-Config Hybrid", dot: "#34d399" },
          { y: 192, title: zh ? "多模态应用 API" : "Multimodal API Apps", sub: zh ? "文本 / 视频 / 图像 / 音频" : "Text / Video / Image / Audio", dot: "#fbbf24" },
        ];

  const rightNodes =
    variant === "link"
      ? [
          { y: 52, title: zh ? "本地签名插件池" : "Local Signed Plugins", sub: "Ed25519 · Quota & Pace", dot: "#34d399" },
          { y: 122, title: zh ? "OwlayAI 猫头鹰云端" : "OwlayAI Cloud Relay", sub: zh ? "429 首字节前瞬切兜底" : "Pre-TTFT Auto Fallback", dot: "#38bdf8" },
          { y: 192, title: zh ? "共享算力赚收益" : "Share & Earn Node", sub: zh ? "WSS 反向隧道 · 可调分成" : "WSS Tunnel · Configurable Split", dot: "#c084fc" },
        ]
      : [
          { y: 52, title: zh ? "官稳高可用池" : "Official Direct Pool", sub: "Claude · GPT-5.4 · DeepSeek", dot: "#34d399" },
          { y: 122, title: zh ? `Magpie ${pluginCount ?? 274}+ 插件生态` : `Magpie ${pluginCount ?? 274}+ Plugins`, sub: zh ? "意图路由 · 中间件 · 脱敏" : "Intent · Middleware · Mask", dot: "#38bdf8" },
          { y: 192, title: zh ? "P2P 共享节点 & 多模态" : "Shared Edge & Media", sub: zh ? "弹性分账 · 视频/生图/语音" : "Flexible Split · Video/Img/Audio", dot: "#c084fc" },
        ];

  const centerTitle =
    variant === "link"
      ? "OwlayAI Link"
      : variant === "admin"
        ? zh
          ? "猫头鹰运营引擎"
          : "OwlayAI Ops Core"
        : zh
          ? "猫头鹰智算引擎"
          : "OwlayAI Core";

  const centerSub =
    variant === "link"
      ? listenAddr
      : zh
        ? "万物皆插件 · 双向脱敏"
        : "Microkernel · Masking";

  return (
    <div
      className={`relative overflow-hidden rounded-2xl border border-slate-800/80 bg-gradient-to-br from-slate-950 via-slate-900 to-indigo-950/90 p-4 shadow-lg ${className}`}
    >
      <div
        className="pointer-events-none absolute -top-20 left-1/2 h-56 w-56 -translate-x-1/2 rounded-full blur-3xl"
        style={{ background: p.accentSoft }}
      />

      <div className="relative z-10 mb-2 flex flex-wrap items-center justify-between gap-2 px-1">
        <div className="flex items-center gap-2 text-xs font-semibold text-slate-200">
          <span className="inline-flex h-2 w-2 animate-pulse rounded-full" style={{ backgroundColor: p.ring }} />
          <span>{zh ? "OwlayAI 猫头鹰实时算力路由拓扑" : "OwlayAI Live Neural Relay Topology"}</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-[10px] font-medium text-slate-400">
          <span className="rounded-full border border-white/10 bg-white/5 px-2.5 py-0.5 text-cyan-300">
            {zh ? "零拷贝 SSE 流" : "Zero-Copy SSE"}
          </span>
          <span className="rounded-full border border-white/10 bg-white/5 px-2.5 py-0.5 text-emerald-300">
            {zh ? "双向隐私脱敏" : "Secret Masking"}
          </span>
          <span className="rounded-full border border-white/10 bg-white/5 px-2.5 py-0.5 text-amber-300">
            {zh ? "429 首字节瞬切" : "Pre-TTFT Failover"}
          </span>
        </div>
      </div>

      <svg
        viewBox="0 0 840 246"
        className="relative z-10 h-auto w-full select-none"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
      >
        <defs>
          <linearGradient id={`grad-l-${uid}`} x1="210" y1="122" x2="358" y2="122" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor={p.streamA} stopOpacity="0.3" />
            <stop offset="100%" stopColor={p.streamA} stopOpacity="0.95" />
          </linearGradient>
          <linearGradient id={`grad-r-${uid}`} x1="482" y1="122" x2="630" y2="122" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor={p.streamB} stopOpacity="0.95" />
            <stop offset="100%" stopColor={p.streamB} stopOpacity="0.3" />
          </linearGradient>
          <radialGradient id={`core-aura-${uid}`} cx="50%" cy="50%" r="50%">
            <stop offset="0%" stopColor={p.ring} stopOpacity="0.45" />
            <stop offset="70%" stopColor={p.accent} stopOpacity="0.12" />
            <stop offset="100%" stopColor={p.accent} stopOpacity="0" />
          </radialGradient>
          <clipPath id={`owl-clip-${uid}`}>
            <circle cx="420" cy="112" r="44" />
          </clipPath>
          <filter id={`glow-${uid}`} x="-40%" y="-40%" width="180%" height="180%">
            <feGaussianBlur stdDeviation="2.6" result="blur" />
            <feMerge>
              <feMergeNode in="blur" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
        </defs>

        <style>{`
          @keyframes dash-flow-${uid} {
            to { stroke-dashoffset: -36; }
          }
          @keyframes orbit-cw-${uid} {
            from { transform: rotate(0deg); }
            to { transform: rotate(360deg); }
          }
          @keyframes orbit-ccw-${uid} {
            from { transform: rotate(360deg); }
            to { transform: rotate(0deg); }
          }
          @keyframes aura-breathe-${uid} {
            0%, 100% { opacity: 0.65; }
            50% { opacity: 1; }
          }
          .flow-line-${uid} {
            stroke-dasharray: 6 6;
            animation: dash-flow-${uid} 1.35s linear infinite;
          }
          .orbit-outer-${uid} {
            transform-origin: 420px 112px;
            animation: orbit-cw-${uid} 24s linear infinite;
          }
          .orbit-inner-${uid} {
            transform-origin: 420px 112px;
            animation: orbit-ccw-${uid} 14s linear infinite;
          }
          .aura-pulse-${uid} {
            animation: aura-breathe-${uid} 3.2s ease-in-out infinite;
          }
        `}</style>

        {/* 背景科技点阵 */}
        <g opacity="0.12">
          {[60, 140, 220, 300, 380, 460, 540, 620, 700, 780].map((x) =>
            [32, 92, 152, 212].map((y) => <circle key={`${x}-${y}`} cx={x} cy={y} r="1.2" fill="#94a3b8" />)
          )}
        </g>

        {/* 左侧光轨路径：Agents -> 中央雕鸮 */}
        {[
          { id: `pl0-${uid}`, d: "M 212 52 C 288 52, 294 112, 356 112", dur: "2.3s", begin: "0s" },
          { id: `pl1-${uid}`, d: "M 212 122 C 285 122, 300 112, 356 112", dur: "1.8s", begin: "0.5s" },
          { id: `pl2-${uid}`, d: "M 212 192 C 288 192, 294 112, 356 112", dur: "2.6s", begin: "1.1s" },
        ].map((line) => (
          <g key={line.id}>
            <path id={line.id} d={line.d} stroke={`url(#grad-l-${uid})`} strokeWidth="1.6" strokeOpacity="0.4" />
            <path d={line.d} stroke={p.streamA} strokeWidth="1.6" strokeOpacity="0.8" className={`flow-line-${uid}`} />
            <circle r="3.8" fill={p.eyeGlow} filter={`url(#glow-${uid})`}>
              <animateMotion dur={line.dur} begin={line.begin} repeatCount="indefinite">
                <mpath href={`#${line.id}`} />
              </animateMotion>
            </circle>
          </g>
        ))}

        {/* 右侧光轨路径：中央雕鸮 -> 上游池 */}
        {[
          { id: `pr0-${uid}`, d: "M 484 112 C 546 112, 552 52, 628 52", dur: "2.1s", begin: "0.2s" },
          { id: `pr1-${uid}`, d: "M 484 112 C 540 112, 555 122, 628 122", dur: "1.7s", begin: "0.7s" },
          { id: `pr2-${uid}`, d: "M 484 112 C 546 112, 552 192, 628 192", dur: "2.5s", begin: "1.3s" },
        ].map((line) => (
          <g key={line.id}>
            <path id={line.id} d={line.d} stroke={`url(#grad-r-${uid})`} strokeWidth="1.6" strokeOpacity="0.4" />
            <path d={line.d} stroke={p.streamB} strokeWidth="1.6" strokeOpacity="0.8" className={`flow-line-${uid}`} />
            <circle r="3.8" fill={p.beak} filter={`url(#glow-${uid})`}>
              <animateMotion dur={line.dur} begin={line.begin} repeatCount="indefinite">
                <mpath href={`#${line.id}`} />
              </animateMotion>
            </circle>
          </g>
        ))}

        {/* 左侧节点卡片 */}
        {leftNodes.map((n, i) => (
          <g key={i} transform={`translate(14, ${n.y - 26})`}>
            <rect width="198" height="52" rx="13" fill="#0f172a" fillOpacity="0.9" stroke="#334155" strokeWidth="1.2" />
            <circle cx="17" cy="26" r="4" fill={n.dot} />
            <text x="30" y="22" fill="#f8fafc" fontSize="12" fontWeight="700" fontFamily="system-ui, sans-serif">
              {n.title}
            </text>
            <text x="30" y="38" fill="#94a3b8" fontSize="10" fontFamily="ui-monospace, monospace">
              {n.sub}
            </text>
          </g>
        ))}

        {/* 右侧节点卡片 */}
        {rightNodes.map((n, i) => (
          <g key={i} transform={`translate(628, ${n.y - 26})`}>
            <rect width="198" height="52" rx="13" fill="#0f172a" fillOpacity="0.9" stroke="#334155" strokeWidth="1.2" />
            <circle cx="17" cy="26" r="4" fill={n.dot} />
            <text x="30" y="22" fill="#f8fafc" fontSize="12" fontWeight="700" fontFamily="system-ui, sans-serif">
              {n.title}
            </text>
            <text x="30" y="38" fill="#94a3b8" fontSize="10" fontFamily="system-ui, sans-serif">
              {n.sub}
            </text>
          </g>
        ))}

        {/* 中央高清雕鸮徽章 + 双层旋转光环 */}
        <circle cx="420" cy="112" r="80" fill={`url(#core-aura-${uid})`} className={`aura-pulse-${uid}`} />
        <circle cx="420" cy="112" r="66" stroke={p.ring} strokeOpacity="0.38" strokeWidth="1.3" strokeDasharray="4 6" className={`orbit-outer-${uid}`} />
        <circle cx="420" cy="112" r="54" stroke={p.streamB} strokeOpacity="0.52" strokeWidth="1.5" strokeDasharray="14 8" className={`orbit-inner-${uid}`} />

        {/* 高清雕鸮头像裁剪嵌入 */}
        <circle cx="420" cy="112" r="46" fill="#090d1f" stroke={p.ring} strokeWidth="2.2" />
        <image
          href={eagleOwlImg}
          x="375"
          y="67"
          width="90"
          height="90"
          preserveAspectRatio="xMidYMid slice"
          clipPath={`url(#owl-clip-${uid})`}
        />
        <circle cx="420" cy="112" r="44.5" stroke="white" strokeOpacity="0.25" strokeWidth="1" />

        {/* 中央下方标题胶囊 */}
        <rect x="334" y="188" width="172" height="44" rx="12" fill="#0f172a" fillOpacity="0.94" stroke={p.ring} strokeOpacity="0.5" strokeWidth="1.2" />
        <text x="420" y="206" textAnchor="middle" fill="#ffffff" fontSize="12" fontWeight="700" fontFamily="system-ui, sans-serif">
          {centerTitle}
        </text>
        <text x="420" y="222" textAnchor="middle" fill={p.eyeGlow} fontSize="10" fontFamily="ui-monospace, monospace">
          {centerSub}
        </text>
      </svg>
    </div>
  );
}
