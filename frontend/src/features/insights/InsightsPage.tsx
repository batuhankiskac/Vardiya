import { useState } from "react";
import { cn } from "../../lib/cn";
import { useT } from "../../i18n";
import { dragStyle, headerClass } from "../../lib/platform";
import { Tabs } from "../../components/ui/tabs";
import { ScrollArea } from "../../components/ui/scroll-area";
import { SkillsTab } from "./SkillsTab";
import { PlansTab, type PlanRequest } from "./PlansTab";
import { MarketTab } from "./MarketTab";
import { FunnelView } from "./FunnelView";
import { SalaryTab } from "./SalaryTab";

type Tab = "skills" | "plans" | "market" | "salary" | "funnel";


interface Props {
  active: boolean;
  onOpenJob: (id: number, title: string) => void;
  /** Go to the inbox: the next step of every empty tab. Optional: without it those states have no button. */
  onOpenInbox?: () => void;
}

export function InsightsPage({ active, onOpenJob, onOpenInbox }: Props) {
  const t = useT();
  const tabs: Array<{ id: Tab; label: string }> = [
    { id: "skills", label: t("insights.tabs.skills") },
    { id: "plans", label: t("insights.tabs.plans") },
    { id: "market", label: t("insights.tabs.market") },
    { id: "salary", label: t("insights.tabs.salary") },
    { id: "funnel", label: t("insights.tabs.funnel") },
  ];
  const [tab, setTab] = useState<Tab>("skills");
  const [request, setRequest] = useState<PlanRequest | null>(null);

  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className={cn("flex shrink-0 items-center gap-2 px-6", headerClass)} style={dragStyle}>
        <h1 className="text-[24px] leading-none font-[750] tracking-tight">{t("insights.title")}</h1>
      </div>
      <Tabs className="shrink-0 px-6" items={tabs} value={tab} onChange={setTab} />
      <ScrollArea className="flex-1">
        <div className="max-w-[1040px] px-6 pt-5 pb-12">
          <div className={tab === "skills" ? "" : "hidden"}>
            <SkillsTab
              active={active && tab === "skills"}
              onOpenInbox={onOpenInbox}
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
            <MarketTab active={active && tab === "market"} onOpenJob={onOpenJob} onOpenInbox={onOpenInbox} />
          </div>
          <div className={tab === "salary" ? "" : "hidden"}>
            <SalaryTab active={active && tab === "salary"} onOpenJob={onOpenJob} onOpenInbox={onOpenInbox} />
          </div>
          <div className={tab === "funnel" ? "" : "hidden"}>
            <FunnelView active={active && tab === "funnel"} onOpenInbox={onOpenInbox} />
          </div>
        </div>
      </ScrollArea>
    </div>
  );
}
