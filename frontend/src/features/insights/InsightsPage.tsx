import { useState } from "react";
import { cn } from "../../lib/cn";
import { dragStyle, headerClass } from "../../lib/platform";
import { ScrollArea } from "../../components/ui/scroll-area";
import { SkillsTab } from "./SkillsTab";
import { PlansTab, type PlanRequest } from "./PlansTab";
import { MarketTab } from "./MarketTab";

type Tab = "skills" | "plans" | "market";

const tabs: Array<{ id: Tab; label: string }> = [
  { id: "skills", label: "Beceriler" },
  { id: "plans", label: "Öğrenme planları" },
  { id: "market", label: "Piyasa" },
];

export function InsightsPage({ active, onOpenJob }: { active: boolean; onOpenJob: (id: number, title: string) => void }) {
  const [tab, setTab] = useState<Tab>("skills");
  const [request, setRequest] = useState<PlanRequest | null>(null);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-2 px-4", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">İçgörüler</h1>
      </div>
      <div className="flex shrink-0 items-center gap-1 border-b border-border px-4">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id)}
            className={cn(
              "-mb-px flex h-8 items-center border-b-2 px-2.5 text-[12.5px] cursor-default",
              tab === t.id ? "border-accent font-medium text-fg" : "border-transparent text-muted hover:text-fg",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>
      <ScrollArea className="flex-1">
        <div className="mx-auto max-w-[960px] px-6 py-4 pb-10">
          <div className={tab === "skills" ? "" : "hidden"}>
            <SkillsTab
              active={active && tab === "skills"}
              onPlan={(skill, demand) => {
                setRequest({ skill, demand, nonce: Date.now() });
                setTab("plans");
              }}
            />
          </div>
          <div className={tab === "plans" ? "" : "hidden"}>
            <PlansTab active={active && tab === "plans"} request={request} />
          </div>
          <div className={tab === "market" ? "" : "hidden"}>
            <MarketTab active={active && tab === "market"} onOpenJob={onOpenJob} />
          </div>
        </div>
      </ScrollArea>
    </div>
  );
}
