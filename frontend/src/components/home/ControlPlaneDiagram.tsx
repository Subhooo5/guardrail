// Strokes and labels use currentColor, so the outline follows whatever text
// colour the wrapper sets and flips correctly between light and dark.
export function ControlPlaneDiagram() {
  return (
    <svg viewBox="0 0 820 260" xmlns="http://www.w3.org/2000/svg" fill="none" role="img" aria-labelledby="gr-hero-title" style={{ width: '100%', height: 'auto' }}>
      <title id="gr-hero-title">Guardrail control-plane flow: an agent's request passes through Guardrail and reaches execution, allowed and logged</title>
      <style>{`
        .gr-line { stroke: currentColor; stroke-width: 1.5; opacity: .5; }
        .gr-box { stroke: currentColor; stroke-width: 1.5; opacity: .85; fill: none; }
        .gr-label { font-family: 'Geist', 'Geist Sans', system-ui, -apple-system, sans-serif; fill: currentColor; }
        .gr-title { font-size: 15px; font-weight: 600; }
        .gr-sub { font-size: 11px; opacity: .6; }
        .gr-core { stroke: #2f5fff; stroke-width: 1.75; fill: none; }
        .gr-core-title { font-size: 16px; font-weight: 600; fill: #2f5fff; }
        .gr-halo { stroke: #2f5fff; stroke-width: 1; fill: none; }
        @keyframes gr-halo-pulse { 0%, 100% { opacity: .15; } 50% { opacity: .4; } }
        .gr-halo { animation: gr-halo-pulse 3.2s ease-in-out infinite; }
        @keyframes gr-status-pulse { 0%, 100% { opacity: .5; transform: scale(.9); } 50% { opacity: 1; transform: scale(1.05); } }
        .gr-status { fill: #19d86b; transform-origin: 425px 148px; animation: gr-status-pulse 2s ease-in-out infinite; }
        @keyframes gr-twinkle-a { 0%, 100% { opacity: .2; transform: scale(.8); } 50% { opacity: 1; transform: scale(1); } }
        @keyframes gr-twinkle-b { 0%, 100% { opacity: .2; transform: scale(.8); } 50% { opacity: 1; transform: scale(1); } }
        .gr-spark-a { fill: #2f5fff; transform-origin: 346px 66px; animation: gr-twinkle-a 3.6s ease-in-out infinite; }
        .gr-spark-b { fill: #19d86b; transform-origin: 504px 66px; animation: gr-twinkle-b 3.6s ease-in-out infinite 1.4s; }
        @keyframes gr-flow-in { 0% { transform: translateX(0); opacity: 0; } 10% { opacity: 1; } 85% { opacity: 1; } 100% { transform: translateX(108px); opacity: 0; } }
        @keyframes gr-flow-out { 0% { transform: translateX(0); opacity: 0; } 10% { opacity: 1; } 85% { opacity: 1; } 100% { transform: translateX(88px); opacity: 0; } }
        .gr-dot-in { fill: #2f5fff; animation: gr-flow-in 2.4s linear infinite; }
        .gr-dot-out { fill: #19d86b; animation: gr-flow-out 2.4s linear infinite .8s; }
      `}</style>
      <defs>
        <marker id="gr-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
          <path d="M2 1L8 5L2 9" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round"/>
        </marker>
      </defs>
      <rect className="gr-box" x="40" y="85" width="170" height="90" rx="14"/>
      <text className="gr-label gr-title" x="125" y="122" textAnchor="middle">Agent</text>
      <text className="gr-label gr-sub" x="125" y="144" textAnchor="middle">requests an action</text>
      <line className="gr-line" x1="210" y1="130" x2="316" y2="130" markerEnd="url(#gr-arrow)"/>
      <circle className="gr-dot-in" cx="210" cy="130" r="3"/>
      <rect className="gr-halo" x="312" y="47" width="226" height="166" rx="22"/>
      <rect className="gr-core" x="320" y="55" width="210" height="150" rx="18"/>
      <text className="gr-label gr-core-title" x="425" y="100" textAnchor="middle">Guardrail</text>
      <text className="gr-label gr-sub" x="425" y="122" textAnchor="middle">policy · caps · kill switch</text>
      <path d="M414 156 L425 150 L436 156 L436 172 Q425 182 414 172 Z" className="gr-box" stroke="#2f5fff" opacity=".7"/>
      <circle className="gr-status" cx="425" cy="148" r="3.5"/>
      <path className="gr-spark-a" d="M346 60 L349 66 L346 72 L343 66 Z"/>
      <path className="gr-spark-b" d="M504 60 L507 66 L504 72 L501 66 Z"/>
      <line className="gr-line" x1="530" y1="130" x2="616" y2="130" markerEnd="url(#gr-arrow)"/>
      <circle className="gr-dot-out" cx="530" cy="130" r="3"/>
      <rect className="gr-box" x="620" y="85" width="170" height="90" rx="14"/>
      <text className="gr-label gr-title" x="705" y="122" textAnchor="middle">Execution</text>
      <text className="gr-label gr-sub" x="705" y="144" textAnchor="middle">allowed &amp; logged</text>
    </svg>
  );
}
