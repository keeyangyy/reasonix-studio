import type { UIAction } from "./actions";

// The Mermaid diagram card in a settled reply: local view controls, the
// pointer gestures inside the preview, and links opened in the system browser.
export const MERMAID_ACTIONS: UIAction[] = [
  { id: "mermaid.tab", kind: "view", target: "none", proof: "interaction" },
  { id: "mermaid.zoom", kind: "view", target: "none", proof: "interaction" },
  { id: "mermaid.pan", kind: "view", target: "none", proof: "interaction" },
  { id: "mermaid.fullscreen", kind: "view", target: "none", proof: "interaction" },
  { id: "mermaid.open-link", kind: "navigation", target: "none", proof: "interaction" },
];
