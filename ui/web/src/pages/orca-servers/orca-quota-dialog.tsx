import { RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { OrcaServer } from "./hooks/use-orca-servers";
import { useOrcaQuotas } from "./hooks/use-orca-quotas";
import { OrcaQuotaCard } from "./orca-quota-card";
import { LOGIN_AGENTS } from "./orca-agent-login-helpers";

interface OrcaQuotaDialogProps {
  server: OrcaServer;
  onOpenChange: (open: boolean) => void;
}

export function OrcaQuotaDialog({ server, onOpenChange }: OrcaQuotaDialogProps) {
  const { t } = useTranslation("orca-servers");
  const { agents, rateLimits, loading, fetching, error, refresh } = useOrcaQuotas(server.id);
  const rows = LOGIN_AGENTS.filter((a) => rateLimits[a] || agents[a]?.signedIn);

  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("quota.title", { label: server.label })}</DialogTitle>
          <DialogDescription>{t("quota.description")}</DialogDescription>
        </DialogHeader>

        <div className="mt-4 max-h-[60dvh] space-y-3 overflow-y-auto overscroll-contain">
          {loading && <p className="text-sm text-muted-foreground">{t("quota.loading")}</p>}
          {!loading && error && <p className="text-sm text-destructive">{error}</p>}
          {!loading && !error && rows.length === 0 && (
            <p className="text-sm text-muted-foreground">{t("quota.empty")}</p>
          )}
          {!loading && !error && (
            <div className="grid grid-cols-1 gap-3">
              {rows.map((a) => (
                <OrcaQuotaCard key={a} agent={a} limit={rateLimits[a]} />
              ))}
            </div>
          )}
        </div>

        <DialogFooter className="mt-6">
          <Button type="button" variant="outline" disabled={fetching} onClick={() => void refresh()} className="gap-1 min-h-11 sm:min-h-0">
            <RefreshCw className={"h-3.5 w-3.5" + (fetching ? " animate-spin" : "")} />
            {t("quota.refresh")}
          </Button>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)} className="min-h-11 sm:min-h-0">
            {t("login.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
