import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { buildQuotaWindows, clampPercent, quotaLevel, type OrcaRateLimit, type QuotaLevel } from "./orca-quota-helpers";

const BAR_CLASS: Record<QuotaLevel, string> = {
  normal: "bg-primary",
  warning: "bg-amber-500",
  destructive: "bg-destructive",
};

interface OrcaQuotaCardProps {
  agent: string;
  limit?: OrcaRateLimit;
}

export function OrcaQuotaCard({ agent, limit }: OrcaQuotaCardProps) {
  const { t } = useTranslation("orca-servers");
  const windows = limit ? buildQuotaWindows(limit) : [];

  return (
    <div className="space-y-3 rounded-md border p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono text-sm font-medium">{agent}</span>
        {limit && limit.updatedAt > 0 && (
          <span className="text-xs text-muted-foreground">
            {t("quota.updatedAt", { time: new Date(limit.updatedAt).toLocaleString() })}
          </span>
        )}
      </div>
      {!limit && <p className="text-sm text-muted-foreground">{t("quota.noData")}</p>}
      {limit?.error && <p className="text-xs text-destructive">{limit.error}</p>}
      {limit && !limit.error && windows.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("quota.noWindows")}</p>
      )}
      {windows.map(({ key, window }) => {
        const percent = clampPercent(window.usedPercent);
        return (
          <div key={key} className="space-y-1">
            <div className="flex items-center justify-between gap-2 text-xs">
              <span className="font-medium">{t(`quota.windows.${key}`)}</span>
              <span className="text-muted-foreground">{t("quota.used", { percent: Math.round(percent) })}</span>
            </div>
            <div
              role="progressbar"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(percent)}
              className="h-2 overflow-hidden rounded-full bg-muted"
            >
              <div className={cn("h-full rounded-full", BAR_CLASS[quotaLevel(percent)])} style={{ width: `${percent}%` }} />
            </div>
            {window.resetDescription && <p className="text-xs text-muted-foreground">{window.resetDescription}</p>}
          </div>
        );
      })}
    </div>
  );
}
